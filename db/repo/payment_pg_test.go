package repo

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresPaymentAndRefundFlow(t *testing.T) {
	dsn := os.Getenv("CALENDY_TEST_DSN")
	if dsn == "" {
		t.Skip("CALENDY_TEST_DSN not set")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	r := NewRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	must := func(err error, what string) {
		t.Helper()

		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}

	var userID, linkID int64
	must(db.QueryRowContext(ctx, "INSERT INTO users (email, handle, created_at, updated_at) VALUES ('a@b.co', 'hosty', $1, $1) RETURNING id", now).Scan(&userID), "user")
	must(db.QueryRowContext(ctx, "INSERT INTO event_types (user_id, title, slug, duration_minutes, kind, time_zone, location, price_cents, currency, created_at, updated_at) VALUES ($1, 'Talk', 'talk', 30, 'personal', 'UTC', 'google-meet', 5000, 'usd', $2, $2) RETURNING id", userID, now).Scan(&linkID), "event type")

	mkBooking := func(uid, status string) int64 {
		var id int64
		must(db.QueryRowContext(ctx, "INSERT INTO bookings (uid, title, event_type_id, start_at, end_at, status, attendee_name, attendee_email, attendee_time_zone, created_at, updated_at) VALUES ($1, 'Talk', $2, $3, $4, $5, 'G', 'g@x.co', 'UTC', $3, $3) RETURNING id", uid, linkID, now.Add(48*time.Hour), now.Add(49*time.Hour), status).Scan(&id), "booking "+uid)

		return id
	}

	mkPayment := func(bookingID int64, session string) {
		_, err := r.AddPayment(ctx, TblPayment{BookingID: bookingID, StripeAccountID: "acct_1", CheckoutSessionID: session, CheckoutURL: "https://x", AmountCents: 5000, Currency: "usd", Status: "pending", CreatedAt: now})
		must(err, "AddPayment "+session)
	}

	okBooking := mkBooking("ok", BookingAwaitingPay)
	lateBooking := mkBooking("late", BookingCanceled)
	mkPayment(okBooking, "cs_ok")
	mkPayment(lateBooking, "cs_late")

	res, err := r.CompletePayment(ctx, "cs_ok", "pi_ok", 5000, "USD", now)
	must(err, "CompletePayment ok")

	if !res.Updated || !res.Confirmed || res.Payment.Status != "paid" || res.Booking.Status != BookingAccepted {
		t.Fatalf("confirmed payment: %+v", res)
	}

	res, err = r.CompletePayment(ctx, "cs_late", "pi_late", 5000, "usd", now)
	must(err, "CompletePayment late")

	if !res.Updated || res.Confirmed || res.Payment.Status != "refund-due" {
		t.Fatalf("late payment must be refund-due: %+v", res)
	}

	res, err = r.CompletePayment(ctx, "cs_late", "pi_late", 5000, "usd", now)
	must(err, "CompletePayment late again")

	if res.Updated || res.Payment.Status != "refund-due" {
		t.Fatalf("a repeated event must not update again: %+v", res)
	}

	none, err := r.RefundDuePayments(ctx, now.Add(-time.Minute), 10)
	must(err, "RefundDuePayments recent")

	due, err := r.RefundDuePayments(ctx, now.Add(time.Minute), 10)
	must(err, "RefundDuePayments")

	if len(none) != 0 || len(due) != 1 || due[0].PaymentIntentID != "pi_late" {
		t.Fatalf("refund due: %v %+v", none, due)
	}

	totals, err := r.HostPaymentTotals(ctx, userID)
	must(err, "HostPaymentTotals")

	if len(totals) != 1 || totals[0].Currency != "usd" || totals[0].ReceivedCents != 5000 || totals[0].PaidCount != 1 || totals[0].RefundDueCents != 5000 || totals[0].RefundDueCount != 1 {
		t.Fatalf("totals: %+v", totals)
	}

	must(r.SetPaymentStatus(ctx, due[0].ID, "refund-due", "refunded", now), "SetPaymentStatus")

	if err := r.SetPaymentStatus(ctx, due[0].ID, "refund-due", "refunded", now); err == nil {
		t.Fatal("a second move from refund-due must fail")
	}

	totals, err = r.HostPaymentTotals(ctx, userID)
	must(err, "HostPaymentTotals 2")

	if totals[0].RefundedCents != 5000 || totals[0].RefundedCount != 1 || totals[0].RefundDueCount != 0 {
		t.Fatalf("totals after refund: %+v", totals)
	}

	for _, status := range []string{"", "paid", "refunded", "refund-due", "pending", "expired"} {
		rows, err := r.HostPayments(ctx, userID, PaymentFilter{Status: status, Limit: 10})
		must(err, "HostPayments "+status)

		want := map[string]int{"": 2, "paid": 1, "refunded": 1}[status]
		if len(rows) != want {
			t.Errorf("filter %q: %d rows, want %d", status, len(rows), want)
		}
	}

	for _, tc := range []struct {
		name     string
		amount   int
		currency string
	}{
		{"underpaid", 4999, "usd"},
		{"overpaid", 5001, "usd"},
		{"wrong-currency", 5000, "eur"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bookingID := mkBooking(tc.name, BookingAwaitingPay)
			session := "cs_" + tc.name
			mkPayment(bookingID, session)
			result, err := r.CompletePayment(ctx, session, "pi_mismatch", tc.amount, tc.currency, now)
			must(err, "CompletePayment mismatch")
			if !result.Updated || result.Confirmed || result.Payment.Status != "refund-due" || result.Payment.PaymentIntentID != "pi_mismatch" {
				t.Fatalf("mismatched payment must be queued for refund: %+v", result)
			}
			var status string
			must(db.QueryRowContext(ctx, "SELECT status FROM bookings WHERE id = $1", bookingID).Scan(&status), "booking status")
			if status != BookingCanceled {
				t.Fatalf("mismatched payment booking status = %q", status)
			}
			again, err := r.CompletePayment(ctx, session, "pi_mismatch", tc.amount, tc.currency, now)
			must(err, "repeat mismatch")
			if again.Updated || again.Confirmed || again.Payment.Status != "refund-due" {
				t.Fatalf("repeat must leave refund due: %+v", again)
			}
		})
	}
}
