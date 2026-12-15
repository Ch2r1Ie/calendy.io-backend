package booking

import (
	"backend/app"
	"context"
	"log/slog"
	"time"

	"backend/db/repo"
)

type seatRule struct {
	link  int64
	seats int
	dur   time.Duration
}

func shareSeats(bookings, blockers []repo.Busy, rule *seatRule) ([]repo.Busy, []repo.Busy, map[int64]int) {
	taken := map[int64]int{}

	if rule == nil || rule.seats == 0 {
		return bookings, blockers, taken
	}

	isSeat := func(b repo.Busy) bool {
		return b.EventTypeID == rule.link && b.EndAt.Sub(b.StartAt) == rule.dur
	}

	for _, b := range bookings {
		if isSeat(b) {
			taken[b.StartAt.UnixNano()]++
		}
	}

	hasRoom := func(start time.Time) bool {
		n, ok := taken[start.UnixNano()]
		return ok && n < rule.seats
	}

	keptBookings := make([]repo.Busy, 0, len(bookings))

	for _, b := range bookings {
		if isSeat(b) && hasRoom(b.StartAt) {
			continue
		}

		keptBookings = append(keptBookings, b)
	}

	keptBlockers := make([]repo.Busy, 0, len(blockers))

	for _, b := range blockers {
		if hasRoom(b.StartAt) && b.EndAt.Sub(b.StartAt) == rule.dur {
			continue
		}

		keptBlockers = append(keptBlockers, b)
	}

	return keptBookings, keptBlockers, taken
}

func (s *Service) seatedLink(ctx context.Context, b repo.TblBooking) (int64, error) {
	rules, err := s.bookings.LinkRules(ctx, b.EventTypeID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the link rules to check seat sharing", app.ErrAttr(err), slog.Int64("booking_id", b.ID), slog.Int64("event_type_id", b.EventTypeID))

		return 0, err
	}

	if rules.SeatsPerSlot == 0 {
		return 0, nil
	}

	return b.EventTypeID, nil
}

func (s *Service) seatLeader(ctx context.Context, sharedLink int64, b repo.TblBooking) (repo.SeatTaker, bool) {
	if sharedLink == 0 {
		return repo.SeatTaker{}, false
	}

	takers, err := s.bookings.SeatTakers(ctx, sharedLink, b.StartAt)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the people holding seats at this time", app.ErrAttr(err), slog.Int64("shared_link_id", sharedLink))
		return repo.SeatTaker{}, false
	}

	if len(takers) > 0 && takers[0].BookingID != b.ID {
		return takers[0], true
	}

	return repo.SeatTaker{}, false
}

func (s *Service) otherGuests(ctx context.Context, b repo.TblBooking) ([]string, error) {
	out := []string{}

	if b.Status == repo.BookingCanceled {
		return out, nil
	}

	rules, err := s.bookings.LinkRules(ctx, b.EventTypeID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the link rules to list the other guests", app.ErrAttr(err), slog.Int64("booking_id", b.ID))

		return out, nil
	}

	if rules.SeatsPerSlot == 0 || !rules.SeatsShowAttendees {
		return out, nil
	}

	takers, err := s.bookings.SeatTakers(ctx, b.EventTypeID, b.StartAt)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the other seat holders", app.ErrAttr(err))

		return nil, err
	}

	for _, t := range takers {
		if t.BookingID != b.ID {
			out = append(out, t.Name)
		}
	}

	return out, nil
}

func linkSeatRule(e repo.TblEventType) *seatRule {
	if e.SeatsPerSlot == 0 {
		return nil
	}

	return &seatRule{link: e.ID, seats: e.SeatsPerSlot, dur: time.Duration(e.DurationMinutes) * time.Minute}
}
