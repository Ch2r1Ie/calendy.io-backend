package booking

import (
	"testing"
	"time"

	"backend/db/repo"
)

func TestDatedSpansOpenPickedDaysOnly(t *testing.T) {
	bangkok, _ := time.LoadLocation("Asia/Bangkok")
	from := time.Date(2026, 12, 18, 0, 0, 0, 0, bangkok)
	to := time.Date(2026, 12, 24, 0, 0, 0, 0, bangkok)

	cases := []struct {
		name  string
		dates repo.DateRules
		days  []string
	}{
		{"weekend range", repo.DateRules{From: "2026-12-19", To: "2026-12-20"}, []string{"2026-12-19"}},
		{"specific day", repo.DateRules{Only: []string{"2026-12-20"}}, []string{"2026-12-20"}},
		{"range and days intersect", repo.DateRules{From: "2026-12-19", To: "2026-12-23", Only: []string{"2026-12-21", "2026-12-25"}}, []string{"2026-12-21"}},
		{"separate days stay apart", repo.DateRules{Only: []string{"2026-12-19", "2026-12-22"}}, []string{"2026-12-19", "2026-12-22"}},
	}

	for _, c := range cases {
		spans := datedSpans(c.dates, bangkok, from, to)

		if len(spans) != len(c.days) {
			t.Fatalf("%s: got %d spans, want %d", c.name, len(spans), len(c.days))
		}

		for i, span := range spans {
			if got := span.Start.In(bangkok).Format(dateLayout); got != c.days[i] {
				t.Fatalf("%s: span %d on %s, want %s", c.name, i, got, c.days[i])
			}

			if h, m := span.Start.In(bangkok).Hour(), span.Start.In(bangkok).Minute(); h != 0 || m != 0 {
				t.Fatalf("%s: starts at %02d:%02d, want 00:00", c.name, h, m)
			}
		}
	}
}

func TestDatedSpansDefaultToTheWholeDay(t *testing.T) {
	bangkok, _ := time.LoadLocation("Asia/Bangkok")
	dates := repo.DateRules{Only: []string{"2026-12-19"}}

	spans := datedSpans(dates, bangkok, time.Date(2026, 12, 19, 0, 0, 0, 0, bangkok), time.Date(2026, 12, 19, 23, 0, 0, 0, bangkok))
	if len(spans) != 1 || spans[0].End.Sub(spans[0].Start) != 24*time.Hour {
		t.Fatalf("got %v", spans)
	}
}

func TestDatedSpansUseTheTimeWindow(t *testing.T) {
	bangkok, _ := time.LoadLocation("Asia/Bangkok")
	dates := repo.DateRules{Only: []string{"2026-12-20"}, TimeFrom: "10:30", TimeTo: "12:00"}

	spans := datedSpans(dates, bangkok, time.Date(2026, 12, 20, 0, 0, 0, 0, bangkok), time.Date(2026, 12, 20, 23, 0, 0, 0, bangkok))
	if len(spans) != 1 {
		t.Fatalf("got %d spans", len(spans))
	}

	if spans[0].End.Sub(spans[0].Start) != 90*time.Minute || spans[0].Start.In(bangkok).Format("15:04") != "10:30" {
		t.Fatalf("got %s to %s", spans[0].Start.In(bangkok), spans[0].End.In(bangkok))
	}
}

func TestDatesOnlyNeedsACompleteChoice(t *testing.T) {
	cases := map[string]struct {
		dates repo.DateRules
		want  bool
	}{
		"nothing":     {repo.DateRules{}, false},
		"start only":  {repo.DateRules{From: "2026-12-19"}, false},
		"end only":    {repo.DateRules{To: "2026-12-19"}, false},
		"full range":  {repo.DateRules{From: "2026-12-19", To: "2026-12-20"}, true},
		"single days": {repo.DateRules{Only: []string{"2026-12-19"}}, true},
		"time window": {repo.DateRules{TimeFrom: "09:00", TimeTo: "10:00"}, false},
	}

	for name, c := range cases {
		if got := datesOnly(c.dates); got != c.want {
			t.Fatalf("%s: got %v", name, got)
		}
	}
}
