package booking

import (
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
		return b.EventTypeID != nil && *b.EventTypeID == rule.link && b.EndAt.Sub(b.StartAt) == rule.dur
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

func (s *Service) seatedLink(ctx context.Context, b repo.TblBooking) int64 {
	if b.EventTypeID == nil {
		return 0
	}

	rules, err := s.bookings.LinkRules(ctx, *b.EventTypeID)
	if err != nil || rules.SeatsPerSlot == 0 {
		return 0
	}

	return *b.EventTypeID
}

func (s *Service) seatLeader(ctx context.Context, sharedLink int64, b repo.TblBooking) (repo.SeatTaker, bool) {
	if sharedLink == 0 {
		return repo.SeatTaker{}, false
	}

	takers, err := s.bookings.SeatTakers(ctx, sharedLink, b.StartAt)
	if err != nil {
		slog.WarnContext(ctx, "seat bookings not read")
		return repo.SeatTaker{}, false
	}

	if len(takers) > 0 && takers[0].BookingID != b.ID {
		return takers[0], true
	}

	return repo.SeatTaker{}, false
}

func (s *Service) otherGuests(ctx context.Context, b repo.TblBooking) ([]string, error) {
	out := []string{}

	if b.EventTypeID == nil || b.Status == repo.BookingCanceled {
		return out, nil
	}

	rules, err := s.bookings.LinkRules(ctx, *b.EventTypeID)
	if err != nil || rules.SeatsPerSlot == 0 || !rules.SeatsShowAttendees {
		return out, nil
	}

	takers, err := s.bookings.SeatTakers(ctx, *b.EventTypeID, b.StartAt)
	if err != nil {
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
