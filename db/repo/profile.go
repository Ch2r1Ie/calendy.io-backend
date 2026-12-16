package repo

import (
	"context"
	"time"
)

type ProfileRepository interface {
	SaveProfile(ctx context.Context, u TblUser, now time.Time) error
	SetPicture(ctx context.Context, id int64, picture string, now time.Time) error
	DeleteUser(ctx context.Context, id int64, deleteIdentity func(context.Context) error) error
}

var _ ProfileRepository = (*Repo)(nil)

type PublicProfileRepository interface {
	UserRepository
	EventTypeRepository
}

var _ PublicProfileRepository = (*Repo)(nil)

func (r *Repo) SaveProfile(ctx context.Context, u TblUser, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE users SET name = $2, handle = $3, headline = $4, bio = $5, location = $6, website = $7, socials = $8,"+
			" time_zone = $9, time_format = $10, week_start = $11, updated_at = $12 WHERE id = $1",
		u.ID, u.Name, u.Handle, u.Headline, u.Bio, u.Location, u.Website, u.Socials,
		u.TimeZone, u.TimeFormat, u.WeekStart, now,
	))
}

func (r *Repo) SetPicture(ctx context.Context, id int64, picture string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx, "UPDATE users SET picture = $2, updated_at = $3 WHERE id = $1", id, picture, now))
}

func (r *Repo) DeleteUser(ctx context.Context, id int64, deleteIdentity func(context.Context) error) error {
	return r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.lockUser(ctx, id); err != nil {
			return err
		}

		var connected bool
		if err := tx.q.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM integration_connections WHERE user_id = $1 AND provider = 'stripe')", id,
		).Scan(&connected); err != nil {
			return err
		}
		if connected {
			return ErrStripeConnected
		}

		var unsettled bool
		if err := tx.q.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM bookings b JOIN event_types e ON e.id = b.event_type_id LEFT JOIN payments p ON p.booking_id = b.id"+
				" WHERE e.user_id = $1 AND (b.status = 'awaiting-payment' OR p.status IN ('pending', 'expired', 'refund-due'))) ", id,
		).Scan(&unsettled); err != nil {
			return err
		}
		if unsettled {
			return ErrUnsettledPayments
		}

		if _, err := tx.q.ExecContext(ctx,
			"DELETE FROM bookings WHERE event_type_id IN (SELECT id FROM event_types WHERE user_id = $1)",
			id,
		); err != nil {
			return err
		}

		if err := affectedOne(tx.q.ExecContext(ctx, "DELETE FROM users WHERE id = $1", id)); err != nil {
			return err
		}

		return deleteIdentity(ctx)
	})
}
