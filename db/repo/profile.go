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

		if _, err := tx.q.ExecContext(ctx,
			"DELETE FROM bookings b WHERE EXISTS (SELECT 1 FROM booking_hosts h WHERE h.booking_id = b.id AND h.user_id = $1)"+
				" AND NOT EXISTS (SELECT 1 FROM booking_hosts h WHERE h.booking_id = b.id AND h.user_id <> $1)",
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
