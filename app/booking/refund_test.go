package booking

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type fakeGateway struct {
	stripe.Client
	refunded []string
	fail     error
}

func (g *fakeGateway) Refund(_ context.Context, _, intent string) error {
	if g.fail != nil {
		return g.fail
	}

	g.refunded = append(g.refunded, intent)

	return nil
}

type fakePayments struct {
	Store
	payment  repo.TblPayment
	found    bool
	result   repo.PaymentCompletion
	amount   int
	currency string
	set      []string
	due      []repo.TblPayment
}

func (f *fakePayments) PaymentByBooking(context.Context, int64) (repo.TblPayment, error) {
	if !f.found {
		return repo.TblPayment{}, repo.ErrNotFound
	}

	return f.payment, nil
}

func (f *fakePayments) BookingHosts(context.Context, []int64) ([]repo.BookingHost, error) {
	return nil, errors.New("not needed here")
}

func (f *fakePayments) CompletePayment(_ context.Context, _, _ string, amount int, currency string, _ time.Time) (repo.PaymentCompletion, error) {
	f.amount, f.currency = amount, currency
	return f.result, nil
}

func (f *fakePayments) RefundDuePayments(context.Context, time.Time, int) ([]repo.TblPayment, error) {
	return f.due, nil
}

func (f *fakePayments) SetPaymentStatus(_ context.Context, _ int64, from, to string, _ time.Time) error {
	f.set = append(f.set, from+">"+to)
	f.payment.Status = to

	return nil
}

func refundService(f *fakePayments, g *fakeGateway) *Service {
	return &Service{bookings: f, pay: Payments{Gateway: g}, now: func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }}
}

func TestLatePaymentIsRefunded(t *testing.T) {
	due := repo.TblPayment{ID: 4, BookingID: 8, Status: paymentRefundDue, PaymentIntentID: "pi_1", StripeAccountID: "acct_1"}
	f := &fakePayments{result: repo.PaymentCompletion{Payment: due, Updated: true}}
	g := &fakeGateway{}

	got, err := refundService(f, g).completePayment(context.Background(), repo.TblPayment{ID: 4}, stripe.CheckoutState{PaymentIntentID: "pi_1"}, time.Now())
	if err != nil || got.Status != paymentRefunded || len(g.refunded) != 1 || g.refunded[0] != "pi_1" {
		t.Fatalf("got %+v, %v, refunded %v", got, err, g.refunded)
	}

	if len(f.set) != 1 || f.set[0] != paymentRefundDue+">"+paymentRefunded {
		t.Errorf("status changes: %v", f.set)
	}
}

func TestMismatchedPaymentIsRefunded(t *testing.T) {
	due := repo.TblPayment{ID: 4, BookingID: 8, Status: paymentRefundDue, PaymentIntentID: "pi_1"}
	f := &fakePayments{result: repo.PaymentCompletion{Payment: due, Updated: true}}
	g := &fakeGateway{}
	payment := repo.TblPayment{ID: 4, AmountCents: 5000, Currency: "usd"}
	state := stripe.CheckoutState{PaymentIntentID: "pi_1", AmountCents: 4000, Currency: "eur"}
	got, err := refundService(f, g).completePayment(context.Background(), payment, state, time.Now())
	if err != nil || got.Status != paymentRefunded || len(g.refunded) != 1 {
		t.Fatalf("mismatch refund: %+v, %v, refunded %v", got, err, g.refunded)
	}
	if f.amount != 4000 || f.currency != "eur" {
		t.Fatalf("Stripe amount and currency were not passed to the repository: %d %q", f.amount, f.currency)
	}
}

func TestConfirmedPaymentIsNotRefunded(t *testing.T) {
	paid := repo.TblPayment{ID: 4, Status: paymentPaid}
	f := &fakePayments{result: repo.PaymentCompletion{Payment: paid, Updated: true, Confirmed: true}}
	g := &fakeGateway{}

	got, err := refundService(f, g).completePayment(context.Background(), repo.TblPayment{ID: 4}, stripe.CheckoutState{PaymentIntentID: "pi_1"}, time.Now())
	if err != nil || got.Status != paymentPaid || len(g.refunded) != 0 {
		t.Fatalf("got %+v, %v, refunded %v", got, err, g.refunded)
	}
}

func TestRepeatedPaymentEventIsNotRefundedTwice(t *testing.T) {
	paid := repo.TblPayment{ID: 4, Status: paymentRefunded}
	f := &fakePayments{result: repo.PaymentCompletion{Payment: paid}}
	g := &fakeGateway{}

	if _, err := refundService(f, g).completePayment(context.Background(), repo.TblPayment{ID: 4}, stripe.CheckoutState{PaymentIntentID: "pi_1"}, time.Now()); err != nil || len(g.refunded) != 0 {
		t.Fatalf("a payment already handled must not be refunded again: %v %v", err, g.refunded)
	}
}

func TestFailedRefundStaysDueAndRetries(t *testing.T) {
	due := repo.TblPayment{ID: 4, BookingID: 8, Status: paymentRefundDue, PaymentIntentID: "pi_1"}
	f := &fakePayments{payment: due, found: true}
	g := &fakeGateway{fail: errors.New("stripe down")}
	s := refundService(f, g)

	if _, err := s.returnMoney(context.Background(), due); !errors.Is(err, &app.Err_PaymentFailed) || len(f.set) != 0 {
		t.Fatalf("a failed refund must stay refund-due: %v %v", err, f.set)
	}

	g.fail = nil
	s.retryRefund(context.Background(), 8)

	if len(g.refunded) != 1 || f.payment.Status != paymentRefunded {
		t.Errorf("retry: refunded %v, status %q", g.refunded, f.payment.Status)
	}

	s.retryRefund(context.Background(), 8)

	if len(g.refunded) != 1 {
		t.Errorf("a refunded payment must not be refunded again: %v", g.refunded)
	}
}

func TestToPaymentInfoKeepsRefundDueVisible(t *testing.T) {
	if got := toPaymentInfo(repo.TblPayment{Status: paymentRefundDue}, false); got.Status != paymentRefundDue {
		t.Errorf("status %q", got.Status)
	}
}

func TestRetryRefundsRefundsWhatIsDue(t *testing.T) {
	f := &fakePayments{due: []repo.TblPayment{
		{ID: 1, BookingID: 1, Status: paymentRefundDue, PaymentIntentID: "pi_a"},
		{ID: 2, BookingID: 2, Status: paymentRefundDue, PaymentIntentID: "pi_b"},
	}}
	g := &fakeGateway{}

	if got := refundService(f, g).RetryRefunds(context.Background()); got != 2 || len(g.refunded) != 2 {
		t.Fatalf("refunded %d, %v", got, g.refunded)
	}

	g.fail = errors.New("stripe down")
	f.due = []repo.TblPayment{{ID: 3, Status: paymentRefundDue, PaymentIntentID: "pi_c"}}

	if got := refundService(f, g).RetryRefunds(context.Background()); got != 0 {
		t.Errorf("a failed refund must not be counted: %d", got)
	}

	if got := (&Service{bookings: f, now: time.Now}).RetryRefunds(context.Background()); got != 0 {
		t.Errorf("without a payment gateway nothing can be refunded: %d", got)
	}
}
