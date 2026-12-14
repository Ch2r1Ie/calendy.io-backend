package booking

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

func (s *Service) GuestBooking(ctx context.Context, uid string) (GuestBooking, error) {
	v, err := s.bookingByUID(ctx, uid)
	if err != nil {
		return GuestBooking{}, err
	}

	if v.Booking.Status == repo.BookingAwaitingPay {
		if p, ok, err := s.paymentFor(ctx, v.Booking.ID); err == nil && ok {
			if _, err := s.settle(ctx, p); err != nil {
				slog.WarnContext(ctx, "payment not checked")
			}
		}

		s.expireUnpaid(ctx)

		if v, err = s.bookingByUID(ctx, uid); err != nil {
			return GuestBooking{}, err
		}
	}

	return s.toGuestBooking(ctx, v)
}

func (s *Service) GuestCancel(ctx context.Context, uid string, req ReasonRequest) (GuestBooking, error) {
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		return GuestBooking{}, &app.Err_InvalidRequest
	}

	v, err := s.bookingByUID(ctx, uid)
	if err != nil {
		return GuestBooking{}, err
	}

	now := s.now().UTC()
	if !guestCanCancel(v.Booking, now) {
		return GuestBooking{}, &app.Err_Conflict
	}

	err = s.bookings.CancelBookingByUID(ctx, v.Booking.UID, reason, now)
	if errors.Is(err, repo.ErrNotFound) {
		return GuestBooking{}, &app.Err_Conflict
	}

	if err != nil {
		return GuestBooking{}, err
	}

	if v.Booking.Status != repo.BookingAwaitingPay {
		s.notifier.BookingCanceledByGuest(ctx, v.Booking.UID)
	}

	s.releaseOnCancel(ctx, v.Booking)
	s.releaseBooking(ctx, v.Booking)

	updated, err := s.bookings.BookingByUID(ctx, v.Booking.UID)
	if err != nil {
		return GuestBooking{}, err
	}

	return s.toGuestBooking(ctx, updated)
}

func (s *Service) bookingByUID(ctx context.Context, uid string) (repo.BookingView, error) {
	uid = strings.TrimSpace(uid)
	if uid == "" || utf8.RuneCountInString(uid) > maxUIDRunes {
		return repo.BookingView{}, &app.Err_NotFound
	}

	v, err := s.bookings.BookingByUID(ctx, uid)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.BookingView{}, &app.Err_NotFound
	}

	return v, err
}

func (s *Service) toGuestBooking(ctx context.Context, v repo.BookingView) (GuestBooking, error) {
	b := v.Booking
	ids := []int64{b.ID}
	names, err := s.bookings.BookingHosts(ctx, ids)
	if err != nil {
		return GuestBooking{}, err
	}

	hosts := make([]string, 0, len(names))

	for _, n := range names {
		hosts = append(hosts, app.DisplayName(n.Name, n.Email))
	}

	out := GuestBooking{
		UID:          b.UID,
		Title:        b.Title,
		Start:        b.StartAt.UTC(),
		End:          b.EndAt.UTC(),
		Status:       b.Status,
		Attendee:     GuestAttendee{Name: b.AttendeeName, TimeZone: b.AttendeeTimeZone},
		Notes:        b.Notes,
		Hosts:        hosts,
		CancelReason: b.CancelReason,
		CanCancel:    guestCanCancel(b, s.now().UTC()),
	}

	if v.Location != "" {
		url := v.JoinURL()

		if b.Status == repo.BookingAwaitingPay {
			url = ""
		}

		out.Location = &GuestLocation{Kind: v.Location, Address: v.LocationAddress, URL: url}
	}

	if v.LinkSlug != "" {
		out.Link = &GuestLink{Slug: v.LinkSlug, Handle: v.HostHandle}
	}

	p, ok, err := s.paymentFor(ctx, b.ID)
	if err != nil {
		return GuestBooking{}, err
	}

	if ok {
		out.Payment = toPaymentInfo(p, b.Status == repo.BookingAwaitingPay)
	}

	if out.OtherGuests, err = s.otherGuests(ctx, b); err != nil {
		return GuestBooking{}, err
	}

	return out, nil
}

func guestCanCancel(b repo.TblBooking, now time.Time) bool {
	return b.Status != repo.BookingCanceled && b.EndAt.After(now)
}
