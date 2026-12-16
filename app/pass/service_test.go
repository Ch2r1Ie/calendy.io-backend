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
	links     []repo.TblEventType
	activated []repo.PassActivation
}

func (f *fakeStore) EventTypes(context.Context, int64) ([]repo.TblEventType, error) {
	return f.links, nil
}

func (f *fakeStore) ActivatePass(_ context.Context, _ int64, a repo.PassActivation) (bool, error) {
	f.activated = append(f.activated, a)
	return true, nil
}

func TestActivateUsesTheValidityFrozenOnThePass(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	f := &fakeStore{}
	s := &Service{repo: f, now: func() time.Time { return now }}

	// The offer is gone by now (the fake has none to look up); the pass still knows how long it lasts.
	p := repo.PassView{TblPass: repo.TblPass{ID: 1, OfferID: 99, Credits: 5, ValidDays: 30, Currency: "usd"}}
	if err := s.activate(context.Background(), p, stripe.CheckoutState{AmountCents: 5000, Currency: "USD"}, now); err != nil {
		t.Fatal(err)
	}

	if got := f.activated[0].ExpiresAt; got == nil || !got.Equal(now.AddDate(0, 0, 30)) {
		t.Errorf("expiry %v, want 30 days after activation", got)
	}

	if f.activated[0].Payment.Currency != "usd" || f.activated[0].Payment.AmountCents != 5000 {
		t.Errorf("payment %+v", f.activated[0].Payment)
	}

	f.activated = nil
	p.ValidDays = 0

	if err := s.activate(context.Background(), p, stripe.CheckoutState{AmountCents: 5000, Currency: "usd"}, now); err != nil || f.activated[0].ExpiresAt != nil {
		t.Errorf("a pass without validity must never expire: %v %+v", err, f.activated)
	}
}

func TestBuildOffer(t *testing.T) {
	s := &Service{repo: &fakeStore{links: []repo.TblEventType{{ID: 3}}}}
	off := false

	got, err := s.build(context.Background(), 1, OfferRequest{Name: " 10 lessons ", Credits: 10, PriceCents: 50000, Currency: "USD", ValidDays: 180, LinkIDs: []string{"3", "3"}, Active: &off})
	if err != nil || got.Name != "10 lessons" || got.Currency != "usd" || got.Active || string(got.EventTypeIDs) != "[3]" {
		t.Fatalf("valid package: %+v, %v", got, err)
	}

	for name, req := range map[string]OfferRequest{
		"no name":              {Name: " ", Credits: 1, PriceCents: 500, Currency: "usd"},
		"no credits":           {Name: "x", Credits: 0, PriceCents: 500, Currency: "usd"},
		"too many credits":     {Name: "x", Credits: 1001, PriceCents: 500, Currency: "usd"},
		"below stripe minimum": {Name: "x", Credits: 1, PriceCents: 10, Currency: "usd"},
		"unknown currency":     {Name: "x", Credits: 1, PriceCents: 500, Currency: "xyz"},
		"negative validity":    {Name: "x", Credits: 1, PriceCents: 500, Currency: "usd", ValidDays: -1},
		"someone else's link":  {Name: "x", Credits: 1, PriceCents: 500, Currency: "usd", LinkIDs: []string{"99"}},
	} {
		if _, err := s.build(context.Background(), 1, req); !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
}

func TestWebhookIgnoresUnrelatedEvents(t *testing.T) {
	s := &Service{repo: &fakeStore{}, now: time.Now}

	for _, typ := range []string{"charge.refunded", "payment_intent.created"} {
		if err := s.Webhook(context.Background(), stripe.Event{Type: typ}); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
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
