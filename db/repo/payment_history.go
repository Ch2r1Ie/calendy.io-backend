package repo

import (
	"context"
	"strconv"
	"time"
)

type PaymentRow struct {
	PaymentID     int64
	BookingID     int64
	Title         string
	LinkSlug      string
	AttendeeName  string
	AttendeeEmail string
	StartAt       time.Time
	BookingStatus string
	AmountCents   int
	Currency      string
	Status        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type PaymentTotals struct {
	Currency         string
	ReceivedCents    int64
	RefundedCents    int64
	OutstandingCents int64
	PaidCount        int
	RefundedCount    int
	RefundDueCents   int64
	RefundDueCount   int
	PendingCount     int
	PassCents        int64
	PassCount        int
}

type PaymentFilter struct {
	Status    string
	AfterTime *time.Time
	AfterID   int64
	Limit     int
}

type PaymentHistoryRepository interface {
	HostPayments(ctx context.Context, userID int64, f PaymentFilter) ([]PaymentRow, error)
	HostPaymentTotals(ctx context.Context, userID int64) ([]PaymentTotals, error)
}

var _ PaymentHistoryRepository = (*Repo)(nil)

const hostPaymentFrom = " FROM payments p JOIN bookings b ON b.id = p.booking_id JOIN event_types e ON e.id = b.event_type_id WHERE e.user_id = $1"

func (r *Repo) HostPayments(ctx context.Context, userID int64, f PaymentFilter) ([]PaymentRow, error) {
	query := "SELECT p.id, b.id, b.title, e.slug, b.attendee_name, b.attendee_email, b.start_at, b.status," +
		" p.amount_cents, p.currency, p.status, p.created_at, p.updated_at" + hostPaymentFrom
	args := []any{userID}

	if f.Status != "" {
		args = append(args, f.Status)
		query += " AND p.status = $" + strconv.Itoa(len(args))
	}

	if f.AfterTime != nil {
		args = append(args, *f.AfterTime, f.AfterID)
		query += " AND (p.created_at, p.id) < ($" + strconv.Itoa(len(args)-1) + ", $" + strconv.Itoa(len(args)) + ")"
	}

	args = append(args, f.Limit)
	query += " ORDER BY p.created_at DESC, p.id DESC LIMIT $" + strconv.Itoa(len(args))

	return queryAll(ctx, r.q, scanPaymentRow, query, args...)
}

func (r *Repo) HostPaymentTotals(ctx context.Context, userID int64) ([]PaymentTotals, error) {
	totals, err := r.bookingTotals(ctx, userID)
	if err != nil {
		return nil, err
	}

	type passSum struct {
		currency string
		cents    int64
		count    int
	}

	sums, err := queryAll(ctx, r.q, func(s scanner, p *passSum) error { return s.Scan(&p.currency, &p.cents, &p.count) },
		"SELECT pp.currency, COALESCE(SUM(pp.amount_cents), 0), count(*) FROM pass_payments pp JOIN passes ps ON ps.id = pp.pass_id"+
			" WHERE ps.user_id = $1 GROUP BY pp.currency ORDER BY pp.currency",
		userID)
	if err != nil {
		return nil, err
	}

	for _, p := range sums {
		merged := false

		for i := range totals {
			if totals[i].Currency == p.currency {
				totals[i].PassCents, totals[i].PassCount = p.cents, p.count
				merged = true
			}
		}

		if !merged {
			totals = append(totals, PaymentTotals{Currency: p.currency, PassCents: p.cents, PassCount: p.count})
		}
	}

	return totals, nil
}

func (r *Repo) bookingTotals(ctx context.Context, userID int64) ([]PaymentTotals, error) {
	return queryAll(ctx, r.q, scanPaymentTotals,
		"SELECT p.currency,"+
			" COALESCE(SUM(p.amount_cents) FILTER (WHERE p.status = 'paid'), 0),"+
			" COALESCE(SUM(p.amount_cents) FILTER (WHERE p.status = 'refunded'), 0),"+
			" COALESCE(SUM(p.amount_cents) FILTER (WHERE p.status = 'pending'), 0),"+
			" COALESCE(SUM(p.amount_cents) FILTER (WHERE p.status = 'refund-due'), 0),"+
			" count(*) FILTER (WHERE p.status = 'paid'), count(*) FILTER (WHERE p.status = 'refunded'), count(*) FILTER (WHERE p.status = 'pending'), count(*) FILTER (WHERE p.status = 'refund-due')"+
			hostPaymentFrom+" GROUP BY p.currency ORDER BY p.currency",
		userID,
	)
}

func scanPaymentRow(s scanner, p *PaymentRow) error {
	return s.Scan(&p.PaymentID, &p.BookingID, &p.Title, &p.LinkSlug, &p.AttendeeName, &p.AttendeeEmail, &p.StartAt, &p.BookingStatus,
		&p.AmountCents, &p.Currency, &p.Status, &p.CreatedAt, &p.UpdatedAt)
}

func scanPaymentTotals(s scanner, t *PaymentTotals) error {
	return s.Scan(&t.Currency, &t.ReceivedCents, &t.RefundedCents, &t.OutstandingCents, &t.RefundDueCents, &t.PaidCount, &t.RefundedCount, &t.PendingCount, &t.RefundDueCount)
}
