package calendar

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/calendar_api"
)

type tokenSlot struct {
	userID   int64
	provider string
}

type accessToken struct {
	mu     sync.Mutex
	token  string
	expiry time.Time
}

func (s *Service) accessToken(ctx context.Context, p provider, conn repo.TblCalendarConnection, force bool) (string, error) {
	at := s.tokenFor(conn.UserID, p.id)
	at.mu.Lock()
	defer at.mu.Unlock()

	now := s.now()
	if !force && at.token != "" && now.Before(at.expiry) {
		return at.token, nil
	}

	refresh, err := app.Decrypt(s.tokenKey, conn.RefreshTokenEnc)
	if err != nil {
		return "", calendar_api.ErrUnauthorized
	}

	rctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()
	tok, err := p.client.Refresh(rctx, string(refresh))
	if err != nil {
		return "", err
	}

	if tok.RefreshToken != "" && tok.RefreshToken != string(refresh) {
		enc, err := app.Encrypt(s.tokenKey, []byte(tok.RefreshToken))
		if err != nil {
			slog.ErrorContext(ctx, "failed to encrypt the rotated calendar refresh token", app.ErrAttr(err))

			return "", err
		}

		if err := s.repo.UpdateCalendarToken(ctx, conn.UserID, conn.ID, enc, now.UTC()); err != nil {
			slog.ErrorContext(ctx, "failed to store the rotated calendar refresh token", app.ErrAttr(err))

			return "", err
		}
	}

	at.token = tok.AccessToken
	at.expiry = tok.Expiry.Add(-accessTokenMargin)
	return at.token, nil
}

func (s *Service) storeToken(userID int64, id, token string, expiry time.Time) {
	at := s.tokenFor(userID, id)
	at.mu.Lock()
	at.token = token
	at.expiry = expiry.Add(-accessTokenMargin)
	at.mu.Unlock()
}

func (s *Service) tokenFor(userID int64, id string) *accessToken {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	key := tokenSlot{userID: userID, provider: id}
	at, ok := s.tokens[key]
	if !ok {
		at = &accessToken{}
		s.tokens[key] = at
	}

	return at
}

func (s *Service) forgetToken(userID int64, id string) {
	s.tokenMu.Lock()
	slot := tokenSlot{userID: userID, provider: id}
	delete(s.tokens, slot)
	s.tokenMu.Unlock()
}

func (s *Service) withToken(ctx context.Context, p provider, conn repo.TblCalendarConnection, call func(token string) error) error {
	token, err := s.accessToken(ctx, p, conn, false)
	if err != nil {
		return err
	}

	err = call(token)
	if !errors.Is(err, calendar_api.ErrUnauthorized) {
		return err
	}

	token, err = s.accessToken(ctx, p, conn, true)
	if err != nil {
		return err
	}

	return call(token)
}
