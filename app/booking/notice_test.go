package booking

import (
	"testing"
	"time"

	"backend/db/repo"
)

func TestWindowRespectsNotice(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	lo, _, ok := window(now, now, now.Add(10*24*time.Hour), 48*time.Hour)
	if !ok || !lo.Equal(now.Add(48*time.Hour)) {
		t.Fatalf("lo=%v ok=%v", lo, ok)
	}

	if _, _, ok := window(now, now, now.Add(24*time.Hour), 48*time.Hour); ok {
		t.Fatal("range inside the notice should be empty")
	}
}

func TestPriceForLength(t *testing.T) {
	e := repo.TblEventType{PriceCents: 1000, DurationPrices: []byte(`{"15":1000,"30":2000}`)}
	if priceFor(e, 30) != 2000 || priceFor(e, 15) != 1000 || priceFor(e, 45) != 1000 {
		t.Fatal("wrong price per length")
	}

	if priceFor(repo.TblEventType{PriceCents: 700, DurationPrices: []byte(`{}`)}, 30) != 700 {
		t.Fatal("empty map should use base price")
	}
}

func TestOfferAllowsDay(t *testing.T) {
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	o := offer{zone: bkk, dates: repo.DateRules{From: "2026-02-02", To: "2026-02-20", Only: []string{"2026-02-05", "2026-02-06"}}}
	in := time.Date(2026, 2, 5, 3, 0, 0, 0, time.UTC)
	if !o.allows(in, 0) {
		t.Fatal("listed day rejected")
	}

	if o.allows(time.Date(2026, 2, 7, 3, 0, 0, 0, time.UTC), 0) {
		t.Fatal("unlisted day accepted")
	}

	if !(offer{}).allows(in, 0) {
		t.Fatal("no rules should allow every day")
	}

	late := time.Date(2026, 2, 6, 18, 0, 0, 0, time.UTC)
	if o.allows(late, 0) {
		t.Fatal("18:00 UTC on 6 Feb is 7 Feb in Bangkok and must be rejected")
	}
}

func TestOfferTimeWindow(t *testing.T) {
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	o := offer{zone: bkk, dur: 30 * time.Minute, dates: repo.DateRules{TimeFrom: "10:00", TimeTo: "12:00"}}
	at := func(h, m int) time.Time { return time.Date(2026, 2, 5, h-7, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		h, m int
		ok   bool
	}{{10, 0, true}, {11, 30, true}, {11, 45, false}, {9, 30, false}, {12, 0, false}} {
		if got := o.allows(at(c.h, c.m), o.dur); got != c.ok {
			t.Errorf("%02d:%02d got %v want %v", c.h, c.m, got, c.ok)
		}
	}
}

func TestValidAnswerNumber(t *testing.T) {
	for v, ok := range map[string]bool{"12": true, "-3.5": true, "NaN": false, "Inf": false, "0x1p3": false, "1_0": false, "abc": false} {
		if validAnswer(repo.QuestionNumber, v) != ok {
			t.Errorf("%q expected %v", v, ok)
		}
	}
}
