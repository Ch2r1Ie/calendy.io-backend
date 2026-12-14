package booking

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type offer struct {
	userID    int64
	dur       time.Duration
	rule      *seatRule
	showSeats bool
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
		case repo.QuestionShort, repo.QuestionLong:
			if q.Hidden {
				continue
			}

			v := strings.TrimSpace(req.Answers[q.ID])
			if utf8.RuneCountInString(v) > maxNotesRunes || (q.Required && v == "") {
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

func (s *Service) book(ctx context.Context, o offer, g guest, tpl repo.TblBooking) (repo.TblBooking, bool, error) {
	s.expireUnpaid(ctx)
	now := s.now().UTC()
	if g.start.Before(now.Add(minNotice)) || g.start.After(now.Add(bookingWindow)) {
		return repo.TblBooking{}, false, &app.Err_SlotUnavailable
	}

	end := g.start.Add(o.dur)
	host, found, _, err := s.slotHost(ctx, o.userID, g.start, end, false, nil)
	if err != nil {
		return repo.TblBooking{}, false, err
	}

	if !found || len(starts(host.open, o.dur, g.start, g.start.Add(time.Nanosecond))) == 0 {
		return repo.TblBooking{}, false, &app.Err_SlotUnavailable
	}

	free, err := s.unblocked(ctx, o.userID, g.start, o.dur, o.rule)
	if err != nil {
		return repo.TblBooking{}, false, err
	}

	if !free {
		return repo.TblBooking{}, false, &app.Err_SlotUnavailable
	}

	guard := func(busy []repo.Busy) error {
		busy, _, _ = shareSeats(busy, nil, o.rule)
		if app.Overlaps(busyByHost(busy)[o.userID], g.start, end) {
			return repo.ErrSlotTaken
		}

		return nil
	}

	tpl.UID = app.RandomToken(uidBytes)
	tpl.StartAt, tpl.EndAt = g.start, end

	if len(g.guests) > 0 {
		tpl.GuestEmails, _ = json.Marshal(g.guests)
	}

	if len(g.answers) > 0 {
		tpl.Answers, _ = json.Marshal(g.answers)
	}

	tpl.AttendeeName, tpl.AttendeeEmail, tpl.AttendeePhone, tpl.AttendeeTimeZone, tpl.Notes = g.name, g.email, g.phone, g.zone, g.notes
	tpl.CreatedAt = now
	b, err := s.bookings.AddBooking(ctx, tpl, o.userID, guard)
	if errors.Is(err, repo.ErrSlotTaken) {
		return repo.TblBooking{}, false, &app.Err_SlotUnavailable
	}

	if err != nil {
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

func (s *Service) unblocked(ctx context.Context, userID int64, start time.Time, dur time.Duration, rule *seatRule) (bool, error) {
	end := start.Add(dur)
	ids := []int64{userID}
	busy, err := s.blocked(ctx, ids, start, end)
	if err != nil {
		return false, err
	}

	if rule != nil {
		held, err := s.bookings.HostBusy(ctx, ids, start, end)
		if err != nil {
			return false, err
		}

		_, busy, _ = shareSeats(held, busy, rule)
	}

	return !app.Overlaps(busyByHost(busy)[userID], start, end), nil
}
