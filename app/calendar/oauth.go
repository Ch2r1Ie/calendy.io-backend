package calendar

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/calendar_api"
	"backend/http/google_calendar"
)

func (s *Service) CookieName(id string) string {
	spec, _ := specFor(id)
	return spec.cookie
}

func (s *Service) redirectURL(path, code string) string {
	q := "connected=1"

	if code != "" {
		q = "error=" + url.QueryEscape(code)
	}

	return s.frontendURL + path + "?" + q
}

func (s *Service) Start(ctx context.Context, userID int64, id, returnTo string) (string, *http.Cookie, error) {
	spec, ok := specFor(id)
	if !ok {
		return "", nil, &app.Err_NotFound
	}

	if returnTo != frontendConnectedPath {
		returnTo = spec.appPath
	}

	p, ok := s.provider(id)
	if !ok || !p.oauth {
		return s.redirectURL(returnTo, callbackErrUnavailable), nil, nil
	}

	st := oauthState{
		UserID:   userID,
		State:    app.RandomToken(oauthTokenBytes),
		Verifier: app.RandomToken(oauthTokenBytes),
		ReturnTo: returnTo,
	}

	sealed, err := s.state.Seal(st, s.now().Add(oauthStateTTL))
	if err != nil {
		slog.ErrorContext(ctx, "failed to sign the calendar connect state", app.ErrAttr(err))
		return s.redirectURL(returnTo, callbackErrFailed), nil, nil
	}

	cookie := app.StateCookie(p.cookie, p.cookiePath(), sealed, int(oauthStateTTL/time.Second), s.cookieSec)
	return p.client.AuthURL(st.State, st.Verifier), cookie, nil
}

func (s *Service) Callback(ctx context.Context, id string, req CallbackRequest) (string, *http.Cookie, error) {
	spec, ok := specFor(id)
	if !ok {
		return "", nil, &app.Err_NotFound
	}

	var cleared *http.Cookie

	if spec.cookie != "" {
		cleared = app.StateCookie(spec.cookie, spec.cookiePath(), "", -1, s.cookieSec)
	}

	var st oauthState
	stateOK := s.state.Open(req.OAuthCookie, s.now(), &st)
	returnTo := spec.appPath

	if stateOK && st.ReturnTo == frontendConnectedPath {
		returnTo = frontendConnectedPath
	}

	code := s.finishCallback(ctx, id, req, st, stateOK)
	return s.redirectURL(returnTo, code), cleared, nil
}

func (s *Service) finishCallback(ctx context.Context, id string, req CallbackRequest, st oauthState, stateOK bool) string {
	p, ok := s.provider(id)
	if !ok || !p.oauth {
		return callbackErrUnavailable
	}

	if !stateOK || st.UserID <= 0 || st.State == "" || !app.Equal([]byte(req.State), []byte(st.State)) {
		return callbackErrState
	}

	if req.ProviderError != "" {
		if req.ProviderError == "access_denied" {
			return callbackErrDenied
		}

		return callbackErrFailed
	}

	if req.Code == "" {
		return callbackErrFailed
	}

	xctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()
	grant, err := p.client.Exchange(xctx, req.Code, st.Verifier)
	if errors.Is(err, calendar_api.ErrRejected) {
		return callbackErrFailed
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to exchange the calendar authorization code", app.ErrAttr(err), slog.String("provider", id))
		return callbackErrFailed
	}

	if p.scopes != nil && !p.scopes(grant.Scopes) {
		return callbackErrScope
	}

	if err := s.persistGrant(ctx, st.UserID, id, p, grant); err != nil {
		return callbackErrFailed
	}

	return ""
}

// persistGrant lists the account's calendars, saves the connection and primes the caches.
// It is shared by the OAuth callback and by Adopt.
func (s *Service) persistGrant(ctx context.Context, userID int64, id string, p provider, grant calendar_api.Grant) error {
	if len(grant.Subject) > maxSubjectBytes || len(grant.Email) > maxEmailBytes {
		return &app.Err_InvalidRequest
	}

	lctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()

	list, err := p.client.Calendars(lctx, grant.AccessToken)
	if err != nil {
		slog.ErrorContext(ctx, "failed to list the calendars of the connected account", app.ErrAttr(err), slog.String("provider", id))
		return err
	}

	if err := s.saveGrant(ctx, userID, id, grant, list, s.now().UTC()); err != nil {
		slog.ErrorContext(ctx, "failed to save the calendar connection", app.ErrAttr(err), slog.String("provider", id))
		return err
	}

	s.storeToken(userID, id, grant.AccessToken, grant.Expiry)
	s.forgetBusy(userID)

	return nil
}

func (s *Service) saveGrant(ctx context.Context, userID int64, id string, grant calendar_api.Grant, list []calendar_api.Calendar, now time.Time) error {
	enc, err := app.Encrypt(s.tokenKey, []byte(grant.RefreshToken))
	if err != nil {
		slog.ErrorContext(ctx, "failed to encrypt the calendar refresh token", app.ErrAttr(err), slog.Int64("user_id", userID))

		return err
	}

	return s.repo.CalendarTransaction(ctx, func(tx repo.CalendarRepository) error {
		var old []repo.TblConnectedCalendar
		prev, err := tx.CalendarConnection(ctx, userID, id)

		switch {
		case errors.Is(err, repo.ErrNotFound):
		case err != nil:
			return err
		case prev.AccountSubject == grant.Subject:
			if old, err = tx.ConnectedCalendars(ctx, userID, prev.ID); err != nil {
				return err
			}
		default:
			if err := tx.DeleteUserBookingCalendarEvents(ctx, userID, id); err != nil {
				return err
			}
		}

		connection := repo.TblCalendarConnection{
			UserID:          userID,
			Provider:        id,
			AccountSubject:  grant.Subject,
			AccountEmail:    grant.Email,
			RefreshTokenEnc: enc,
			Status:          repo.CalendarStatusOK,
			UpdatedAt:       now,
		}

		conn, err := tx.SaveCalendarConnection(ctx, connection)
		if err != nil {
			return err
		}

		return tx.ReplaceConnectedCalendars(ctx, userID, conn.ID, mergeCalendars(conn.ID, list, old))
	})
}

func hasScopes(granted []string) bool {
	for _, want := range google_calendar.RequiredScopes {
		if !slices.Contains(granted, want) {
			return false
		}
	}

	return true
}

// Adopt saves the refresh token a user received when signing in with Google or Microsoft as
// their calendar connection, so they do not have to connect the same account a second time.
// The token is refreshed with this backend's own OAuth client first: a token issued to a
// different client cannot be refreshed here, and is rejected instead of saved.
func (s *Service) Adopt(ctx context.Context, userID int64, id, refreshToken string) (bool, error) {
	p, ok := s.provider(id)
	if !ok || !p.oauth {
		return false, &app.Err_NotFound
	}

	if refreshToken == "" {
		return false, &app.Err_InvalidRequest
	}

	conn, err := s.repo.CalendarConnection(ctx, userID, id)
	if err == nil && conn.Status == repo.CalendarStatusOK {
		return false, nil
	}

	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return false, technical(ctx, "failed to check the existing calendar connection", err)
	}

	xctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()

	token, err := p.client.Refresh(xctx, refreshToken)
	if err != nil {
		slog.InfoContext(ctx, "sign-in tokens cannot be used for the calendar connection", app.ErrAttr(err), slog.String("provider", id))
		return false, &app.Err_CalendarAuth
	}

	if token.RefreshToken == "" {
		token.RefreshToken = refreshToken
	}

	subject, email, err := p.client.Identify(xctx, token.AccessToken)
	if err != nil {
		slog.InfoContext(ctx, "failed to identify the signed-in calendar account", app.ErrAttr(err), slog.String("provider", id))
		return false, &app.Err_CalendarAuth
	}

	grant := calendar_api.Grant{RefreshToken: token.RefreshToken, AccessToken: token.AccessToken, Expiry: token.Expiry, Subject: subject, Email: email}
	if err := s.persistGrant(ctx, userID, id, p, grant); err != nil {
		return false, &app.Err_CalendarAuth
	}

	return true, nil
}
