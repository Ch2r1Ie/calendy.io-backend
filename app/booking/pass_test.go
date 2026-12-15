package booking

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/app"
	"backend/db/repo"
)

type fakePasses struct {
	Store
	view repo.PassView
	err  error
}

func (f fakePasses) PassByCode(context.Context, string) (repo.PassView, error) { return f.view, f.err }

func TestPassFor(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	later, earlier := now.Add(24*time.Hour), now.Add(-time.Hour)
	link := repo.TblEventType{ID: 7}

	pass := func(mod func(*repo.PassView)) repo.PassView {
		v := repo.PassView{TblPass: repo.TblPass{ID: 5, UserID: 1, Kind: repo.OfferPackage, Credits: 3, Status: repo.PassActive, HolderEmail: "Guest@Example.com", EventTypeIDs: []byte("[]")}, Used: 1}
		if mod != nil {
			mod(&v)
		}

		return v
	}

	for _, c := range []struct {
		name  string
		raw   string
		view  repo.PassView
		err   error
		email string
		id    int64
		bad   bool
	}{
		{name: "no code", raw: " ", email: "guest@example.com"},
		{name: "valid, any case", raw: "abc", view: pass(nil), email: "guest@example.com", id: 5},
		{name: "unknown code", raw: "ABC", err: repo.ErrNotFound, email: "guest@example.com", bad: true},
		{name: "someone else's email", raw: "ABC", view: pass(nil), email: "other@example.com", bad: true},
		{name: "another host's pass", raw: "ABC", view: pass(func(v *repo.PassView) { v.UserID = 2 }), email: "guest@example.com", bad: true},
		{name: "not paid yet", raw: "ABC", view: pass(func(v *repo.PassView) { v.Status = repo.PassPending }), email: "guest@example.com", bad: true},
		{name: "no credits left", raw: "ABC", view: pass(func(v *repo.PassView) { v.Used = 3 }), email: "guest@example.com", bad: true},
		{name: "package expired", raw: "ABC", view: pass(func(v *repo.PassView) { v.ExpiresAt = &earlier }), email: "guest@example.com", bad: true},
		{name: "package still in date", raw: "ABC", view: pass(func(v *repo.PassView) { v.ExpiresAt = &later }), email: "guest@example.com", id: 5},
		{name: "other link only", raw: "ABC", view: pass(func(v *repo.PassView) { v.EventTypeIDs = []byte("[9]") }), email: "guest@example.com", bad: true},
		{name: "membership month over", raw: "ABC", view: pass(func(v *repo.PassView) { v.Kind, v.PeriodEnd = repo.OfferMembership, &earlier }), email: "guest@example.com", bad: true},
		{name: "membership paid month", raw: "ABC", view: pass(func(v *repo.PassView) { v.Kind, v.PeriodEnd = repo.OfferMembership, &later }), email: "guest@example.com", id: 5},
	} {
		s := &Service{bookings: fakePasses{view: c.view, err: c.err}}

		id, err := s.passFor(context.Background(), 1, link, c.email, c.raw, now)

		if c.bad {
			if !errors.Is(err, &app.Err_PassInvalid) {
				t.Errorf("%s: want pass invalid, got %d, %v", c.name, id, err)
			}

			continue
		}

		if err != nil || id != c.id {
			t.Errorf("%s: got %d, %v", c.name, id, err)
		}
	}
}

func TestPickAddons(t *testing.T) {
	link := repo.TblEventType{Addons: []byte(`[{"id":"rec","name":"Recording","priceCents":500},{"id":"rep","name":"Report","priceCents":900}]`)}

	got, err := pickAddons(link, []string{"rep", "rec"})
	if err != nil || repo.AddonsTotal(got) != 1400 {
		t.Fatalf("got %v, %v", got, err)
	}

	if got, err := pickAddons(link, nil); err != nil || len(got) != 0 {
		t.Errorf("none picked: %v, %v", got, err)
	}

	for _, ids := range [][]string{{"nope"}, {"rec", "rec"}} {
		if _, err := pickAddons(link, ids); !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%v accepted: %v", ids, err)
		}
	}
}
