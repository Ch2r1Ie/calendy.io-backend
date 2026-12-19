package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"backend/app"
	"backend/db/repo"
)

type slotHost struct {
	open []app.Span
	busy []app.Span
}

func openSpans(row repo.TblSchedule, from, to time.Time) ([]app.Span, error) {
	loc, err := time.LoadLocation(row.TimeZone)
	if err != nil {
		return nil, err
	}

	var weekly [][]repo.TimeRange

	if err := json.Unmarshal(row.Weekly, &weekly); err != nil {
		return nil, err
	}

	var overrides []repo.DateOverride

	if err := json.Unmarshal(row.Overrides, &overrides); err != nil {
		return nil, err
	}

	byDate := make(map[string][]repo.TimeRange, len(overrides))

	for _, o := range overrides {
		byDate[o.Date] = o.Ranges
	}

	var out []app.Span
	last := midnight(to.In(loc)).AddDate(0, 0, 1)
	for d := midnight(from.In(loc)).AddDate(0, 0, -1); !d.After(last); d = d.AddDate(0, 0, 1) {
		ranges, ok := byDate[d.Format(dateLayout)]
		if !ok && int(d.Weekday()) < len(weekly) {
			ranges = weekly[d.Weekday()]
		}

		for _, r := range ranges {
			s, e := wallClock(d, r.Start, loc), wallClock(d, r.End, loc)
			if e.After(s) {
				out = append(out, app.Span{Start: s, End: e})
			}
		}
	}

	return app.MergeSpans(out), nil
}

func datesOnly(dates repo.DateRules) bool {
	return len(dates.Only) > 0 || (dates.From != "" && dates.To != "")
}

func pickedDay(dates repo.DateRules, day string) bool {
	if (dates.From != "" && day < dates.From) || (dates.To != "" && day > dates.To) {
		return false
	}

	return len(dates.Only) == 0 || slices.Contains(dates.Only, day)
}

func datedSpans(dates repo.DateRules, zone *time.Location, from, to time.Time) []app.Span {
	if zone == nil {
		zone = time.UTC
	}

	start, end := clockMinutes(dates.TimeFrom, defaultDayStart), clockMinutes(dates.TimeTo, defaultDayEnd)

	var out []app.Span

	last := midnight(to.In(zone)).AddDate(0, 0, 1)
	for d := midnight(from.In(zone)).AddDate(0, 0, -1); !d.After(last); d = d.AddDate(0, 0, 1) {
		if !pickedDay(dates, d.Format(dateLayout)) {
			continue
		}

		if s, e := wallClock(d, start, zone), wallClock(d, end, zone); e.After(s) {
			out = append(out, app.Span{Start: s, End: e})
		}
	}

	return app.MergeSpans(out)
}

func clockMinutes(value string, fallback int) int {
	t, err := time.Parse("15:04", value)
	if err != nil {
		return fallback
	}

	return t.Hour()*60 + t.Minute()
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func wallClock(day time.Time, minutes int, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, loc)
}

func starts(spans []app.Span, dur time.Duration, from, to time.Time) []time.Time {
	var out []time.Time

	for _, s := range spans {
		for t := s.Start; !t.Add(dur).After(s.End); t = t.Add(dur) {
			if !t.Before(from) && t.Before(to) {
				out = append(out, t)
			}
		}
	}

	return out
}

func hostSlots(h slotHost, dur, before, after time.Duration, from, to time.Time) []time.Time {
	var out []time.Time

	for _, t := range starts(h.open, dur, from, to) {
		if !app.Overlaps(h.busy, t.Add(-before), t.Add(dur+after)) {
			out = append(out, t)
		}
	}

	return out
}

func busyByHost(rows []repo.Busy) map[int64][]app.Span {
	out := make(map[int64][]app.Span)

	for _, b := range rows {
		out[b.UserID] = append(out[b.UserID],
			app.Span{
				Start: b.StartAt,
				End:   b.EndAt,
			})
	}

	return out
}

func parseSpan(fromRaw, toRaw string) (time.Time, time.Time, error) {
	from, err1 := time.Parse(time.RFC3339, fromRaw)
	to, err2 := time.Parse(time.RFC3339, toRaw)
	if err1 != nil || err2 != nil || !to.After(from) || to.Sub(from) > maxSpan {
		return time.Time{}, time.Time{}, &app.Err_InvalidRequest
	}

	return from.UTC(), to.UTC(), nil
}

func window(now, from, to time.Time, notice time.Duration) (time.Time, time.Time, bool) {
	lo := laterOf(from, now.Add(notice))
	hi := earlierOf(to, now.Add(bookingWindow))
	return lo, hi, hi.After(lo)
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

func earlierOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}

func (s *Service) slots(ctx context.Context, from, to time.Time, o offer) (SlotsResponse, error) {
	out := SlotsResponse{Slots: []time.Time{}}
	lo, hi, ok := window(s.now().UTC(), from, to, o.notice)
	if !ok {
		return out, nil
	}

	host, found, taken, err := s.slotHost(ctx, o.userID, o.schedule, o.dates, o.zone, lo, hi, true, o.rule)
	if err != nil {
		return SlotsResponse{}, err
	}

	if !found {
		return out, nil
	}

	if o.rule != nil && o.showSeats {
		out.SeatsLeft = map[string]int{}
	}

	for _, t := range hostSlots(host, o.dur, o.before, o.after, lo, hi) {
		if !o.allows(t, o.dur) {
			continue
		}

		out.Slots = append(out.Slots, t.UTC())
		if out.SeatsLeft != nil {
			out.SeatsLeft[t.UTC().Format(time.RFC3339)] = o.rule.seats - taken[t.UnixNano()]
		}
	}

	return out, nil
}

// linkSchedule returns the schedule a link uses: the one the owner picked for it, or their
// default when none was picked or the picked one no longer exists.
func (s *Service) linkSchedule(ctx context.Context, userID int64, scheduleID *int64) (repo.TblSchedule, bool, error) {
	if scheduleID != nil {
		picked, err := s.schedules.Schedule(ctx, userID, *scheduleID)
		if err == nil {
			return picked, true, nil
		}

		if !errors.Is(err, repo.ErrNotFound) {
			slog.ErrorContext(ctx, "failed to load the link's schedule for slots", app.ErrAttr(err), slog.Int64("user_id", userID))

			return repo.TblSchedule{}, false, err
		}
	}

	defaults, err := s.schedules.DefaultSchedules(ctx, []int64{userID})
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's default schedule for slots", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblSchedule{}, false, err
	}

	if len(defaults) == 0 {
		return repo.TblSchedule{}, false, nil
	}

	return defaults[0], true, nil
}

func (s *Service) slotHost(ctx context.Context, userID int64, scheduleID *int64, dates repo.DateRules, zone *time.Location, from, to time.Time, withBusy bool, rule *seatRule) (slotHost, bool, map[int64]int, error) {
	ids := []int64{userID}

	var schedule repo.TblSchedule

	if !datesOnly(dates) {
		row, ok, err := s.linkSchedule(ctx, userID, scheduleID)
		if err != nil {
			return slotHost{}, false, nil, err
		}

		if !ok {
			return slotHost{}, false, nil, nil
		}

		schedule = row
	}

	taken := map[int64]int{}
	var busy []app.Span

	if withBusy {
		s.expireUnpaid(ctx)
		held, err := s.bookings.HostBusy(ctx, ids, from.Add(-24*time.Hour), to.Add(24*time.Hour))
		if err != nil {
			slog.ErrorContext(ctx, "failed to load the host's existing bookings for slots", app.ErrAttr(err), slog.Int64("user_id", userID))

			return slotHost{}, false, nil, err
		}

		extra, err := s.blocked(ctx, ids, from.Add(-24*time.Hour), to.Add(24*time.Hour))
		if err != nil {
			return slotHost{}, false, nil, err
		}

		held, extra, taken = shareSeats(held, extra, rule)
		busy = busyByHost(append(held, extra...))[userID]
	}

	if datesOnly(dates) {
		return slotHost{open: datedSpans(dates, zone, from, to), busy: busy}, true, taken, nil
	}

	open, err := openSpans(schedule, from, to)
	if err != nil {
		return slotHost{}, false, nil, err
	}

	return slotHost{open: open, busy: busy}, true, taken, nil
}
