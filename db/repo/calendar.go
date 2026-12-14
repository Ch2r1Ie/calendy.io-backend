package repo

import (
	"context"
	"time"
)

const (
	CalendarProviderGoogle = "google"

	CalendarStatusOK        = "ok"
	CalendarStatusReconnect = "reconnect"
)

type CalendarRepository interface {
	CalendarTransaction(ctx context.Context, fn func(CalendarRepository) error) error
	CalendarConnection(ctx context.Context, userID int64, provider string) (TblCalendarConnection, error)
	CalendarConnections(ctx context.Context, userID int64) ([]TblCalendarConnection, error)
	ConnectedCalendars(ctx context.Context, userID, connectionID int64) ([]TblConnectedCalendar, error)
	SaveCalendarConnection(ctx context.Context, c TblCalendarConnection) (TblCalendarConnection, error)
	ReplaceConnectedCalendars(ctx context.Context, userID, connectionID int64, calendars []TblConnectedCalendar) error
	UpdateCalendarToken(ctx context.Context, userID, connectionID int64, refreshTokenEnc []byte, now time.Time) error
	SetCalendarStatus(ctx context.Context, userID, connectionID int64, status string, now time.Time) error
	DeleteCalendarConnection(ctx context.Context, userID int64, provider string) error
	CalendarAccountInUse(ctx context.Context, provider, accountSubject string) (bool, error)
	AddBookingCalendarEvent(ctx context.Context, e TblBookingCalendarEvent) error
	BookingCalendarEvents(ctx context.Context, bookingID int64) ([]TblBookingCalendarEvent, error)
	DeleteBookingCalendarEvent(ctx context.Context, bookingID, userID int64, provider string) error
	DeleteUserBookingCalendarEvents(ctx context.Context, userID int64, provider string) error
}

var _ CalendarRepository = (*Repo)(nil)

const (
	calendarConnectionColumns = "id, user_id, provider, account_subject, account_email, refresh_token_enc, status, created_at, updated_at"
	connectedCalendarColumns  = "connection_id, calendar_id, name, color, is_primary, writable, check_conflicts, is_destination, position"
	bookingCalendarColumns    = "booking_id, user_id, provider, calendar_id, event_id, created_at"
)

func (r *Repo) CalendarTransaction(ctx context.Context, fn func(CalendarRepository) error) error {
	return r.Transaction(ctx, func(tx *Repo) error {
		return fn(tx)
	})
}

func (r *Repo) CalendarConnection(ctx context.Context, userID int64, provider string) (TblCalendarConnection, error) {
	return queryOne(ctx, r.q, scanCalendarConnection,
		"SELECT "+calendarConnectionColumns+" FROM calendar_connections WHERE user_id = $1 AND provider = $2",
		userID, provider,
	)
}

func (r *Repo) CalendarConnections(ctx context.Context, userID int64) ([]TblCalendarConnection, error) {
	return queryAll(ctx, r.q, scanCalendarConnection,
		"SELECT "+calendarConnectionColumns+" FROM calendar_connections WHERE user_id = $1 ORDER BY provider",
		userID,
	)
}

func (r *Repo) ConnectedCalendars(ctx context.Context, userID, connectionID int64) ([]TblConnectedCalendar, error) {
	return queryAll(ctx, r.q, scanConnectedCalendar,
		"SELECT cc.connection_id, cc.calendar_id, cc.name, cc.color, cc.is_primary, cc.writable, cc.check_conflicts, cc.is_destination, cc.position"+
			" FROM connected_calendars cc JOIN calendar_connections c ON c.id = cc.connection_id"+
			" WHERE c.user_id = $1 AND cc.connection_id = $2 ORDER BY cc.position, cc.calendar_id",
		userID, connectionID,
	)
}

func (r *Repo) SaveCalendarConnection(ctx context.Context, c TblCalendarConnection) (TblCalendarConnection, error) {
	return queryOne(ctx, r.q, scanCalendarConnection,
		"INSERT INTO calendar_connections (user_id, provider, account_subject, account_email, refresh_token_enc, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $7) ON CONFLICT (user_id, provider) DO UPDATE SET account_subject = EXCLUDED.account_subject, account_email = EXCLUDED.account_email, refresh_token_enc = EXCLUDED.refresh_token_enc, status = EXCLUDED.status, updated_at = EXCLUDED.updated_at RETURNING "+calendarConnectionColumns,
		c.UserID, c.Provider, c.AccountSubject, c.AccountEmail, c.RefreshTokenEnc, c.Status, c.UpdatedAt,
	)
}

func (r *Repo) ReplaceConnectedCalendars(ctx context.Context, userID, connectionID int64, calendars []TblConnectedCalendar) error {
	return r.Transaction(ctx, func(tx *Repo) error {
		var owner int64
		if err := tx.q.QueryRowContext(ctx,
			"SELECT user_id FROM calendar_connections WHERE id = $1 AND user_id = $2 FOR UPDATE",
			connectionID, userID,
		).Scan(&owner); err != nil {
			return translate(err)
		}

		if _, err := tx.q.ExecContext(ctx, "DELETE FROM connected_calendars WHERE connection_id = $1", connectionID); err != nil {
			return err
		}

		for _, cal := range calendars {
			if _, err := tx.q.ExecContext(ctx,
				"INSERT INTO connected_calendars ("+connectedCalendarColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
				connectionID, cal.CalendarID, cal.Name, cal.Color, cal.Primary, cal.Writable, cal.CheckConflicts, cal.IsDestination, cal.Position,
			); err != nil {
				return translate(err)
			}
		}

		return nil
	})
}

func (r *Repo) UpdateCalendarToken(ctx context.Context, userID, connectionID int64, refreshTokenEnc []byte, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE calendar_connections SET refresh_token_enc = $3, updated_at = $4 WHERE id = $1 AND user_id = $2",
		connectionID, userID, refreshTokenEnc, now,
	))
}

func (r *Repo) SetCalendarStatus(ctx context.Context, userID, connectionID int64, status string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE calendar_connections SET status = $3, updated_at = $4 WHERE id = $1 AND user_id = $2",
		connectionID, userID, status, now,
	))
}

func (r *Repo) DeleteCalendarConnection(ctx context.Context, userID int64, provider string) error {
	return r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.DeleteUserBookingCalendarEvents(ctx, userID, provider); err != nil {
			return err
		}

		return affectedOne(tx.q.ExecContext(ctx,
			"DELETE FROM calendar_connections WHERE user_id = $1 AND provider = $2",
			userID, provider,
		))
	})
}

func (r *Repo) CalendarAccountInUse(ctx context.Context, provider, accountSubject string) (bool, error) {
	var inUse bool
	err := r.q.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM calendar_connections WHERE provider = $1 AND account_subject = $2)",
		provider, accountSubject,
	).Scan(&inUse)

	return inUse, err
}

func (r *Repo) AddBookingCalendarEvent(ctx context.Context, e TblBookingCalendarEvent) error {
	_, err := r.q.ExecContext(ctx,
		"INSERT INTO booking_calendar_events ("+bookingCalendarColumns+") VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (booking_id, user_id, provider) DO UPDATE SET calendar_id = EXCLUDED.calendar_id, event_id = EXCLUDED.event_id, created_at = EXCLUDED.created_at",
		e.BookingID, e.UserID, e.Provider, e.CalendarID, e.EventID, e.CreatedAt,
	)
	return translate(err)
}

func (r *Repo) BookingCalendarEvents(ctx context.Context, bookingID int64) ([]TblBookingCalendarEvent, error) {
	return queryAll(ctx, r.q, scanBookingCalendarEvent,
		"SELECT "+bookingCalendarColumns+" FROM booking_calendar_events WHERE booking_id = $1 ORDER BY user_id, provider",
		bookingID,
	)
}

func (r *Repo) DeleteBookingCalendarEvent(ctx context.Context, bookingID, userID int64, provider string) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM booking_calendar_events WHERE booking_id = $1 AND user_id = $2 AND provider = $3",
		bookingID, userID, provider,
	))
}

func (r *Repo) DeleteUserBookingCalendarEvents(ctx context.Context, userID int64, provider string) error {
	_, err := r.q.ExecContext(ctx,
		"DELETE FROM booking_calendar_events WHERE user_id = $1 AND provider = $2",
		userID, provider,
	)
	return err
}

func scanCalendarConnection(s scanner, c *TblCalendarConnection) error {
	return s.Scan(&c.ID, &c.UserID, &c.Provider, &c.AccountSubject, &c.AccountEmail, &c.RefreshTokenEnc, &c.Status, &c.CreatedAt, &c.UpdatedAt)
}

func scanConnectedCalendar(s scanner, c *TblConnectedCalendar) error {
	return s.Scan(&c.ConnectionID, &c.CalendarID, &c.Name, &c.Color, &c.Primary, &c.Writable, &c.CheckConflicts, &c.IsDestination, &c.Position)
}

func scanBookingCalendarEvent(s scanner, e *TblBookingCalendarEvent) error {
	return s.Scan(&e.BookingID, &e.UserID, &e.Provider, &e.CalendarID, &e.EventID, &e.CreatedAt)
}
