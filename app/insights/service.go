package insights

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	insights repo.InsightsRepository
	now      func() time.Time
}

func NewService(insights repo.InsightsRepository, now func() time.Time) *Service {
	return &Service{insights: insights, now: now}
}

func (s *Service) Bookings(ctx context.Context, userID int64, req Request) (Response, error) {
	from, err1 := time.Parse(time.RFC3339, req.From)
	to, err2 := time.Parse(time.RFC3339, req.To)
	if err1 != nil || err2 != nil || !to.After(from) || to.Sub(from) > maxSpan {
		return Response{}, &app.Err_InvalidRequest
	}

	zone := strings.TrimSpace(req.TimeZone)
	loc, ok := app.LoadTimeZone(zone)
	if !ok {
		return Response{}, &app.Err_InvalidRequest
	}

	from, to = from.UTC(), to.UTC()

	scope := repo.InsightsScope{UserID: userID}

	now := s.now().UTC()
	span := to.Sub(from)
	unit := unitFor(span)

	totals, err := s.insights.InsightsTotals(ctx, scope, from, to, now)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking totals for the period", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	previous, err := s.insights.InsightsTotals(ctx, scope, from.Add(-span), from, now)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking totals for the previous period", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	upcoming, err := s.insights.InsightsUpcoming(ctx, scope, now)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the upcoming bookings", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	rows, err := s.insights.InsightsTrend(ctx, scope, from, to, now, unit, zone)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking trend", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	links, err := s.insights.InsightsLinks(ctx, scope, from, to, topLimit)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the top booked links", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	guests, err := s.insights.InsightsGuests(ctx, scope, from, to, topLimit)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the top guests", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Response{}, err
	}

	out := Response{
		From:         from,
		To:           to,
		Unit:         unit,
		TimeZone:     zone,
		Totals:       toTotals(totals, upcoming),
		Previous:     toTotals(previous, upcoming),
		Trend:        fillTrend(rows, from, to, loc, unit),
		PopularLinks: make([]Link, 0, len(links)),
		TopGuests:    make([]Guest, 0, len(guests)),
	}

	for _, l := range links {
		out.PopularLinks = append(out.PopularLinks, Link{Title: l.Title, LinkSlug: l.LinkSlug, Bookings: l.Bookings})
	}

	for _, guest := range guests {
		out.TopGuests = append(out.TopGuests, Guest{Name: guest.Name, Email: guest.Email, Bookings: guest.Bookings})
	}

	return out, nil
}

func unitFor(span time.Duration) string {
	switch {
	case span <= daySpanLimit:
		return unitDay
	case span <= weekSpanMax:
		return unitWeek
	default:
		return unitMonth
	}
}

func toTotals(t repo.InsightsTotals, upcoming int) Totals {
	return Totals{
		Bookings:       t.Bookings,
		Completed:      t.Completed,
		Upcoming:       upcoming,
		Canceled:       t.Canceled,
		AverageMinutes: int(math.Round(t.AverageMinutes)),
	}
}

func bucketStart(t time.Time, unit string) time.Time {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())

	switch unit {
	case unitWeek:
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case unitMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	default:
		return day
	}
}

func nextBucket(t time.Time, unit string) time.Time {
	switch unit {
	case unitWeek:
		return t.AddDate(0, 0, 7)
	case unitMonth:
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}

func fillTrend(rows []repo.InsightsBucket, from, to time.Time, loc *time.Location, unit string) []Bucket {
	byDate := make(map[string]repo.InsightsBucket, len(rows))

	for _, r := range rows {
		byDate[r.Date] = r
	}

	end := to.In(loc)
	out := []Bucket{}

	for d := bucketStart(from.In(loc), unit); d.Before(end); d = nextBucket(d, unit) {
		key := d.Format(dateLayout)
		r := byDate[key]
		out = append(out, Bucket{Date: key, Bookings: r.Bookings, Completed: r.Completed, Canceled: r.Canceled})
	}

	return out
}
