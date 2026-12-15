package booking

import (
	"errors"
	"testing"
	"time"

	"backend/app"
)

func TestSessionStartsKeepWallClockAcrossDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata")
	}

	first := time.Date(2026, 3, 2, 10, 0, 0, 0, ny).UTC()
	got := sessionStarts(first, ny, 1, 3)

	for i, g := range got {
		local := g.In(ny)
		if local.Hour() != 10 || local.Weekday() != time.Monday {
			t.Errorf("session %d at %v, want Monday 10:00 local", i+1, local)
		}
	}

	if want := first.AddDate(0, 0, 7).Add(-time.Hour); !got[1].Equal(want) {
		t.Errorf("session 2 = %v, want %v (UTC shifts an hour over the clock change)", got[1], want)
	}
}

func TestSessionStartsInterval(t *testing.T) {
	first := time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)
	got := sessionStarts(first, time.UTC, 2, 3)

	for i, want := range []time.Time{first, first.AddDate(0, 0, 14), first.AddDate(0, 0, 28)} {
		if !got[i].Equal(want) {
			t.Errorf("session %d = %v, want %v", i+1, got[i], want)
		}
	}
}

func TestSeriesStartsValidatesCount(t *testing.T) {
	first := time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)
	o := offer{zone: time.UTC}
	rule := recurrence{weeks: 1, max: 13}

	for _, c := range []struct {
		name  string
		r     recurrence
		count int
		ok    bool
	}{
		{"three months of Mondays", rule, 13, true},
		{"two sessions", rule, 2, true},
		{"one is not a series", rule, 1, false},
		{"zero", rule, 0, false},
		{"over the link's maximum", rule, 14, false},
		{"link is not recurring", recurrence{}, 3, false},
	} {
		got, err := seriesStarts(c.r, o, first, c.count)

		if c.ok && (err != nil || len(got) != c.count) {
			t.Errorf("%s: got %d starts, err %v", c.name, len(got), err)
		}

		if !c.ok && !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%s: err = %v, want invalid request", c.name, err)
		}
	}
}
