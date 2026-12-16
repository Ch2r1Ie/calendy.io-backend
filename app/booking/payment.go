package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type paymentAccounts interface {
	PaymentAccount(context.Context, int64) (string, error)
}

func (s *Service) expireUnpaid(ctx context.Context) {
	if _, err := s.bookings.ExpireUnpaidBookings(ctx, reasonUnpaid, s.now().UTC(), s.now().UTC().Add(-paymentTTL)); err != nil {
		slog.ErrorContext(ctx, "failed to expire unpaid bookings", app.ErrAttr(err))
	}
}

func (s *Service) paymentAccount(ctx context.Context, e repo.TblEventType) (string, error) {
	if e.PriceCents == 0 {
		return "", nil
	}

	if s.pay.Gateway == nil {
		slog.ErrorContext(ctx, "paid link cannot take bookings: payments are not configured", slog.Int64("event_type_id", e.ID), slog.Int64("user_id", e.UserID))
		return "", &app.Err_PaymentFailed
	}

	account, err := s.pay.Accounts.PaymentAccount(ctx, e.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to find the host's payment account for the booking", app.ErrAttr(err))

		return "", err
	}

	if account == "" {
		slog.ErrorContext(ctx, "paid link cannot take bookings: host has no connected Stripe account", slog.Int64("event_type_id", e.ID), slog.Int64("user_id", e.UserID))
		return "", &app.Err_PaymentFailed
	}

	return account, nil
}

func (s *Service) startCheckout(ctx context.Context, b repo.TblBooking, e repo.TblEventType, hostName, account string, amount int, extras []repo.Addon, now time.Time) (string, error) {
	checkoutSettings := repo.ParseCheckoutMethods(e.CheckoutMethods)
	name := e.Title + " with " + hostName
	if e.CheckoutTitle != "" {
		name = e.CheckoutTitle
	}

	manage := s.pay.FrontendURL + "/booking?" + url.Values{"uid": {b.UID}}.Encode()
	checkoutInput := stripe.CheckoutInput{
		Reference:   strconv.FormatInt(b.ID, 10),
		Description: app.LimitRunes(name, maxPaymentTextRunes),
		Methods:     checkoutSettings,
		Message:     e.CheckoutMessage,
		ImageURL:    e.CheckoutImageURL,
		Email:       b.AttendeeEmail,
		AmountCents: amount,
		Currency:    e.Currency,
		SuccessURL:  manage + "&payment=done",
		CancelURL:   manage + "&payment=canceled",
		ExpiresAt:   now.Add(checkoutTTL),
	}

	for _, a := range extras {
		checkoutInput.Extras = append(checkoutInput.Extras, stripe.Line{Name: app.LimitRunes(a.Name, maxPaymentTextRunes), Cents: a.PriceCents})
		amount += a.PriceCents
	}

	checkout, err := s.pay.Gateway.CreateCheckout(ctx, account, checkoutInput)
	if err == nil {
		payment := repo.TblPayment{
			BookingID:         b.ID,
			StripeAccountID:   account,
			CheckoutSessionID: checkout.SessionID,
			CheckoutURL:       checkout.URL,
			AmountCents:       amount,
			Currency:          e.Currency,
			Status:            paymentPending,
			CreatedAt:         now,
		}

		_, err = s.bookings.AddPayment(ctx, payment)
	}

	if err != nil {
		if checkout.SessionID != "" {
			if expireErr := s.pay.Gateway.ExpireCheckout(ctx, account, checkout.SessionID); expireErr != nil {
				slog.ErrorContext(ctx, "failed to expire the checkout session left over from a failed payment start", app.ErrAttr(expireErr), slog.Int64("booking_id", b.ID))
			}
		}

		if cancelErr := s.bookings.CancelBookingByUID(ctx, b.UID, reasonUnpaid, now); cancelErr != nil {
			slog.ErrorContext(ctx, "failed to release the booking after the payment could not be started", app.ErrAttr(cancelErr), slog.Int64("booking_id", b.ID))
		}

		slog.ErrorContext(ctx, "failed to start the booking's payment checkout", app.ErrAttr(err), slog.Int64("booking_id", b.ID), slog.Int64("event_type_id", e.ID), slog.Int("amount_cents", amount), slog.String("currency", e.Currency))

		return "", &app.Err_PaymentFailed
	}

	return checkout.URL, nil
}

func (s *Service) settle(ctx context.Context, p repo.TblPayment) (repo.TblPayment, error) {
	if s.pay.Gateway == nil {
		return p, nil
	}

	switch p.Status {
	case paymentRefundDue:
		return s.returnMoney(ctx, p)
	case paymentPending, paymentExpired:
	default:
		return p, nil
	}

	state, err := s.pay.Gateway.Checkout(ctx, p.StripeAccountID, p.CheckoutSessionID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to read the checkout session state from the payment provider", app.ErrAttr(err), slog.Int64("payment_id", p.ID), slog.Int64("booking_id", p.BookingID))

		return p, err
	}

	now := s.now().UTC()

	switch {
	case state.Status == stripe.SessionComplete && state.PaymentStatus == stripe.PaymentPaid:
		return s.completePayment(ctx, p, state, now)
	case state.Status == stripe.SessionExpired:
		expired, changed, err := s.bookings.ExpirePayment(ctx, p.CheckoutSessionID, reasonUnpaid, now)
		if err != nil {
			slog.ErrorContext(ctx, "failed to expire the unpaid booking payment", app.ErrAttr(err), slog.Int64("payment_id", p.ID))

			return p, err
		}

		if !changed {
			return p, nil
		}

		slog.InfoContext(ctx, "booking.payment_expired", slog.Int64("payment_id", p.ID), slog.Int64("booking_id", p.BookingID))

		return expired, nil
	}

	return p, nil
}

func (s *Service) completePayment(ctx context.Context, p repo.TblPayment, state stripe.CheckoutState, now time.Time) (repo.TblPayment, error) {
	if state.PaymentIntentID == "" {
		return p, &app.Err_PaymentFailed
	}

	if state.AmountCents != p.AmountCents || !strings.EqualFold(state.Currency, p.Currency) {
		slog.ErrorContext(ctx, "the amount Stripe took differs from the amount of the booking payment", slog.String("error", "amount mismatch"), slog.Int64("payment_id", p.ID), slog.Int64("booking_id", p.BookingID), slog.Int("expected_cents", p.AmountCents), slog.Int("paid_cents", state.AmountCents))
	}

	result, err := s.bookings.CompletePayment(ctx, p.CheckoutSessionID, state.PaymentIntentID, now)
	if err != nil {
		slog.ErrorContext(ctx, "failed to confirm the booking after payment", app.ErrAttr(err), slog.Int64("payment_id", p.ID), slog.Int64("booking_id", p.BookingID))

		return p, err
	}

	slog.InfoContext(ctx, "booking.payment_completed", slog.Int64("payment_id", p.ID), slog.Int64("booking_id", p.BookingID), slog.Bool("confirmed", result.Confirmed), slog.Bool("refund_needed", !result.Confirmed && result.Updated), slog.Int("amount_cents", p.AmountCents))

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
		slog.ErrorContext(ctx, "failed to load the hosts of the paid booking", app.ErrAttr(err), slog.Int64("booking_id", b.ID))
		return
	}

	hosts := make([]int64, 0, len(names))

	for _, n := range names {
		hosts = append(hosts, n.UserID)
	}

	var place repo.MeetingLocation
	_ = json.Unmarshal(b.LocationOption, &place)
	shared, _ := s.seatedLink(ctx, b)
	venue := bookedPlace{location: place.Type, address: place.Address, url: place.URL, sharedLink: shared}
	s.booked(ctx, b, hosts, venue)
}

func (s *Service) Webhook(ctx context.Context, payload []byte, signature string) (bool, error) {
	if s.pay.Gateway == nil {
		return false, &app.Err_NotFound
	}

	ev, err := s.pay.Gateway.VerifyEvent(payload, signature, s.now())
	if err != nil {
		slog.ErrorContext(ctx, "payment webhook was rejected because its signature is invalid", app.ErrAttr(err))
		return true, &app.Err_InvalidRequest
	}

	switch ev.Type {
	case stripe.EventCheckoutCompleted, stripe.EventCheckoutExpired, stripe.EventAsyncPaymentPaid:
	default:
		return false, nil
	}

	p, err := s.bookings.PaymentBySession(ctx, ev.ObjectID)
	if errors.Is(err, repo.ErrNotFound) {
		return false, s.passEvent(ctx, ev)
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to match the payment webhook to a booking", app.ErrAttr(err))

		return false, err
	}

	if ev.Account != "" && ev.Account != p.StripeAccountID {
		return false, nil
	}

	_, err = s.settle(ctx, p)
	return false, err
}

func (s *Service) passEvent(ctx context.Context, ev stripe.Event) error {
	if s.pay.Passes == nil {
		return nil
	}

	return s.pay.Passes.Webhook(ctx, ev)
}

func (s *Service) paymentFor(ctx context.Context, bookingID int64) (repo.TblPayment, bool, error) {
	p, err := s.bookings.PaymentByBooking(ctx, bookingID)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblPayment{}, false, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the payment of the booking", app.ErrAttr(err), slog.Int64("booking_id", bookingID))

		return repo.TblPayment{}, false, err
	}

	return p, true, nil
}

// RetryRefunds refunds the payments that were taken for a booking that could not be confirmed and whose refund did
// not go through yet. It returns how many were refunded. The refund is idempotent, so running it on several servers
// at once is safe.
func (s *Service) RetryRefunds(ctx context.Context) int {
	if s.pay.Gateway == nil {
		return 0
	}

	due, err := s.bookings.RefundDuePayments(ctx, s.now().UTC().Add(-refundRetryAfter), refundRetryBatch)
	if err != nil {
		slog.ErrorContext(ctx, "failed to list the payments waiting for a refund", app.ErrAttr(err))

		return 0
	}

	refunded := 0

	for _, p := range due {
		if ctx.Err() != nil {
			break
		}

		if _, err := s.returnMoney(ctx, p); err != nil {
			slog.ErrorContext(ctx, "refund retry failed, will try again", app.ErrAttr(err), slog.Int64("booking_id", p.BookingID), slog.Int64("payment_id", p.ID))
			continue
		}

		refunded++
	}

	if refunded > 0 {
		slog.InfoContext(ctx, "booking.refunds_retried", slog.Int("refunded", refunded), slog.Int("waiting", len(due)-refunded))
	}

	return refunded
}

func (s *Service) retryRefund(ctx context.Context, bookingID int64) {
	p, ok, err := s.paymentFor(ctx, bookingID)
	if err != nil || !ok || p.Status != paymentRefundDue {
		return
	}

	if _, err := s.settle(ctx, p); err != nil {
		slog.ErrorContext(ctx, "failed to retry the refund of the guest's payment", app.ErrAttr(err), slog.Int64("booking_id", bookingID), slog.Int64("payment_id", p.ID))
	}
}

func (s *Service) releaseOnCancel(ctx context.Context, b repo.TblBooking) {
	p, ok, err := s.paymentFor(ctx, b.ID)
	if err != nil || !ok {
		if err != nil {
			slog.ErrorContext(ctx, "failed to load the payment of the canceled booking", app.ErrAttr(err), slog.Int64("booking_id", b.ID))
		}

		return
	}

	now := s.now().UTC()

	switch p.Status {
	case paymentPending:
		if s.pay.Gateway == nil {
			slog.ErrorContext(ctx, "cannot expire the checkout of the canceled booking because payments are disabled", slog.String("error", "stripe disabled"), slog.Int64("booking_id", b.ID), slog.Int64("payment_id", p.ID))

			return
		}

		if err := s.pay.Gateway.ExpireCheckout(ctx, p.StripeAccountID, p.CheckoutSessionID); err != nil {
			slog.ErrorContext(ctx, "failed to expire the checkout of the canceled booking", app.ErrAttr(err), slog.Int64("booking_id", b.ID), slog.Int64("payment_id", p.ID))

			return
		}

		if err := s.bookings.SetPaymentStatus(ctx, p.ID, paymentPending, paymentExpired, now); err != nil {
			slog.ErrorContext(ctx, "failed to mark the payment of the canceled booking as expired", app.ErrAttr(err), slog.Int64("booking_id", b.ID), slog.Int64("payment_id", p.ID))
		}
	}
}

func (s *Service) returnMoney(ctx context.Context, p repo.TblPayment) (repo.TblPayment, error) {
	if p.PaymentIntentID == "" || s.pay.Gateway == nil {
		return p, &app.Err_PaymentFailed
	}

	if err := s.pay.Gateway.Refund(ctx, p.StripeAccountID, p.PaymentIntentID); err != nil {
		slog.ErrorContext(ctx, "failed to refund the guest's payment", app.ErrAttr(err), slog.Int64("booking_id", p.BookingID), slog.Int64("payment_id", p.ID), slog.Int("amount_cents", p.AmountCents))
		return p, &app.Err_PaymentFailed
	}

	now := s.now().UTC()
	if err := s.bookings.SetPaymentStatus(ctx, p.ID, p.Status, paymentRefunded, now); err != nil {
		slog.ErrorContext(ctx, "failed to mark the payment as refunded after the refund was sent", app.ErrAttr(err), slog.Int64("booking_id", p.BookingID), slog.Int64("payment_id", p.ID))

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

func priceFor(e repo.TblEventType, minutes int) int {
	if p, ok := repo.ParseDurationPrices(e.DurationPrices)[minutes]; ok {
		return p
	}

	return e.PriceCents
}
