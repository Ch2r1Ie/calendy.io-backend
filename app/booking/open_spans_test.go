package booking

import (
	"encoding/json"
	"testing"
	"time"

	"backend/db/repo"
)

func weekdaySchedule(t *testing.T) repo.TblSchedule {
	t.Helper()

	hours := []repo.TimeRange{{Start: 9 * 60, End: 17 * 60}}
	weekly, err := json.Marshal([][]repo.TimeRange{nil, hours, hours, hours, hours, hours, nil})
	if err != nil {
		t.Fatal(err)
	}

	return repo.TblSchedule{TimeZone: "Asia/Bangkok", Weekly: weekly, Overrides: []byte("[]")}
}

func TestOpenSpansForPickedDays(t *testing.T) {
	row := weekdaySchedule(t)
	loc, _ := time.LoadLocation("Asia/Bangkok")
	from := time.Date(2026, 12, 19, 0, 0, 0, 0, loc)
	to := time.Date(2026, 12, 21, 23, 0, 0, 0, loc)

	cases := []struct {
		name  string
		dates repo.DateRules
		want  int
	}{
		{"no limit keeps the weekly days", repo.DateRules{}, 0},
		{"weekend range opens those days", repo.DateRules{From: "2026-12-19", To: "2026-12-20"}, 2},
		{"specific weekend day opens it", repo.DateRules{Only: []string{"2026-12-20"}}, 1},
		{"range without an end still narrows only", repo.DateRules{From: "2026-12-19"}, 0},
	}

	for _, c := range cases {
		spans, _, err := openSpans(row, c.dates, from, to)
		if err != nil {
			t.Fatal(err)
		}

		weekend := 0

		for _, s := range spans {
			if day := s.Start.In(loc).Weekday(); day == time.Saturday || day == time.Sunday {
				weekend++
			}
		}

		if weekend != c.want {
			t.Fatalf("%s: got %d weekend spans, want %d", c.name, weekend, c.want)
		}
	}
}

func TestPickedDayUsesScheduleZoneWhenLinkZoneDiffers(t *testing.T) {
	row := weekdaySchedule(t)
	bangkok, _ := time.LoadLocation("Asia/Bangkok")
	la, _ := time.LoadLocation("America/Los_Angeles")
	dates := repo.DateRules{Only: []string{"2026-12-20"}}
	o := offer{dates: dates, zone: la, dur: 15 * time.Minute}

	spans, zone, err := openSpans(row, dates, time.Date(2026, 12, 19, 0, 0, 0, 0, bangkok), time.Date(2026, 12, 21, 0, 0, 0, 0, bangkok))
	if err != nil {
		t.Fatal(err)
	}

	picked := 0

	for _, span := range spans {
		if span.Start.In(bangkok).Format("2006-01-02") != "2026-12-20" {
			continue
		}

		picked++

		for at := span.Start; at.Before(span.End); at = at.Add(15 * time.Minute) {
			if !o.allowsIn(at, o.dur, zone) {
				t.Fatalf("%s must stay bookable", at.In(bangkok))
			}
		}
	}

	if picked != 1 {
		t.Fatalf("got %d spans on the picked day", picked)
	}
}

func TestEmptyOverrideKeepsPickedDayClosed(t *testing.T) {
	row := weekdaySchedule(t)
	row.Overrides = []byte(`[{"date":"2026-12-20","ranges":[]}]`)
	bangkok, _ := time.LoadLocation("Asia/Bangkok")

	spans, _, err := openSpans(row, repo.DateRules{Only: []string{"2026-12-20"}}, time.Date(2026, 12, 19, 0, 0, 0, 0, bangkok), time.Date(2026, 12, 21, 0, 0, 0, 0, bangkok))
	if err != nil {
		t.Fatal(err)
	}

	for _, span := range spans {
		if span.Start.In(bangkok).Format("2006-01-02") == "2026-12-20" {
			t.Fatal("the overridden day must stay closed")
		}
	}
}
