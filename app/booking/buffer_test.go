package booking

import (
	"testing"
	"time"

	"backend/app"
)

func TestHostSlotsBuffer(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 3, 2, h, m, 0, 0, time.UTC) }
	host := slotHost{
		open: []app.Span{{Start: at(9, 0), End: at(12, 0)}},
		busy: []app.Span{{Start: at(10, 0), End: at(10, 30)}},
	}
	dur := 30 * time.Minute
	min := time.Minute

	hours := func(got []time.Time) []string {
		out := make([]string, len(got))
		for i, g := range got {
			out[i] = g.Format("15:04")
		}

		return out
	}

	cases := []struct {
		name          string
		before, after time.Duration
		want          []string
	}{
		{"none", 0, 0, []string{"09:00", "09:30", "10:30", "11:00", "11:30"}},
		{"after", 0, 30 * min, []string{"09:00", "10:30", "11:00", "11:30"}},
		{"before", 30 * min, 0, []string{"09:00", "09:30", "11:00", "11:30"}},
		{"both", 15 * min, 15 * min, []string{"09:00", "11:00", "11:30"}},
	}

	for _, c := range cases {
		got := hours(hostSlots(host, dur, c.before, c.after, at(0, 0), at(23, 0)))
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}

		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
}
