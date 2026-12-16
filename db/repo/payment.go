package repo

import (
	"context"
	"errors"
	"strings"
	"time"
)

type SeatTaker struct {
	BookingID  int64
	Name       string
	MeetingURL string
}

type LinkRules struct {
	SeatsPerSlot       int
	SeatsShowAttendees bool
}

type PaymentCompletion struct {
	Payment   TblPayment
	Booking   TblBooking
	Updated   bool
	Confirmed bool
}

type PaymentRepository interface {
	AddPayment(ctx context.Context, p TblPayment) (TblPayment, error)
	PaymentByBooking(ctx context.Context, bookingID int64) (TblPayment, error)
	PaymentBySession(ctx context.Context, sessionID string) (TblPayment, error)
	PaymentsByBookings(ctx context.Context, bookingIDs []int64) ([]TblPayment, error)
	CompletePayment(ctx context.Context, sessionID, paymentIntentID string, amountCents int, currency string, now time.Time) (PaymentCompletion, error)
	ExpirePayment(ctx context.Context, sessionID, reason string, now time.Time) (TblPayment, bool, error)
	ExpireUnpaidBookings(ctx context.Context, reason string, now, createdBefore time.Time) (int64, error)
	SetPaymentStatus(ctx context.Context, id int64, from, to string, now time.Time) error
	RefundDuePayments(ctx context.Context, updatedBefore time.Time, limit int) ([]TblPayment, error)
	SeatTakers(ctx context.Context, eventTypeID int64, start time.Time) ([]SeatTaker, error)
	LinkRules(ctx context.Context, eventTypeID int64) (LinkRules, error)
}

var _ PaymentRepository = (*Repo)(nil)

const paymentColumns = "id, booking_id, stripe_account_id, checkout_session_id, checkout_url, payment_intent_id, amount_cents, currency, status, created_at, updated_at"

func (r *Repo) AddPayment(ctx context.Context, p TblPayment) (TblPayment, error) {
	err := r.q.QueryRowContext(ctx,
		"INSERT INTO payments (booking_id, stripe_account_id, checkout_session_id, checkout_url, amount_cents, currency, status, created_at, updated_at)"+
			" VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8) RETURNING id",
		p.BookingID, p.StripeAccountID, p.CheckoutSessionID, p.CheckoutURL, p.AmountCents, p.Currency, p.Status, p.CreatedAt,
	).Scan(&p.ID)

	if err != nil {
		return TblPayment{}, translate(err)
	}

	p.UpdatedAt = p.CreatedAt
	return p, nil
}

func (r *Repo) PaymentByBooking(ctx context.Context, bookingID int64) (TblPayment, error) {
	return queryOne(ctx, r.q, scanPayment, "SELECT "+paymentColumns+" FROM payments WHERE booking_id = $1", bookingID)
}

func (r *Repo) PaymentBySession(ctx context.Context, sessionID string) (TblPayment, error) {
	return queryOne(ctx, r.q, scanPayment, "SELECT "+paymentColumns+" FROM payments WHERE checkout_session_id = $1", sessionID)
}

func (r *Repo) PaymentsByBookings(ctx context.Context, bookingIDs []int64) ([]TblPayment, error) {
	if len(bookingIDs) == 0 {
		return nil, nil
	}

	return queryAll(ctx, r.q, scanPayment, "SELECT "+paymentColumns+" FROM payments WHERE booking_id = ANY($1)", bookingIDs)
}

func (r *Repo) CompletePayment(ctx context.Context, sessionID, paymentIntentID string, amountCents int, currency string, now time.Time) (PaymentCompletion, error) {
	var out PaymentCompletion
	p, b := &out.Payment, &out.Booking
	err := r.Transaction(ctx, func(tx *Repo) error {
		row := tx.q.QueryRowContext(ctx,
			"UPDATE payments SET status = 'paid', payment_intent_id = $2, updated_at = $3"+
				" WHERE checkout_session_id = $1 AND status IN ('pending', 'expired') RETURNING "+paymentColumns,
			sessionID, paymentIntentID, now,
		)

		if err := scanPayment(row, p); err != nil {
			err = translate(err)
			if !errors.Is(err, ErrNotFound) {
				return err
			}

			existing := tx.q.QueryRowContext(ctx, "SELECT "+paymentColumns+" FROM payments WHERE checkout_session_id = $1", sessionID)
			return translate(scanPayment(existing, p))
		}

		out.Updated = true
		if amountCents != p.AmountCents || !strings.EqualFold(currency, p.Currency) {
			if _, err := tx.q.ExecContext(ctx,
				"UPDATE bookings SET status = $2, cancel_reason = $3, updated_at = $4 WHERE id = $1 AND status = $5",
				p.BookingID, BookingCanceled, "Payment amount or currency did not match", now, BookingAwaitingPay,
			); err != nil {
				return err
			}
			return translate(scanPayment(tx.q.QueryRowContext(ctx,
				"UPDATE payments SET status = 'refund-due', updated_at = $2 WHERE id = $1 RETURNING "+paymentColumns,
				p.ID, now,
			), p))
		}
		updated := tx.q.QueryRowContext(ctx,
			"UPDATE bookings b SET status = $2, updated_at = $3 WHERE b.id = $1 AND b.status = $4 RETURNING "+bookingColumns,
			p.BookingID, BookingAccepted, now, BookingAwaitingPay,
		)
		err := translate(scanBooking(updated, b))
		if errors.Is(err, ErrNotFound) {
			return translate(scanPayment(tx.q.QueryRowContext(ctx,
				"UPDATE payments SET status = 'refund-due', updated_at = $2 WHERE id = $1 RETURNING "+paymentColumns,
				p.ID, now,
			), p))
		}

		if err != nil {
			return err
		}

		out.Confirmed = true
		return nil
	})

	if err != nil {
		return PaymentCompletion{}, err
	}

	return out, nil
}

func (r *Repo) ExpirePayment(ctx context.Context, sessionID, reason string, now time.Time) (TblPayment, bool, error) {
	var p TblPayment
	err := r.Transaction(ctx, func(tx *Repo) error {
		row := tx.q.QueryRowContext(ctx,
			"UPDATE payments SET status = 'expired', updated_at = $2 WHERE checkout_session_id = $1 AND status = 'pending' RETURNING "+paymentColumns,
			sessionID, now,
		)

		if err := scanPayment(row, &p); err != nil {
			return translate(err)
		}

		_, err := tx.q.ExecContext(ctx,
			"UPDATE bookings SET status = $2, cancel_reason = $3, updated_at = $4 WHERE id = $1 AND status = $5",
			p.BookingID, BookingCanceled, reason, now, BookingAwaitingPay,
		)
		return err
	})

	if errors.Is(err, ErrNotFound) {
		return TblPayment{}, false, nil
	}

	if err != nil {
		return TblPayment{}, false, err
	}

	return p, true, nil
}

func (r *Repo) ExpireUnpaidBookings(ctx context.Context, reason string, now, createdBefore time.Time) (int64, error) {
	var n int64
	err := r.Transaction(ctx, func(tx *Repo) error {
		res, err := tx.q.ExecContext(ctx,
			"UPDATE payments p SET status = 'expired', updated_at = $1 FROM bookings b"+
				" WHERE b.id = p.booking_id AND p.status = 'pending' AND b.status = $2 AND b.created_at <= $3",
			now, BookingAwaitingPay, createdBefore,
		)

		if err != nil {
			return err
		}

		if n, err = res.RowsAffected(); err != nil {
			return err
		}

		_, err = tx.q.ExecContext(ctx,
			"UPDATE bookings SET status = $2, cancel_reason = $3, updated_at = $1"+
				" WHERE status = $4 AND created_at <= $5",
			now, BookingCanceled, reason, BookingAwaitingPay, createdBefore,
		)
		return err
	})
	return n, err
}

func (r *Repo) SetPaymentStatus(ctx context.Context, id int64, from, to string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE payments SET status = $3, updated_at = $4 WHERE id = $1 AND status = $2",
		id, from, to, now,
	))
}

func (r *Repo) RefundDuePayments(ctx context.Context, updatedBefore time.Time, limit int) ([]TblPayment, error) {
	return queryAll(ctx, r.q, scanPayment,
		"SELECT "+paymentColumns+" FROM payments WHERE status = 'refund-due' AND updated_at < $1 ORDER BY updated_at, id LIMIT $2",
		updatedBefore, limit)
}

func (r *Repo) LinkRules(ctx context.Context, eventTypeID int64) (LinkRules, error) {
	var rules LinkRules
	row := r.q.QueryRowContext(ctx, "SELECT seats_per_slot, seats_show_attendees FROM event_types WHERE id = $1", eventTypeID)

	if err := translate(row.Scan(&rules.SeatsPerSlot, &rules.SeatsShowAttendees)); err != nil {
		return LinkRules{}, err
	}

	return rules, nil
}

func (r *Repo) SeatTakers(ctx context.Context, eventTypeID int64, start time.Time) ([]SeatTaker, error) {
	return queryAll(ctx, r.q, scanSeatTaker,
		"SELECT id, attendee_name, meeting_url FROM bookings WHERE event_type_id = $1 AND start_at = $2 AND status NOT IN ($3, $4) ORDER BY id",
		eventTypeID, start, BookingCanceled, BookingAwaitingPay,
	)
}

func scanPayment(s scanner, p *TblPayment) error {
	return s.Scan(&p.ID, &p.BookingID, &p.StripeAccountID, &p.CheckoutSessionID, &p.CheckoutURL, &p.PaymentIntentID,
		&p.AmountCents, &p.Currency, &p.Status, &p.CreatedAt, &p.UpdatedAt)
}

func scanSeatTaker(s scanner, t *SeatTaker) error {
	return s.Scan(&t.BookingID, &t.Name, &t.MeetingURL)
}
