package event_type

import "testing"

func TestCheckRecurring(t *testing.T) {
	for _, c := range []struct {
		name         string
		in           *Recurring
		paidOrSeated bool
		weeks, max   int
		ok           bool
	}{
		{"off", nil, false, 0, 0, true},
		{"weekly for 13", &Recurring{IntervalWeeks: 1, MaxOccurrences: 13}, false, 1, 13, true},
		{"fortnightly for 26", &Recurring{IntervalWeeks: 2, MaxOccurrences: 26}, false, 2, 26, true},
		{"cannot be paid or seated", &Recurring{IntervalWeeks: 1, MaxOccurrences: 4}, true, 0, 0, false},
		{"interval too large", &Recurring{IntervalWeeks: 5, MaxOccurrences: 4}, false, 0, 0, false},
		{"interval zero", &Recurring{IntervalWeeks: 0, MaxOccurrences: 4}, false, 0, 0, false},
		{"one session is not recurring", &Recurring{IntervalWeeks: 1, MaxOccurrences: 1}, false, 0, 0, false},
		{"too many sessions", &Recurring{IntervalWeeks: 1, MaxOccurrences: 27}, false, 0, 0, false},
	} {
		weeks, max, ok := checkRecurring(c.in, c.paidOrSeated)
		if ok != c.ok || weeks != c.weeks || max != c.max {
			t.Errorf("%s: got (%d, %d, %v), want (%d, %d, %v)", c.name, weeks, max, ok, c.weeks, c.max, c.ok)
		}
	}
}
