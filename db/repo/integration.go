package repo

import (
	"context"
	"time"
)

type IntegrationRepository interface {
	IntegrationConnections(ctx context.Context, userID int64) ([]IntegrationConnection, error)
	IntegrationConnection(ctx context.Context, userID int64, provider string) (IntegrationConnection, error)
	SaveIntegrationConnection(ctx context.Context, c IntegrationConnection) error
	UpdateIntegrationCredentials(ctx context.Context, userID int64, provider string, credentials []byte, now time.Time) error
	SetIntegrationStatus(ctx context.Context, userID int64, provider, status string, now time.Time) error
	DeleteIntegrationConnection(ctx context.Context, userID int64, provider string) error
	AddIntegrationMeeting(ctx context.Context, m IntegrationMeeting) error
	IntegrationMeetings(ctx context.Context, bookingID int64) ([]IntegrationMeeting, error)
	DeleteIntegrationMeeting(ctx context.Context, bookingID int64, provider string) error
}

var _ IntegrationRepository = (*Repo)(nil)

func (r *Repo) IntegrationConnections(ctx context.Context, userID int64) ([]IntegrationConnection, error) {
	return queryAll(ctx, r.q, scanIntegrationConnectionSummary,
		"SELECT user_id, provider, account_id, account_name, status, created_at, updated_at FROM integration_connections WHERE user_id=$1 ORDER BY provider",
		userID,
	)
}

func (r *Repo) IntegrationConnection(ctx context.Context, userID int64, provider string) (IntegrationConnection, error) {
	return queryOne(ctx, r.q, scanIntegrationConnection,
		"SELECT user_id, provider, account_id, account_name, credentials_enc, status, created_at, updated_at FROM integration_connections WHERE user_id=$1 AND provider=$2",
		userID, provider,
	)
}

func (r *Repo) SaveIntegrationConnection(ctx context.Context, c IntegrationConnection) error {
	_, err := r.q.ExecContext(ctx,
		"INSERT INTO integration_connections (user_id,provider,account_id,account_name,credentials_enc,status,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$7)"+
			" ON CONFLICT (user_id,provider) DO UPDATE SET account_id=EXCLUDED.account_id,account_name=EXCLUDED.account_name,credentials_enc=EXCLUDED.credentials_enc,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at",
		c.UserID, c.Provider, c.AccountID, c.AccountName, c.CredentialsEnc, c.Status, c.UpdatedAt,
	)
	return translate(err)
}

func (r *Repo) UpdateIntegrationCredentials(ctx context.Context, userID int64, provider string, credentials []byte, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE integration_connections SET credentials_enc=$3, updated_at=$4 WHERE user_id=$1 AND provider=$2",
		userID, provider, credentials, now,
	))
}

func (r *Repo) SetIntegrationStatus(ctx context.Context, userID int64, provider, status string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE integration_connections SET status=$3, updated_at=$4 WHERE user_id=$1 AND provider=$2",
		userID, provider, status, now,
	))
}

func (r *Repo) DeleteIntegrationConnection(ctx context.Context, userID int64, provider string) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM integration_connections WHERE user_id=$1 AND provider=$2",
		userID, provider,
	))
}

func (r *Repo) AddIntegrationMeeting(ctx context.Context, m IntegrationMeeting) error {
	_, err := r.q.ExecContext(ctx,
		"INSERT INTO integration_meetings (booking_id,user_id,provider,meeting_id) VALUES ($1,$2,$3,$4)",
		m.BookingID, m.UserID, m.Provider, m.MeetingID,
	)
	return translate(err)
}

func (r *Repo) IntegrationMeetings(ctx context.Context, bookingID int64) ([]IntegrationMeeting, error) {
	return queryAll(ctx, r.q, scanIntegrationMeeting,
		"SELECT booking_id,user_id,provider,meeting_id FROM integration_meetings WHERE booking_id=$1",
		bookingID,
	)
}

func (r *Repo) DeleteIntegrationMeeting(ctx context.Context, bookingID int64, provider string) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM integration_meetings WHERE booking_id=$1 AND provider=$2",
		bookingID, provider,
	))
}

func scanIntegrationConnectionSummary(s scanner, c *IntegrationConnection) error {
	return s.Scan(&c.UserID, &c.Provider, &c.AccountID, &c.AccountName, &c.Status, &c.CreatedAt, &c.UpdatedAt)
}

func scanIntegrationConnection(s scanner, c *IntegrationConnection) error {
	return s.Scan(&c.UserID, &c.Provider, &c.AccountID, &c.AccountName, &c.CredentialsEnc, &c.Status, &c.CreatedAt, &c.UpdatedAt)
}

func scanIntegrationMeeting(s scanner, m *IntegrationMeeting) error {
	return s.Scan(&m.BookingID, &m.UserID, &m.Provider, &m.MeetingID)
}
