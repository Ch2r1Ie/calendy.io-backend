package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestDeleteUserPaymentGuards(t *testing.T) {
	dsn := os.Getenv("CALENDY_TEST_DSN")
	if dsn == "" {
		t.Skip("CALENDY_TEST_DSN not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	cases := []struct {
		name, provider, bookingStatus, paymentStatus string
		want                                         error
	}{
		{name: "connected Stripe", provider: "stripe", want: ErrStripeConnected},
		{name: "other integration", provider: "zoom"},
		{name: "checkout starting", bookingStatus: BookingAwaitingPay, want: ErrUnsettledPayments},
		{name: "pending payment", bookingStatus: BookingCanceled, paymentStatus: "pending", want: ErrUnsettledPayments},
		{name: "expired checkout", bookingStatus: BookingCanceled, paymentStatus: "expired", want: ErrUnsettledPayments},
		{name: "refund due", bookingStatus: BookingCanceled, paymentStatus: "refund-due", want: ErrUnsettledPayments},
		{name: "settled payment", bookingStatus: BookingAccepted, paymentStatus: "paid"},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var userID int64
			handle := fmt.Sprintf("delete-test-%d", i)
			if err := db.QueryRowContext(ctx, "INSERT INTO users (email, handle, created_at, updated_at) VALUES ($1,$2,$3,$3) RETURNING id", handle+"@example.test", handle, now).Scan(&userID); err != nil {
				t.Fatal(err)
			}
			if tc.provider != "" {
				_, err = db.ExecContext(ctx, "INSERT INTO integration_connections (user_id,provider,account_id,credentials_enc,status,created_at,updated_at) VALUES ($1,$2,'acct', $3,'connected',$4,$4)", userID, tc.provider, []byte("test"), now)
				if err != nil {
					t.Fatal(err)
				}
			}
			if tc.bookingStatus != "" {
				var eventID, bookingID int64
				err = db.QueryRowContext(ctx, "INSERT INTO event_types (user_id,title,slug,duration_minutes,kind,time_zone,location,created_at,updated_at) VALUES ($1,'Talk','talk',30,'personal','UTC','phone',$2,$2) RETURNING id", userID, now).Scan(&eventID)
				if err != nil {
					t.Fatal(err)
				}
				err = db.QueryRowContext(ctx, "INSERT INTO bookings (uid,title,event_type_id,start_at,end_at,status,attendee_name,attendee_email,attendee_time_zone,created_at,updated_at) VALUES ($1,'Talk',$2,$3,$4,$5,'Guest','g@example.test','UTC',$3,$3) RETURNING id", handle, eventID, now, now.Add(time.Hour), tc.bookingStatus).Scan(&bookingID)
				if err != nil {
					t.Fatal(err)
				}
				if tc.paymentStatus != "" {
					_, err = db.ExecContext(ctx, "INSERT INTO payments (booking_id,stripe_account_id,checkout_session_id,checkout_url,amount_cents,currency,status,created_at,updated_at) VALUES ($1,'acct',$2,'https://example.test',100,'usd',$3,$4,$4)", bookingID, handle, tc.paymentStatus, now)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			called := false
			err = NewRepo(db).DeleteUser(ctx, userID, func(context.Context) error { called = true; return nil })
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v; want %v", err, tc.want)
			}
			if called != (tc.want == nil) {
				t.Fatalf("identity deletion called = %v", called)
			}
		})
	}
}
