package repo

import (
	"context"
	"time"
)

type InsightsRepository interface {
	InsightsTotals(ctx context.Context, s InsightsScope, from, to, now time.Time) (InsightsTotals, error)
	InsightsUpcoming(ctx context.Context, s InsightsScope, now time.Time) (int, error)
	InsightsTrend(ctx context.Context, s InsightsScope, from, to, now time.Time, unit, zone string) ([]InsightsBucket, error)
	InsightsLinks(ctx context.Context, s InsightsScope, from, to time.Time, limit int) ([]InsightsLink, error)
	InsightsGuests(ctx context.Context, s InsightsScope, from, to time.Time, limit int) ([]InsightsGuest, error)
}

var _ InsightsRepository = (*Repo)(nil)

func insightsScope(s InsightsScope) (string, int64) {
	return "EXISTS (SELECT 1 FROM event_types h WHERE h.id = b.event_type_id AND h.user_id = $1)", s.UserID
}

func (r *Repo) InsightsTotals(ctx context.Context, s InsightsScope, from, to, now time.Time) (InsightsTotals, error) {
	where, id := insightsScope(s)
	var t InsightsTotals
	err := r.q.QueryRowContext(ctx,
		"SELECT count(*),"+
			" count(*) FILTER (WHERE b.status = 'accepted' AND b.end_at <= $4),"+
			" count(*) FILTER (WHERE b.status = 'canceled'),"+
			" COALESCE(avg(EXTRACT(EPOCH FROM b.end_at - b.start_at) / 60) FILTER (WHERE b.status <> 'canceled'), 0)"+
			" FROM bookings b WHERE "+where+" AND b.start_at >= $2 AND b.start_at < $3",
		id, from, to, now,
	).Scan(&t.Bookings, &t.Completed, &t.Canceled, &t.AverageMinutes)

	return t, err
}

func (r *Repo) InsightsUpcoming(ctx context.Context, s InsightsScope, now time.Time) (int, error) {
	where, id := insightsScope(s)
	var n int
	err := r.q.QueryRowContext(ctx,
		"SELECT count(*) FROM bookings b WHERE "+where+" AND b.status <> 'canceled' AND b.end_at > $2",
		id, now,
	).Scan(&n)

	return n, err
}

func (r *Repo) InsightsTrend(ctx context.Context, s InsightsScope, from, to, now time.Time, unit, zone string) ([]InsightsBucket, error) {
	where, id := insightsScope(s)
	return queryAll(ctx, r.q, scanInsightsBucket,
		"SELECT to_char(date_trunc($5, b.start_at AT TIME ZONE $6), 'YYYY-MM-DD'),"+
			" count(*) FILTER (WHERE b.status <> 'canceled'),"+
			" count(*) FILTER (WHERE b.status = 'accepted' AND b.end_at <= $4),"+
			" count(*) FILTER (WHERE b.status = 'canceled')"+
			" FROM bookings b WHERE "+where+" AND b.start_at >= $2 AND b.start_at < $3"+
			" GROUP BY 1 ORDER BY 1",
		id, from, to, now, unit, zone,
	)
}

func (r *Repo) InsightsLinks(ctx context.Context, s InsightsScope, from, to time.Time, limit int) ([]InsightsLink, error) {
	where, id := insightsScope(s)
	return queryAll(ctx, r.q, scanInsightsLink,
		"SELECT b.title, COALESCE(e.slug, ''), count(*)"+
			" FROM bookings b LEFT JOIN event_types e ON e.id = b.event_type_id"+
			" WHERE "+where+" AND b.start_at >= $2 AND b.start_at < $3 AND b.status <> 'canceled'"+
			" GROUP BY b.title, e.slug ORDER BY count(*) DESC, b.title LIMIT $4",
		id, from, to, limit,
	)
}

func (r *Repo) InsightsGuests(ctx context.Context, s InsightsScope, from, to time.Time, limit int) ([]InsightsGuest, error) {
	where, id := insightsScope(s)
	return queryAll(ctx, r.q, scanInsightsGuest,
		"SELECT (array_agg(b.attendee_name ORDER BY b.start_at DESC, b.id DESC))[1], lower(trim(b.attendee_email)), count(*)"+
			" FROM bookings b WHERE "+where+" AND b.start_at >= $2 AND b.start_at < $3 AND b.status <> 'canceled'"+
			" GROUP BY lower(trim(b.attendee_email)) ORDER BY count(*) DESC, lower(trim(b.attendee_email)) LIMIT $4",
		id, from, to, limit,
	)
}

func scanInsightsBucket(s scanner, b *InsightsBucket) error {
	return s.Scan(&b.Date, &b.Bookings, &b.Completed, &b.Canceled)
}

func scanInsightsLink(s scanner, l *InsightsLink) error {
	return s.Scan(&l.Title, &l.LinkSlug, &l.Bookings)
}

func scanInsightsGuest(s scanner, g *InsightsGuest) error {
	return s.Scan(&g.Name, &g.Email, &g.Bookings)
}
