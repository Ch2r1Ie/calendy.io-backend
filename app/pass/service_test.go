package pass

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type fakeStore struct {
	Store
	links   []repo.TblEventType
	renewed []repo.TblPassPayment
	subs    []string
	ended   []string
}

func (f *fakeStore) EventTypes(context.Context, int64) ([]repo.TblEventType, error) {
	return f.links, nil
}

func (f *fakeStore) RenewPass(_ context.Context, _, sub string, _, _ time.Time, p repo.TblPassPayment) (bool, error) {
	f.subs, f.renewed = append(f.subs, sub), append(f.renewed, p)
	return true, nil
}

func (f *fakeStore) EndPass(_ context.Context, _, sub string, _ time.Time) error {
	f.ended = append(f.ended, sub)
	return nil
}

func TestBuildOffer(t *testing.T) {
	s := &Service{repo: &fakeStore{links: []repo.TblEventType{{ID: 3}}}}
	off := false

	got, err := s.build(context.Background(), 1, OfferRequest{Kind: "package", Name: " 10 lessons ", Credits: 10, PriceCents: 50000, Currency: "USD", ValidDays: 180, LinkIDs: []string{"3", "3"}, Active: &off})
	if err != nil || got.Name != "10 lessons" || got.Currency != "usd" || got.Active || string(got.EventTypeIDs) != "[3]" {
		t.Fatalf("valid package: %+v, %v", got, err)
	}

	if _, err := s.build(context.Background(), 1, OfferRequest{Kind: "membership", Name: "Monthly", Credits: 4, PriceCents: 9000, Currency: "usd"}); err != nil {
		t.Errorf("valid membership: %v", err)
	}

	for name, req := range map[string]OfferRequest{
		"unknown kind":           {Kind: "bundle", Name: "x", Credits: 1, PriceCents: 500, Currency: "usd"},
		"no name":                {Kind: "package", Name: " ", Credits: 1, PriceCents: 500, Currency: "usd"},
		"no credits":             {Kind: "package", Name: "x", Credits: 0, PriceCents: 500, Currency: "usd"},
		"too many credits":       {Kind: "package", Name: "x", Credits: 1001, PriceCents: 500, Currency: "usd"},
		"below stripe minimum":   {Kind: "package", Name: "x", Credits: 1, PriceCents: 10, Currency: "usd"},
		"unknown currency":       {Kind: "package", Name: "x", Credits: 1, PriceCents: 500, Currency: "xyz"},
		"membership with expiry": {Kind: "membership", Name: "x", Credits: 1, PriceCents: 500, Currency: "usd", ValidDays: 30},
		"negative validity":      {Kind: "package", Name: "x", Credits: 1, PriceCents: 500, Currency: "usd", ValidDays: -1},
		"someone else's link":    {Kind: "package", Name: "x", Credits: 1, PriceCents: 500, Currency: "usd", LinkIDs: []string{"99"}},
	} {
		if _, err := s.build(context.Background(), 1, req); !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
}

func TestWebhookRenewalAndEnd(t *testing.T) {
	f := &fakeStore{}
	s := &Service{repo: f, now: func() time.Time { return time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC) }}
	start, end := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	renewal := stripe.Event{Type: stripe.EventInvoicePaid, SubscriptionID: "sub_1", InvoiceID: "in_2", AmountPaidCents: 9000, Currency: "USD", BillingReason: "subscription_cycle", PeriodStart: start, PeriodEnd: end}
	if err := s.Webhook(context.Background(), renewal); err != nil || len(f.renewed) != 1 || f.renewed[0].Kind != repo.PassRenewal || f.renewed[0].InvoiceID != "in_2" || f.renewed[0].Currency != "usd" {
		t.Fatalf("renewal: %+v, %v", f.renewed, err)
	}

	first := renewal
	first.BillingReason = "subscription_create"
	noSub := renewal
	noSub.SubscriptionID = ""

	for _, ev := range []stripe.Event{first, noSub} {
		if err := s.Webhook(context.Background(), ev); err != nil {
			t.Errorf("ignored invoice errored: %v", err)
		}
	}

	if len(f.renewed) != 1 {
		t.Errorf("first and subscription-less invoices must not renew: %d", len(f.renewed))
	}

	free := renewal
	free.InvoiceID = "in_3"
	free.AmountPaidCents = 0

	if err := s.Webhook(context.Background(), free); err != nil || len(f.renewed) != 2 || f.renewed[1].AmountCents != 0 {
		t.Errorf("a fully discounted renewal must still extend the pass: %+v, %v", f.renewed, err)
	}

	if err := s.Webhook(context.Background(), stripe.Event{Type: stripe.EventSubDeleted, ObjectID: "sub_1"}); err != nil || len(f.ended) != 1 || f.ended[0] != "sub_1" {
		t.Errorf("end: %v %v", f.ended, err)
	}

	if err := s.Webhook(context.Background(), stripe.Event{Type: "charge.refunded"}); err != nil {
		t.Errorf("unrelated event: %v", err)
	}
}

func TestNewCode(t *testing.T) {
	seen := map[string]bool{}

	for range 50 {
		c, err := newCode()
		if err != nil || len(c) != codeLength {
			t.Fatalf("code %q: %v", c, err)
		}

		for _, r := range c {
			if !containsRune(codeAlphabet, r) {
				t.Fatalf("code %q has %q", c, r)
			}
		}

		seen[c] = true
	}

	if len(seen) < 49 {
		t.Errorf("codes repeat: %d distinct of 50", len(seen))
	}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}

	return false
}
