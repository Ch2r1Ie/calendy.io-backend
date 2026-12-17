package calendar

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"backend/app"
	"backend/config"
	"backend/db/repo"
	"backend/http/calendar_api"
)

type Service struct {
	repo        repo.CalendarRepository
	providers   []provider
	tokenKey    []byte
	frontendURL string
	cookieSec   bool
	state       app.StateSigner
	now         func() time.Time

	tokenMu sync.Mutex
	tokens  map[tokenSlot]*accessToken

	busyMu sync.Mutex
	busy   map[busyKey]busyEntry
}

func NewService(r repo.CalendarRepository, clients map[string]calendar_api.Client, tokenKey []byte, auth config.Auth, now func() time.Time) *Service {
	var providers []provider

	for _, p := range providerSpecs {
		if client := clients[p.id]; client != nil {
			p.client = client
			providers = append(providers, p)
		}
	}

	return &Service{
		repo:        r,
		providers:   providers,
		tokenKey:    tokenKey,
		frontendURL: strings.TrimRight(auth.FrontendURL, "/"),
		cookieSec:   auth.CookieSecure,
		state:       app.NewStateSigner(auth.StateKey, "calendar"),
		now:         now,
		tokens:      make(map[tokenSlot]*accessToken),
		busy:        make(map[busyKey]busyEntry),
	}
}

func technical(ctx context.Context, what string, err error) error {
	slog.ErrorContext(ctx, "calendar."+what+" failed", app.ErrAttr(err))
	return &app.Err_Technical
}

func (s *Service) connection(ctx context.Context, userID int64, id string) (repo.TblCalendarConnection, error) {
	conn, err := s.repo.CalendarConnection(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblCalendarConnection{}, &app.Err_NotFound
	}

	if err != nil {
		return repo.TblCalendarConnection{}, technical(ctx, "load connection", err)
	}

	return conn, nil
}

func (s *Service) List(ctx context.Context, userID int64) (CalendarsResponse, error) {
	available := make([]string, 0, len(s.providers))

	for _, p := range s.providers {
		available = append(available, p.id)
	}

	conns, err := s.repo.CalendarConnections(ctx, userID)
	if err != nil {
		return CalendarsResponse{}, technical(ctx, "list connections", err)
	}

	out := make([]Connection, 0, len(conns))

	for _, c := range conns {
		cals, err := s.repo.ConnectedCalendars(ctx, userID, c.ID)
		if err != nil {
			return CalendarsResponse{}, technical(ctx, "list calendars", err)
		}

		out = append(out, toConnection(c, cals))
	}

	return CalendarsResponse{Available: available, Connections: out}, nil
}

func (s *Service) SaveCalendars(ctx context.Context, userID int64, id string, req SaveCalendarsRequest) (Connection, error) {
	if _, ok := specFor(id); !ok {
		return Connection{}, &app.Err_NotFound
	}

	if len(req.Calendars) > maxCalendars || len(req.Destination) > maxCalendarIDBytes {
		return Connection{}, &app.Err_InvalidRequest
	}

	conn, err := s.connection(ctx, userID, id)
	if err != nil {
		return Connection{}, err
	}

	cals, err := s.repo.ConnectedCalendars(ctx, userID, conn.ID)
	if err != nil {
		return Connection{}, technical(ctx, "load calendars", err)
	}

	byID := make(map[string]int, len(cals))

	for i, cal := range cals {
		byID[cal.CalendarID] = i
	}

	seen := make(map[string]bool, len(req.Calendars))

	for _, setting := range req.Calendars {
		i, ok := byID[setting.ID]
		if !ok || seen[setting.ID] {
			return Connection{}, &app.Err_InvalidRequest
		}

		seen[setting.ID] = true
		cals[i].CheckConflicts = setting.CheckConflicts
	}

	if req.Destination != "" {
		i, ok := byID[req.Destination]
		if !ok || !cals[i].Writable {
			return Connection{}, &app.Err_InvalidRequest
		}
	}

	for i := range cals {
		cals[i].IsDestination = req.Destination != "" && cals[i].CalendarID == req.Destination
	}

	err = s.repo.ReplaceConnectedCalendars(ctx, userID, conn.ID, cals)
	if errors.Is(err, repo.ErrNotFound) {
		return Connection{}, &app.Err_NotFound
	}

	if err != nil {
		return Connection{}, technical(ctx, "save calendars", err)
	}

	s.forgetBusy(userID)
	return toConnection(conn, cals), nil
}

func (s *Service) Refresh(ctx context.Context, userID int64, id string) (Connection, error) {
	p, ok := s.provider(id)
	if !ok {
		return Connection{}, &app.Err_NotFound
	}

	conn, err := s.connection(ctx, userID, id)
	if err != nil {
		return Connection{}, err
	}

	token, err := s.accessToken(ctx, p, conn, true)
	if err != nil {
		return Connection{}, s.providerError(ctx, conn, err, "refresh calendars")
	}

	cctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()
	list, err := p.client.Calendars(cctx, token)
	if err != nil {
		return Connection{}, s.providerError(ctx, conn, err, "refresh calendars")
	}

	old, err := s.repo.ConnectedCalendars(ctx, userID, conn.ID)
	if err != nil {
		return Connection{}, technical(ctx, "load calendars", err)
	}

	cals := mergeCalendars(conn.ID, list, old)

	if err := s.repo.ReplaceConnectedCalendars(ctx, userID, conn.ID, cals); err != nil {
		return Connection{}, technical(ctx, "save calendars", err)
	}

	if conn.Status != repo.CalendarStatusOK {
		if err := s.repo.SetCalendarStatus(ctx, userID, conn.ID, repo.CalendarStatusOK, s.now().UTC()); err != nil {
			return Connection{}, technical(ctx, "set status", err)
		}

		conn.Status = repo.CalendarStatusOK
	}

	s.forgetBusy(userID)
	return toConnection(conn, cals), nil
}

func (s *Service) Disconnect(ctx context.Context, userID int64, id string) error {
	if _, ok := specFor(id); !ok {
		return &app.Err_NotFound
	}

	conn, err := s.connection(ctx, userID, id)
	if err != nil {
		return err
	}

	err = s.repo.DeleteCalendarConnection(ctx, userID, id)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return technical(ctx, "delete connection", err)
	}

	shared, err := s.repo.CalendarAccountInUse(ctx, id, conn.AccountSubject)
	if err != nil {
		slog.ErrorContext(ctx, "failed to check whether the calendar account is used by another connection", app.ErrAttr(err))
		shared = true
	}

	if p, ok := s.provider(id); ok && !shared {
		if refresh, err := app.Decrypt(s.tokenKey, conn.RefreshTokenEnc); err == nil {
			rctx, cancel := context.WithTimeout(ctx, revokeTimeout)
			if err := p.client.Revoke(rctx, string(refresh)); err != nil {
				slog.ErrorContext(ctx, "failed to revoke the calendar access at the provider", app.ErrAttr(err), slog.String("provider", id))
			}

			cancel()
		}
	}

	s.forgetToken(userID, id)
	s.forgetBusy(userID)
	return nil
}

func (s *Service) providerError(ctx context.Context, conn repo.TblCalendarConnection, err error, what string) error {
	if errors.Is(err, calendar_api.ErrUnauthorized) {
		s.markReconnect(ctx, conn)
		return &app.Err_CalendarAuth
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &app.Err_Technical
	}

	slog.ErrorContext(ctx, "calendar."+what+" failed", app.ErrAttr(err))
	return &app.Err_Technical
}

func (s *Service) markReconnect(ctx context.Context, conn repo.TblCalendarConnection) {
	s.forgetToken(conn.UserID, conn.Provider)

	if conn.Status == repo.CalendarStatusReconnect {
		return
	}

	if err := s.repo.SetCalendarStatus(ctx, conn.UserID, conn.ID, repo.CalendarStatusReconnect, s.now().UTC()); err != nil && !errors.Is(err, repo.ErrNotFound) {
		slog.ErrorContext(ctx, "failed to mark the calendar connection as needing reconnect", app.ErrAttr(err), slog.Int64("user_id", conn.UserID), slog.Int64("connection_id", conn.ID), slog.String("provider", conn.Provider))
	}
}

func toConnection(c repo.TblCalendarConnection, cals []repo.TblConnectedCalendar) Connection {
	out := make([]Calendar, 0, len(cals))

	for _, cal := range cals {
		out = append(out, Calendar{
			ID:             cal.CalendarID,
			Name:           cal.Name,
			Color:          cal.Color,
			Primary:        cal.Primary,
			Writable:       cal.Writable,
			CheckConflicts: cal.CheckConflicts,
			IsDestination:  cal.IsDestination,
		})
	}

	return Connection{
		Provider:  c.Provider,
		Account:   c.AccountEmail,
		Status:    c.Status,
		Calendars: out,
	}
}
