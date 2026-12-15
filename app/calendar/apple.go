package calendar

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"backend/app"
	"backend/http/apple_calendar"
	"backend/http/calendarapi"
)

func (s *Service) ConnectApple(ctx context.Context, userID int64, req AppleConnectRequest) (Connection, error) {
	p, ok := s.provider(Apple)
	username := strings.TrimSpace(req.Username)

	if !ok || !app.ValidEmail(username) || len(username) > maxEmailBytes || req.Password == "" || len(req.Password) > maxPasswordBytes {
		return Connection{}, &app.Err_InvalidRequest
	}

	login := apple_calendar.Credentials{Username: username, Password: req.Password}

	credentials, err := json.Marshal(login)
	if err != nil {
		return Connection{}, technical(ctx, "encode credentials", err)
	}

	cctx, cancel := context.WithTimeout(ctx, appleConnectTimeout)
	defer cancel()

	list, err := p.client.Calendars(cctx, string(credentials))
	if err != nil {
		slog.ErrorContext(ctx, "failed to verify the Apple calendar credentials", app.ErrAttr(err))
		return Connection{}, &app.Err_CalendarAuth
	}

	if len(list) == 0 {
		return Connection{}, &app.Err_InvalidRequest
	}

	grant := calendarapi.Grant{Subject: strings.ToLower(username), Email: username, RefreshToken: string(credentials)}

	if err := s.saveGrant(ctx, userID, Apple, grant, list, s.now().UTC()); err != nil {
		return Connection{}, technical(ctx, "save apple connection", err)
	}

	s.forgetToken(userID, Apple)
	s.forgetBusy(userID)

	conn, err := s.repo.CalendarConnection(ctx, userID, Apple)
	if err != nil {
		return Connection{}, technical(ctx, "load connection", err)
	}

	cals, err := s.repo.ConnectedCalendars(ctx, userID, conn.ID)
	if err != nil {
		return Connection{}, technical(ctx, "load calendars", err)
	}

	return toConnection(conn, cals), nil
}
