package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type offer struct {
	userID    int64
	schedule  *int64
	dur       time.Duration
	rule      *seatRule
	showSeats bool
	notice    time.Duration
	before    time.Duration
	after     time.Duration
	dates     repo.DateRules
	zone      *time.Location
}

type guest struct {
	name    string
	email   string
	phone   string
	notes   string
	answers []repo.Answer
	guests  []string
	zone    string
	start   time.Time
}

func cleanGuests(in []string, own string) ([]string, bool) {
	if len(in) > maxGuests {
		return nil, false
	}

	seen := map[string]bool{strings.ToLower(own): true}
	var out []string

	for _, raw := range in {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}

		if !app.ValidEmail(e) {
			return nil, false
		}

		if k := strings.ToLower(e); !seen[k] {
			seen[k] = true
			out = append(out, e)
		}
	}

	return out, true
}

func validPhone(p string) bool {
	if p == "" {
		return true
	}

	if utf8.RuneCountInString(p) < 5 || utf8.RuneCountInString(p) > maxPhoneRunes {
		return false
	}

	digits := 0

	for _, r := range p {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
		default:
			return false
		}
	}

	return digits >= 5
}

func parseGuest(req BookRequest, questions []repo.Question) (guest, error) {
	g := guest{
		name:  strings.TrimSpace(req.Name),
		email: strings.TrimSpace(req.Email),
		phone: strings.TrimSpace(req.Phone),
		notes: strings.TrimSpace(req.Notes),
		zone:  strings.TrimSpace(req.TimeZone),
	}

	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil || g.name == "" || utf8.RuneCountInString(g.name) > maxNameRunes || !app.ValidEmail(g.email) ||
		utf8.RuneCountInString(g.notes) > maxNotesRunes || !validPhone(g.phone) || !app.ValidTimeZone(g.zone) {
		return guest{}, &app.Err_InvalidRequest
	}

	for _, q := range questions {
		switch q.Type {
		case repo.QuestionPhone:
			if q.Hidden {
				g.phone = ""
			} else if q.Required && g.phone == "" {
				return guest{}, &app.Err_InvalidRequest
			}
		case repo.QuestionNotes:
			if q.Hidden {
				g.notes = ""
			} else if q.Required && g.notes == "" {
				return guest{}, &app.Err_InvalidRequest
			}
		case repo.QuestionGuests:
			if q.Hidden {
				continue
			}

			list, ok := cleanGuests(req.Guests, g.email)
			if !ok || (q.Required && len(list) == 0) {
				return guest{}, &app.Err_InvalidRequest
			}

			g.guests = list
		case
			repo.QuestionShort,
			repo.QuestionLong,
			repo.QuestionNumber,
			repo.QuestionURL,
			repo.QuestionDate,
			repo.QuestionCheck:

			if q.Hidden {
				continue
			}

			v := strings.TrimSpace(req.Answers[q.ID])
			if utf8.RuneCountInString(v) > maxNotesRunes || (q.Required && v == "") || !validAnswer(q.Type, v) || (q.Required && q.Type == repo.QuestionCheck && v != "Yes") {
				return guest{}, &app.Err_InvalidRequest
			}

			if v != "" {
				g.answers = append(g.answers, repo.Answer{ID: q.ID, Label: q.Label, Value: v})
			}
		}
	}

	g.start = start.UTC()
	return g, nil
}

func (s *Service) checkSlot(ctx context.Context, o offer, start, now time.Time, inWindow bool) error {
	if inWindow && (start.Before(now.Add(o.notice)) || !start.Before(now.Add(bookingWindow))) {
		return &app.Err_SlotUnavailable
	}

	host, found, _, err := s.slotHost(ctx, o.userID, o.schedule, o.dates, start, start.Add(o.dur), false, nil)
	if err != nil {
		return err
	}

	if !found || !o.allowsIn(start, o.dur, host.zone) || len(starts(host.open, o.dur, start, start.Add(time.Nanosecond))) == 0 {
		return &app.Err_SlotUnavailable
	}

	free, err := s.unblocked(ctx, o, start)
	if err != nil {
		return err
	}

	if !free {
		return &app.Err_SlotUnavailable
	}

	return nil
}

func fillGuest(tpl *repo.TblBooking, g guest, now time.Time) {
	if len(g.guests) > 0 {
		tpl.GuestEmails, _ = json.Marshal(g.guests)
	}

	if len(g.answers) > 0 {
		tpl.Answers, _ = json.Marshal(g.answers)
	}

	tpl.AttendeeName, tpl.AttendeeEmail, tpl.AttendeePhone, tpl.AttendeeTimeZone, tpl.Notes = g.name, g.email, g.phone, g.zone, g.notes
	tpl.CreatedAt = now
}

func (s *Service) book(ctx context.Context, o offer, g guest, tpl repo.TblBooking) (repo.TblBooking, bool, error) {
	s.expireUnpaid(ctx)
	now := s.now().UTC()

	if err := s.checkSlot(ctx, o, g.start, now, true); err != nil {
		return repo.TblBooking{}, false, err
	}

	end := g.start.Add(o.dur)

	guard := func(busy []repo.Busy) error {
		busy, _, _ = shareSeats(busy, nil, o.rule)
		if app.Overlaps(
			busyByHost(busy)[o.userID],
			g.start.Add(-o.before),
			end.Add(o.after),
		) {
			return repo.ErrSlotTaken
		}

		return nil
	}

	tpl.UID = app.RandomToken(uidBytes)
	tpl.StartAt, tpl.EndAt = g.start, end

	fillGuest(&tpl, g, now)
	b, err := s.bookings.AddBooking(ctx, tpl, o.userID, repo.Buffer{Before: o.before, After: o.after}, guard)
	if errors.Is(err, repo.ErrSlotTaken) {
		return repo.TblBooking{}, false, &app.Err_SlotUnavailable
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to create the booking", app.ErrAttr(err), slog.Int64("host_id", o.userID), slog.Int64("event_type_id", tpl.EventTypeID))

		return repo.TblBooking{}, false, err
	}

	return b, b.UID == tpl.UID, nil
}

func (s *Service) blocked(ctx context.Context, userIDs []int64, from, to time.Time) ([]repo.Busy, error) {
	var out []repo.Busy

	for _, f := range s.blockers {
		busy, err := f(ctx, userIDs, from, to)
		if err != nil {
			return nil, err
		}

		out = append(out, busy...)
	}

	return out, nil
}

func (s *Service) unblocked(ctx context.Context, o offer, start time.Time) (bool, error) {
	from, to := start.Add(-o.before), start.Add(o.dur+o.after)
	ids := []int64{o.userID}
	busy, err := s.blocked(ctx, ids, from, to)
	if err != nil {
		return false, err
	}

	held, err := s.bookings.HostBusy(ctx, ids, from, to)
	if err != nil {
		slog.ErrorContext(ctx, "failed to check whether the requested time is still free", app.ErrAttr(err), slog.Int64("host_id", o.userID))

		return false, err
	}

	held, busy, _ = shareSeats(held, busy, o.rule)

	return !app.Overlaps(busyByHost(append(held, busy...))[o.userID], from, to), nil
}

func validAnswer(kind, v string) bool {
	if v == "" {
		return true
	}

	switch kind {
	case repo.QuestionNumber:
		f, err := strconv.ParseFloat(v, 64)
		return err == nil &&
			!math.IsNaN(f) &&
			!math.IsInf(f, 0) &&
			!strings.ContainsAny(v, "xXpP_") &&
			utf8.RuneCountInString(v) <= 30

	case repo.QuestionURL:
		u, err := url.Parse(v)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""

	case repo.QuestionDate:
		_, err := time.Parse("2006-01-02", v)
		return err == nil

	case repo.QuestionCheck:
		return v == "Yes" || v == "No"
	}

	return true
}

func (o offer) allows(t time.Time, dur time.Duration) bool {
	return o.allowsIn(t, dur, o.zone)
}

func (o offer) allowsIn(t time.Time, dur time.Duration, dayZone *time.Location) bool {
	d := o.dates
	if d.From == "" && d.To == "" && len(d.Only) == 0 && d.TimeFrom == "" {
		return true
	}

	zone := o.zone
	if zone == nil {
		zone = time.UTC
	}

	local := t.In(zone)

	if dayZone == nil {
		dayZone = zone
	}

	day := t.In(dayZone).Format("2006-01-02")

	if (d.From != "" && day < d.From) || (d.To != "" && day > d.To) {
		return false
	}

	if len(d.Only) > 0 && !slices.Contains(d.Only, day) {
		return false
	}

	if d.TimeFrom == "" {
		return true
	}

	start := local.Format("15:04")
	end := local.Add(dur).Format("15:04")

	return start >= d.TimeFrom && start < d.TimeTo && (end <= d.TimeTo && end > start)
}
