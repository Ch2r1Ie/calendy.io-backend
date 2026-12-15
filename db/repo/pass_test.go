package repo

import (
	"testing"
	"time"
)

func TestPassUsableAndLeft(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)

	for _, c := range []struct {
		name string
		p    TblPass
		want bool
	}{
		{"package, no expiry", TblPass{Kind: OfferPackage, Status: PassActive}, true},
		{"package in date", TblPass{Kind: OfferPackage, Status: PassActive, ExpiresAt: &future}, true},
		{"package out of date", TblPass{Kind: OfferPackage, Status: PassActive, ExpiresAt: &past}, false},
		{"pending", TblPass{Kind: OfferPackage, Status: PassPending}, false},
		{"membership paid month", TblPass{Kind: OfferMembership, Status: PassActive, PeriodEnd: &future}, true},
		{"membership month over", TblPass{Kind: OfferMembership, Status: PassActive, PeriodEnd: &past}, false},
		{"membership without period", TblPass{Kind: OfferMembership, Status: PassActive}, false},
		{"canceled", TblPass{Kind: OfferMembership, Status: PassCanceled, PeriodEnd: &future}, false},
	} {
		if got := c.p.Usable(now); got != c.want {
			t.Errorf("%s: usable %v, want %v", c.name, got, c.want)
		}
	}

	if (PassView{TblPass: TblPass{Credits: 3}, Used: 5}).Left() != 0 || (PassView{TblPass: TblPass{Credits: 3}, Used: 1}).Left() != 2 {
		t.Error("Left must be credits minus used, never negative")
	}

	if !(TblPass{EventTypeIDs: []byte("[]")}).AppliesTo(9) || (TblPass{EventTypeIDs: []byte("[1,2]")}).AppliesTo(9) || !(TblPass{EventTypeIDs: []byte("[1,9]")}).AppliesTo(9) {
		t.Error("link list must limit a pass; an empty list means every link")
	}
}
