package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type paymentAccounts interface {
	PaymentAccount(context.Context, int64) (string, error)
}

func (s *Service) expireUnpaid(ctx context.Context) {
	if _, err := s.bookings.ExpireUnpaidBookings(ctx, reasonUnpaid, s.now().UTC()); err != nil {
		slog.WarnContext(ctx, "unpaid bookings not expired")
	}
}

func (s *Service) paymentAccount(ctx context.Context, e repo.TblEventType) (string, error) {
	if e.PriceCents == 0 {
		return "", nil
	}

	if s.pay.Gateway == nil {
		return "", &app.Err_PaymentFailed
	}

	account, err := s.pay.Accounts.PaymentAccount(ctx, e.UserID)
	if err != nil {
		return "", err
	}

	if account == "" {
		return "", &app.Err_PaymentFailed
	}

	return account, nil
}

func (s *Service) startCheckout(ctx context.Context, b repo.TblBooking, e repo.TblEventType, hostName, account string, now time.Time) (string, error) {
	manage := s.pay.FrontendURL + "/booking?" + url.Values{"uid": {b.UID}}.Encode()
	checkoutInput := stripe.CheckoutInput{
		Reference:   b.UID,
		Description: app.LimitRunes(e.Title+" with "+hostName, maxPaymentTextRunes),
		Email:       b.AttendeeEmail,
		AmountCents: e.PriceCents,
		Currency:    e.Currency,
		SuccessURL:  manage + "&payment=done",
		CancelURL:   manage + "&payment=canceled",
		ExpiresAt:   now.Add(checkoutTTL),
	}

	checkout, err := s.pay.Gateway.CreateCheckout(ctx, account, checkoutInput)
	if err == nil {
		payment := repo.TblPayment{
			BookingID:         b.ID,
			UserID:            e.UserID,
			StripeAccountID:   account,
			CheckoutSessionID: checkout.SessionID,
			CheckoutURL:       checkout.URL,
			AmountCents:       e.PriceCents,
			Currency:          e.Currency,
			Status:            paymentPending,
			CreatedAt:         now,
		}

		_, err = s.bookings.AddPayment(ctx, payment)
	}

	if err != nil {
		if cancelErr := s.bookings.CancelBookingByUID(ctx, b.UID, reasonUnpaid, now); cancelErr != nil {
			slog.WarnContext(ctx, "unpaid booking not released")
		}

		slog.WarnContext(ctx, "checkout not started")
		return "", &app.Err_PaymentFailed
	}

	return checkout.URL, nil
}

func (s *Service) settle(ctx context.Context, p repo.TblPayment) (repo.TblPayment, error) {
	if s.pay.Gateway == nil || p.Status != paymentPending {
		return p, nil
	}

	state, err := s.pay.Gateway.Checkout(ctx, p.StripeAccountID, p.CheckoutSessionID)
	if err != nil {
		return p, err
	}

	now := s.now().UTC()

	switch {
	case state.Status == stripe.SessionComplete && state.PaymentStatus == stripe.PaymentPaid:
		return s.completePayment(ctx, p, state, now)
	case state.Status == stripe.SessionExpired:
		expired, changed, err := s.bookings.ExpirePayment(ctx, p.CheckoutSessionID, reasonUnpaid, now)
		if err != nil || !changed {
			return p, err
		}

		return expired, nil
	}

	return p, nil
}

func (s *Service) completePayment(ctx context.Context, p repo.TblPayment, state stripe.CheckoutState, now time.Time) (repo.TblPayment, error) {
	result, err := s.bookings.CompletePayment(ctx, p.CheckoutSessionID, state.PaymentIntentID, now)
	if err != nil {
		return p, err
	}

	if result.Confirmed {
		s.paidBooking(ctx, result.Booking)
		return result.Payment, nil
	}

	if result.Updated {
		return s.returnMoney(ctx, result.Payment)
	}

	return result.Payment, nil
}

func (s *Service) paidBooking(ctx context.Context, b repo.TblBooking) {
	ids := []int64{b.ID}
	names, err := s.bookings.BookingHosts(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "paid booking hosts not read")
		return
	}

	hosts := make([]int64, 0, len(names))

	for _, n := range names {
		hosts = append(hosts, n.UserID)
	}

	var place repo.MeetingLocation
	_ = json.Unmarshal(b.LocationOption, &place)
	venue := bookedPlace{location: place.Type, address: place.Address, url: place.URL, sharedLink: s.seatedLink(ctx, b)}
	s.booked(ctx, b, hosts, venue)
}

func (s *Service) Webhook(ctx context.Context, payload []byte, signature string) (bool, error) {
	if s.pay.Gateway == nil {
		return false, &app.Err_NotFound
	}

	ev, err := s.pay.Gateway.VerifyEvent(payload, signature, s.now())
	if err != nil {
		return true, &app.Err_InvalidRequest
	}

	if ev.Type != stripe.EventCheckoutCompleted && ev.Type != stripe.EventCheckoutExpired {
		return false, nil
	}

	p, err := s.bookings.PaymentBySession(ctx, ev.ObjectID)
	if errors.Is(err, repo.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if ev.Account != "" && ev.Account != p.StripeAccountID {
		return false, nil
	}

	_, err = s.settle(ctx, p)
	return false, err
}

func (s *Service) paymentFor(ctx context.Context, bookingID int64) (repo.TblPayment, bool, error) {
	p, err := s.bookings.PaymentByBooking(ctx, bookingID)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblPayment{}, false, nil
	}

	if err != nil {
		return repo.TblPayment{}, false, err
	}

	return p, true, nil
}

func (s *Service) releaseOnCancel(ctx context.Context, b repo.TblBooking) {
	p, ok, err := s.paymentFor(ctx, b.ID)
	if err != nil || !ok {
		if err != nil {
			slog.WarnContext(ctx, "payment not read on cancel")
		}

		return
	}

	now := s.now().UTC()

	switch p.Status {
	case paymentPending:
		if s.pay.Gateway == nil {
			slog.WarnContext(ctx, "checkout not expired on cancel: stripe off")
		} else if err := s.pay.Gateway.ExpireCheckout(ctx, p.StripeAccountID, p.CheckoutSessionID); err != nil {
			slog.WarnContext(ctx, "checkout not expired on cancel")
		}

		if err := s.bookings.SetPaymentStatus(ctx, p.ID, paymentPending, paymentExpired, now); err != nil {
			slog.WarnContext(ctx, "payment not expired on cancel")
		}
	}
}

func (s *Service) returnMoney(ctx context.Context, p repo.TblPayment) (repo.TblPayment, error) {
	if p.PaymentIntentID == "" || s.pay.Gateway == nil {
		return p, &app.Err_PaymentFailed
	}

	if err := s.pay.Gateway.Refund(ctx, p.StripeAccountID, p.PaymentIntentID); err != nil {
		return p, &app.Err_PaymentFailed
	}

	now := s.now().UTC()
	if err := s.bookings.SetPaymentStatus(ctx, p.ID, p.Status, paymentRefunded, now); err != nil {
		return p, err
	}

	p.Status = paymentRefunded
	return p, nil
}

func toPaymentInfo(p repo.TblPayment, withCheckout bool) *PaymentInfo {
	out := &PaymentInfo{Status: p.Status, AmountCents: p.AmountCents, Currency: p.Currency}

	if withCheckout && p.Status == paymentPending {
		out.CheckoutURL = p.CheckoutURL
	}

	return out
}
