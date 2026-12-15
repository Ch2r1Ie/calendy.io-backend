package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"

	"backend/app"
	"backend/db/repo"
	"backend/http/supabase"
)

type Auth struct {
	supabase supabase.Client
	users    repo.UserRepository
	now      func() time.Time

	mu      sync.Mutex
	factors map[string]factorEntry
}

type factorEntry struct {
	has bool
	at  time.Time
}

func New(sb supabase.Client, users repo.UserRepository, now func() time.Time) *Auth {
	return &Auth{supabase: sb, users: users, now: now, factors: map[string]factorEntry{}}
}

func (a *Auth) RequireAuth() echo.MiddlewareFunc {
	return a.middleware(false)
}

func (a *Auth) AllowPendingMFA() echo.MiddlewareFunc {
	return a.middleware(true)
}

func (a *Auth) RequireRecentMFA(window time.Duration) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			claims, _ := c.Get(xClaims).(supabase.Claims)
			now := a.now().UTC()
			if claims.AAL == aal2 && claims.MFAAt != nil && !claims.MFAAt.After(now) && now.Sub(*claims.MFAAt) < window {
				return next(c)
			}

			has, err := a.hasFactor(c.Request().Context(), claims.Subject)
			if err != nil {
				slog.ErrorContext(c.Request().Context(), "failed to check whether the user has an MFA factor enrolled", app.ErrAttr(err))

				return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
			}

			if !has {
				return next(c)
			}

			return c.JSON(http.StatusForbidden, app.NewErrorResponse(&app.Err_MFARequired))
		}
	}
}

func (a *Auth) middleware(allowPending bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			ctx := c.Request().Context()

			token, ok := strings.CutPrefix(c.Request().Header.Get(echo.HeaderAuthorization), bearerPrefix)
			if !ok || token == "" {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
			}

			claims, err := a.supabase.Verify(ctx, strings.TrimSpace(token))
			if err != nil {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
			}

			pending := false

			if claims.AAL != aal2 {
				has, err := a.hasFactor(ctx, claims.Subject)

				if errors.Is(err, supabase.ErrNotFound) {
					return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
				}

				if err != nil {
					slog.ErrorContext(ctx, "failed to check whether the user has an MFA factor enrolled", app.ErrAttr(err))
					return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
				}

				pending = has
			}

			if pending && !allowPending {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_MFAPending))
			}

			userID, err := a.userID(ctx, claims)
			if errors.Is(err, repo.ErrEmailNotVerified) || errors.Is(err, supabase.ErrInvalidToken) || errors.Is(err, supabase.ErrNotFound) {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
			}

			if err != nil {
				slog.ErrorContext(ctx, "failed to resolve the signed-in user from the token", app.ErrAttr(err))

				return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
			}

			c.Set(xUserID, userID)
			c.Set(xSubject, claims.Subject)
			c.Set(xMFAPending, pending)
			c.Set(xClaims, claims)

			return next(c)
		}
	}
}

func (a *Auth) userID(ctx context.Context, claims supabase.Claims) (int64, error) {
	id, err := a.users.UserIDByIdentity(ctx, identityProvider, claims.Subject)
	if !errors.Is(err, repo.ErrNotFound) {
		return id, err
	}

	email, err := a.supabase.VerifiedEmail(ctx, claims.Subject)
	if err != nil {
		return 0, err
	}

	identity := repo.Identity{
		Provider:      identityProvider,
		Subject:       claims.Subject,
		Email:         email,
		EmailVerified: true,
		Name:          claims.Name,
		Picture:       claims.Picture,
	}

	u, err := a.users.FindOrCreateUserByIdentity(ctx, identity, a.now().UTC())
	return u.ID, err
}

func (a *Auth) hasFactor(ctx context.Context, subject string) (bool, error) {
	now := a.now()
	a.mu.Lock()
	entry, ok := a.factors[subject]
	a.mu.Unlock()

	if ok && now.Sub(entry.at) < factorCacheTTL {
		return entry.has, nil
	}

	cctx, cancel := context.WithTimeout(ctx, authCallTimeout)
	defer cancel()
	has, err := a.supabase.HasVerifiedFactor(cctx, subject)
	if err != nil {
		return false, err
	}

	a.mu.Lock()

	if len(a.factors) > maxFactorEntries {
		a.factors = map[string]factorEntry{}
	}

	a.factors[subject] = factorEntry{has: has, at: now}
	a.mu.Unlock()
	return has, nil
}
