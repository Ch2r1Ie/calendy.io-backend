package booking

import (
	"context"
	"encoding/json"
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

				slog.ErrorContext(
					ctx,
					"failed to refresh the payment status of the guest's booking",
					app.ErrAttr(err),
					slog.Int64("booking_id", v.Booking.ID),
				)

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

		slog.ErrorContext(
			ctx,
			"failed to cancel the booking for the guest",
			app.ErrAttr(err),
		)

		return GuestBooking{}, err
	}

	slog.InfoContext(
		ctx,
		"booking.canceled_by_guest",
		slog.Int64("booking_id", v.Booking.ID),
		slog.String("status_was", v.Booking.Status),
	)

	if v.Booking.Status != repo.BookingAwaitingPay {
		s.notifier.BookingCanceledByGuest(ctx, v.Booking.UID)
	}

	s.releaseOnCancel(ctx, v.Booking)
	s.releaseBooking(ctx, v.Booking)

	return s.refreshedGuestBooking(ctx, v.Booking.UID)
}

func (s *Service) refreshedGuestBooking(ctx context.Context, uid string) (GuestBooking, error) {
	updated, err := s.bookings.BookingByUID(ctx, uid)
	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to reload the guest's booking after cancel",
			app.ErrAttr(err),
		)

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

	if err != nil {
		slog.ErrorContext(
			ctx,
			"failed to load the booking by its uid",
			app.ErrAttr(err),
		)
	}

	return v, err
}

func (s *Service) toGuestBooking(ctx context.Context, v repo.BookingView) (GuestBooking, error) {
	b := v.Booking
	ids := []int64{b.ID}
	names, err := s.bookings.BookingHosts(ctx, ids)
	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to load the hosts for the guest's booking",
			app.ErrAttr(err),
		)

		return GuestBooking{}, err
	}

	hosts := make([]string, 0, len(names))

	for _, n := range names {
		hosts = append(hosts, app.DisplayName(n.Name, n.Email))
	}

	out := GuestBooking{
		UID:                 b.UID,
		Title:               b.Title,
		Start:               b.StartAt.UTC(),
		End:                 b.EndAt.UTC(),
		JoinFrom:            joinFrom(b),
		JoinUntil:           joinUntil(b),
		Status:              b.Status,
		Attendee:            GuestAttendee{Name: b.AttendeeName, TimeZone: b.AttendeeTimeZone},
		Notes:               b.Notes,
		Hosts:               hosts,
		CancelReason:        b.CancelReason,
		CanCancel:           guestCanCancel(b, s.now().UTC()),
		Addons:              repo.ParseAddons(b.Addons),
		ConfirmationTitle:   v.ConfirmationTitle,
		ConfirmationMessage: v.ConfirmationMessage,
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

func bookingPlace(b repo.TblBooking) repo.MeetingLocation {
	var place repo.MeetingLocation

	_ = json.Unmarshal(b.LocationOption, &place)

	return place
}

func joinFrom(b repo.TblBooking) time.Time {
	return b.StartAt.Add(-joinEarly).UTC()
}

func joinUntil(b repo.TblBooking) time.Time {
	return b.EndAt.Add(joinLate).UTC()
}

func guestCanCancel(b repo.TblBooking, now time.Time) bool {
	return b.Status != repo.BookingCanceled && b.EndAt.After(now)
}

// JoinMeeting hands out an access token for the LiveKit room of a booking. The room name is the
// booking's unguessable uid, and the token only works while the meeting is about to start or
// running, so a leaked link is useless before and after it.
func (s *Service) JoinMeeting(ctx context.Context, uid string, req JoinRequest) (JoinResponse, error) {
	name := joinName(req.Name)
	if utf8.RuneCountInString(name) > maxNameRunes {
		return JoinResponse{}, &app.Err_InvalidRequest
	}

	v, err := s.bookingByUID(ctx, uid)
	if err != nil {
		return JoinResponse{}, err
	}

	b := v.Booking

	if bookingPlace(b).Type != locationLiveKit || b.Status != repo.BookingAccepted {
		return JoinResponse{}, &app.Err_NotFound
	}

	now := s.now().UTC()
	if now.Before(joinFrom(b)) || now.After(joinUntil(b)) {
		return JoinResponse{}, &app.Err_Conflict
	}

	identity, err := newIdentity()
	if err != nil {
		slog.ErrorContext(ctx, "failed to create the identity for the meeting guest", app.ErrAttr(err), slog.Int64("booking_id", b.ID))

		return JoinResponse{}, err
	}

	token, err := s.live.joinToken(b.UID, identity, name, now, now.Add(joinTokenTTL))
	if err != nil {
		slog.ErrorContext(ctx, "failed to sign the meeting access token", app.ErrAttr(err), slog.Int64("booking_id", b.ID))

		return JoinResponse{}, err
	}

	return JoinResponse{URL: s.live.URL, Token: token}, nil
}
