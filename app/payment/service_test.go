package payment

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/app"
	"backend/db/repo"
)

type fakeHistory struct {
	rows   []repo.PaymentRow
	totals []repo.PaymentTotals
	filter repo.PaymentFilter
}

func (f *fakeHistory) HostPayments(_ context.Context, _ int64, filter repo.PaymentFilter) ([]repo.PaymentRow, error) {
	f.filter = filter
	return f.rows, nil
}

func (f *fakeHistory) HostPaymentTotals(context.Context, int64) ([]repo.PaymentTotals, error) {
	return f.totals, nil
}

func TestHistoryPagesAndMapsAmounts(t *testing.T) {
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	rows := make([]repo.PaymentRow, pageSize+1)

	for i := range rows {
		rows[i] = repo.PaymentRow{PaymentID: int64(1000 - i), AmountCents: 8000, Currency: "usd", Status: "paid", CreatedAt: at.Add(-time.Duration(i) * time.Minute)}
	}

	f := &fakeHistory{rows: rows, totals: []repo.PaymentTotals{{Currency: "usd", ReceivedCents: 80000, RefundedCents: 8000, OutstandingCents: 500}}}
	got, err := NewService(f).History(context.Background(), 1, HistoryRequest{Status: "paid"})

	if err != nil {
		t.Fatal(err)
	}

	if f.filter.Status != "paid" || f.filter.Limit != pageSize+1 {
		t.Errorf("filter = %+v", f.filter)
	}

	if len(got.Payments) != pageSize || got.NextCursor == "" {
		t.Fatalf("got %d payments, cursor %q; want a full page and a cursor", len(got.Payments), got.NextCursor)
	}

	if first := got.Payments[0]; first.AmountCents != 8000 {
		t.Errorf("first = %+v, want charged 8000", first)
	}

	if len(got.Totals) != 1 || got.Totals[0].ReceivedCents != 80000 || got.Totals[0].OutstandingCents != 500 {
		t.Errorf("totals = %+v", got.Totals)
	}

	if _, err := NewService(f).History(context.Background(), 1, HistoryRequest{Cursor: got.NextCursor}); err != nil || f.filter.AfterTime == nil || f.filter.AfterID == 0 {
		t.Errorf("cursor not applied: %+v, %v", f.filter, err)
	}
}

func TestHistoryRejectsBadInput(t *testing.T) {
	s := NewService(&fakeHistory{})

	for _, req := range []HistoryRequest{{Status: "bogus"}, {Cursor: "nope"}, {Cursor: "1.0"}} {
		if _, err := s.History(context.Background(), 1, req); !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%+v: err = %v, want invalid request", req, err)
		}
	}

	if _, err := s.History(context.Background(), 1, HistoryRequest{Status: "all"}); err != nil {
		t.Errorf("status all: %v", err)
	}
}
