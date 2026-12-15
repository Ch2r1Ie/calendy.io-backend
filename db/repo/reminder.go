package repo

import (
	"context"
	"time"
)

const (
	Reminder24h = "24h"
	Reminder1h  = "1h"
)

type ReminderRepository interface {
	ClaimReminders(ctx context.Context, kind string, now time.Time, limit int) ([]string, error)
	ReleaseReminders(ctx context.Context, kind string, uids []string) error
}

var _ ReminderRepository = (*Repo)(nil)

func (r *Repo) ClaimReminders(ctx context.Context, kind string, now time.Time, limit int) ([]string, error) {
	column, lower, upper, existed := "reminder_24h_sent_at", "1 hour", "24 hours", "24 hours"
	if kind == Reminder1h {
		column, lower, upper, existed = "reminder_1h_sent_at", "0 seconds", "1 hour", "1 hour"
	}

	return queryAll(ctx, r.q, scanString,
		"UPDATE bookings SET "+column+" = $1 WHERE id IN ("+
			"SELECT id FROM bookings WHERE status = 'accepted' AND "+column+" IS NULL"+
			" AND start_at > $1::timestamptz + interval '"+lower+"' AND start_at <= $1::timestamptz + interval '"+upper+"'"+
			" AND created_at <= start_at - interval '"+existed+"'"+
			" ORDER BY start_at LIMIT $2 FOR UPDATE SKIP LOCKED) RETURNING uid",
		now, limit,
	)
}

func (r *Repo) ReleaseReminders(ctx context.Context, kind string, uids []string) error {
	column := "reminder_24h_sent_at"
	if kind == Reminder1h {
		column = "reminder_1h_sent_at"
	}

	_, err := r.q.ExecContext(ctx, "UPDATE bookings SET "+column+" = NULL WHERE uid = ANY($1)", uids)

	return translate(err)
}
