package booking

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"backend/app"
	"backend/db/repo"
)

type calendarSync interface {
	AddBookingEvents(ctx context.Context, bookingID int64, hostUserIDs []int64, ev app.CalendarEvent) (string, error)
	RemoveBookingEvents(ctx context.Context, bookingID int64) error
}

type meetings interface {
	VideoReady(context.Context, int64, string) (bool, error)
	CreateMeeting(context.Context, int64, int64, string, string, string, time.Time, time.Time) (string, error)
	RemoveMeetings(context.Context, int64) error
}

type bookedPlace struct {
	location   string
	address    string
	url        string
	sharedLink int64
}

func isVideo(location string) bool {
	return location == locationZoom || location == locationTeams
}

func (s *Service) booked(ctx context.Context, b repo.TblBooking, hosts []int64, place bookedPlace) {
	ctx = context.WithoutCancel(ctx)

	go func() {
		ctx, cancel := context.WithTimeout(ctx, syncTimeout)
		defer cancel()

		meetURL := s.syncMeeting(ctx, b, hosts, place)
		if meetURL != "" {
			if err := s.bookings.SetBookingMeetingURL(ctx, b.ID, meetURL, s.now().UTC()); err != nil {
				slog.WarnContext(ctx, "booking meeting link not saved")
			}
		}

		s.notifier.BookingConfirmed(ctx, b.UID, meetURL)
	}()
}

func (s *Service) syncMeeting(ctx context.Context, b repo.TblBooking, hosts []int64, place bookedPlace) string {
	if leader, ok := s.seatLeader(ctx, place.sharedLink, b); ok {
		return cmp.Or(leader.MeetingURL, place.url)
	}

	where := s.meetingPlace(ctx, b, hosts, place)
	event := app.CalendarEvent{
		Title:         b.Title + " with " + b.AttendeeName,
		Description:   b.Notes,
		Location:      where,
		Start:         b.StartAt,
		End:           b.EndAt,
		TimeZone:      b.AttendeeTimeZone,
		AttendeeName:  b.AttendeeName,
		AttendeeEmail: b.AttendeeEmail,
		Meet:          place.location == locationMeet,
	}

	meetURL, err := s.calendar.AddBookingEvents(ctx, b.ID, hosts, event)
	if err != nil {
		slog.WarnContext(ctx, "booking calendar events not all added", slog.Int("hosts", len(hosts)))
	}

	if meetURL == "" && isVideo(place.location) {
		return where
	}

	return meetURL
}

func (s *Service) meetingPlace(ctx context.Context, b repo.TblBooking, hosts []int64, place bookedPlace) string {
	switch {
	case place.location == locationInPerson:
		return place.address
	case place.url != "" || !isVideo(place.location) || s.video == nil || len(hosts) == 0:
		return place.url
	}

	url, err := s.video.CreateMeeting(ctx, b.ID, hosts[0], place.location, b.Title, b.Notes, b.StartAt, b.EndAt)
	if err != nil {
		slog.WarnContext(ctx, "booking video meeting not created")
	}

	return url
}

func (s *Service) releaseBooking(ctx context.Context, b repo.TblBooking) {
	if shared := s.seatedLink(ctx, b); shared != 0 {
		takers, err := s.bookings.SeatTakers(ctx, shared, b.StartAt)
		if err != nil || len(takers) > 0 {
			return
		}
	}

	s.unbooked(ctx, b.ID)
}

func (s *Service) unbooked(ctx context.Context, bookingID int64) {
	ctx = context.WithoutCancel(ctx)

	go func() {
		ctx, cancel := context.WithTimeout(ctx, syncTimeout)
		defer cancel()

		if err := s.calendar.RemoveBookingEvents(ctx, bookingID); err != nil {
			slog.WarnContext(ctx, "booking calendar events not all removed")
		}

		if s.video != nil {
			if err := s.video.RemoveMeetings(ctx, bookingID); err != nil {
				slog.WarnContext(ctx, "booking video meeting not removed")
			}
		}
	}()
}
