package booking

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"backend/app"
	"backend/db/repo"
)

type recurrence struct {
	weeks int
	max   int
}

func linkRecurrence(e repo.TblEventType) recurrence {
	return recurrence{weeks: e.RecurringIntervalWeeks, max: e.RecurringMax}
}

func sessionStarts(first time.Time, zone *time.Location, weeks, n int) []time.Time {
	local := first.In(zone)
	out := make([]time.Time, n)

	for i := range out {
		out[i] = time.Date(local.Year(), local.Month(), local.Day()+7*weeks*i, local.Hour(), local.Minute(), local.Second(), 0, zone).UTC()
	}

	return out
}

func seriesStarts(r recurrence, o offer, first time.Time, count int) ([]time.Time, error) {
	if count < 2 || r.max == 0 || count > r.max {
		return nil, &app.Err_InvalidRequest
	}

	zone := o.zone
	if zone == nil {
		zone = time.UTC
	}

	return sessionStarts(first, zone, r.weeks, count), nil
}

func (s *Service) Occurrences(ctx context.Context, handle, slug string, req OccurrencesRequest) (OccurrencesResponse, error) {
	first, err := parseStart(req.Start)
	if err != nil {
		return OccurrencesResponse{}, err
	}

	u, e, err := s.userLink(ctx, handle, slug)
	if err != nil {
		return OccurrencesResponse{}, err
	}

	minutes, err := chooseDuration(e, req.Duration)
	if err != nil {
		return OccurrencesResponse{}, err
	}

	o := userOffer(u, e, minutes)
	startsAt, err := seriesStarts(linkRecurrence(e), o, first, req.Count)
	if err != nil {
		return OccurrencesResponse{}, err
	}

	s.expireUnpaid(ctx)
	now := s.now().UTC()
	out := OccurrencesResponse{Occurrences: make([]Occurrence, 0, len(startsAt))}

	for i, st := range startsAt {
		err := s.checkSlot(ctx, o, st, now, i == 0)
		if err != nil && !errors.Is(err, &app.Err_SlotUnavailable) {
			return OccurrencesResponse{}, err
		}

		out.Occurrences = append(out.Occurrences, Occurrence{Start: st, End: st.Add(o.dur), Available: err == nil})
	}

	return out, nil
}

func (s *Service) bookSeries(ctx context.Context, o offer, g guest, tpl repo.TblBooking, startsAt []time.Time) ([]repo.TblBooking, error) {
	s.expireUnpaid(ctx)
	now := s.now().UTC()

	for i, st := range startsAt {
		if err := s.checkSlot(ctx, o, st, now, i == 0); err != nil {
			return nil, err
		}
	}

	seriesUID := app.RandomToken(uidBytes)
	rows := make([]repo.TblBooking, len(startsAt))

	for i, st := range startsAt {
		row := tpl
		row.UID = app.RandomToken(uidBytes)
		row.StartAt, row.EndAt = st, st.Add(o.dur)
		row.SeriesUID, row.SeriesIndex, row.SeriesTotal = seriesUID, i+1, len(startsAt)
		fillGuest(&row, g, now)
		rows[i] = row
	}

	guard := func(i int, busy []repo.Busy) error {
		if app.Overlaps(busyByHost(busy)[o.userID], rows[i].StartAt.Add(-o.before), rows[i].EndAt.Add(o.after)) {
			return repo.ErrSlotTaken
		}

		return nil
	}

	out, err := s.bookings.AddBookingSeries(ctx, rows, o.userID, repo.Buffer{Before: o.before, After: o.after}, guard)
	if errors.Is(err, repo.ErrSlotTaken) {
		return nil, &app.Err_SlotUnavailable
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to book the recurring series", app.ErrAttr(err), slog.Int64("host_id", o.userID), slog.Int64("event_type_id", tpl.EventTypeID))
	}

	return out, err
}

func sessions(bs []repo.TblBooking) []Session {
	out := make([]Session, len(bs))

	for i, b := range bs {
		out[i] = Session{UID: b.UID, Start: b.StartAt.UTC(), End: b.EndAt.UTC()}
	}

	return out
}

func uids(bs []repo.TblBooking) []string {
	out := make([]string, len(bs))

	for i, b := range bs {
		out[i] = b.UID
	}

	return out
}

func (s *Service) bookedSeries(ctx context.Context, bs []repo.TblBooking, hosts []int64, place bookedPlace) {
	ctx = context.WithoutCancel(ctx)

	go func() {
		for _, b := range bs {
			func() {
				ctx, cancel := context.WithTimeout(ctx, syncTimeout)
				defer cancel()

				if meetURL := s.syncMeeting(ctx, b, hosts, place); meetURL != "" {
					if err := s.bookings.SetBookingMeetingURL(ctx, b.ID, meetURL, s.now().UTC()); err != nil {
						slog.ErrorContext(ctx, "failed to save the meeting link on the series booking", app.ErrAttr(err), slog.Int64("booking_id", b.ID))
					}
				}
			}()
		}

		s.notifier.SeriesConfirmed(ctx, uids(bs))
	}()
}

func (s *Service) cancelSeries(ctx context.Context, b repo.TblBooking, reason string, byHost bool) error {
	canceled, err := s.bookings.CancelSeries(ctx, b.SeriesUID, reason, s.now().UTC())
	if err != nil {
		slog.ErrorContext(ctx, "failed to cancel the recurring series", app.ErrAttr(err))

		return err
	}

	if len(canceled) == 0 {
		return &app.Err_Conflict
	}

	s.notifier.SeriesCanceled(ctx, uids(canceled), byHost)

	for _, c := range canceled {
		s.releaseOnCancel(ctx, c)
		s.releaseBooking(ctx, c)
	}

	return nil
}

func parseStart(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, &app.Err_InvalidRequest
	}

	return t.UTC(), nil
}
