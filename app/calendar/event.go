package calendar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"backend/app"
	"backend/db/repo"
	"backend/http/calendar_api"
)

func isNoCalendar(err error) bool { return errors.Is(err, &app.Err_NotFound) }

func (s *Service) addEvent(ctx context.Context, p provider, userID int64, ev app.CalendarEvent) (EventRef, error) {
	if !ev.End.After(ev.Start) || strings.TrimSpace(ev.Title) == "" {
		return EventRef{}, &app.Err_InvalidRequest
	}

	conn, err := s.repo.CalendarConnection(ctx, userID, p.id)
	if errors.Is(err, repo.ErrNotFound) {
		return EventRef{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the calendar connection to add the event", app.ErrAttr(err), slog.Int64("user_id", userID))

		return EventRef{}, err
	}

	if conn.Status != repo.CalendarStatusOK {
		return EventRef{}, &app.Err_CalendarAuth
	}

	cals, err := s.repo.ConnectedCalendars(ctx, userID, conn.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the connected calendars to add the event", app.ErrAttr(err), slog.Int64("user_id", userID))

		return EventRef{}, err
	}

	calendarID := eventCalendar(cals, ev.Meet && p.id == Google)
	if calendarID == "" {
		return EventRef{}, &app.Err_NotFound
	}

	cctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()

	apiEvent := toAPIEvent(ev)

	if ev.Meet {
		apiEvent.MeetRequestID = app.RandomToken(meetRequestBytes)
	}

	var created calendar_api.Created
	err = s.withToken(cctx, p, conn, func(token string) error {
		c, err := p.client.InsertEvent(cctx, token, calendarID, apiEvent)
		created = c
		return err
	})

	if err != nil {
		return EventRef{}, s.providerError(ctx, conn, err, "add event")
	}

	if created.ID == "" || len(created.ID) > maxEventIDBytes {
		return EventRef{}, &app.Err_Technical
	}

	s.forgetBusy(userID)
	meetURL := created.MeetURL
	if !strings.HasPrefix(meetURL, meetURLPrefix) {
		meetURL = ""
	}

	return EventRef{Provider: p.id, CalendarID: calendarID, EventID: created.ID, MeetURL: meetURL}, nil
}

func (s *Service) removeEvent(ctx context.Context, userID int64, ref EventRef) error {
	if ref.CalendarID == "" || ref.EventID == "" {
		return &app.Err_InvalidRequest
	}

	p, ok := s.provider(ref.Provider)
	if !ok {
		return &app.Err_NotFound
	}

	conn, err := s.repo.CalendarConnection(ctx, userID, p.id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the calendar connection to remove the event", app.ErrAttr(err), slog.Int64("user_id", userID))

		return err
	}

	if conn.Status != repo.CalendarStatusOK {
		return &app.Err_CalendarAuth
	}

	cctx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	defer cancel()

	err = s.withToken(cctx, p, conn, func(token string) error {
		return p.client.DeleteEvent(cctx, token, ref.CalendarID, ref.EventID)
	})

	if errors.Is(err, calendar_api.ErrNotFound) {
		err = nil
	}

	if err != nil {
		return s.providerError(ctx, conn, err, "remove event")
	}

	s.forgetBusy(userID)
	return nil
}

func (s *Service) AddBookingEvents(ctx context.Context, bookingID int64, hostUserIDs []int64, ev app.CalendarEvent) (string, error) {
	existing, err := s.repo.BookingCalendarEvents(ctx, bookingID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking's existing calendar events", app.ErrAttr(err), slog.Int64("booking_id", bookingID))

		return "", err
	}

	meetURL := ""
	failed, tried := 0, 0

	for _, p := range s.providers {
		done := make(map[int64]bool, len(existing))

		for _, e := range existing {
			if e.Provider == p.id {
				done[e.UserID] = true
			}
		}

		for _, userID := range hostUserIDs {
			if done[userID] {
				continue
			}

			done[userID] = true
			tried++

			ref, err := s.addEvent(ctx, p, userID, ev)
			if isNoCalendar(err) {
				continue
			}

			if err != nil {
				failed++
				slog.ErrorContext(ctx, "failed to add the booking to a host's calendar", app.ErrAttr(err), slog.Int64("booking_id", bookingID), slog.Int64("user_id", userID))
				continue
			}

			event := repo.TblBookingCalendarEvent{
				BookingID:  bookingID,
				UserID:     userID,
				Provider:   ref.Provider,
				CalendarID: ref.CalendarID,
				EventID:    ref.EventID,
				CreatedAt:  s.now().UTC(),
			}

			if err := s.repo.AddBookingCalendarEvent(ctx, event); err != nil {
				failed++
				slog.ErrorContext(ctx, "calendar: save event reference failed", slog.Int64("booking_id", bookingID), slog.Int64("user_id", userID), slog.String("error", err.Error()))

				if rerr := s.removeEvent(ctx, userID, ref); rerr != nil {
					slog.ErrorContext(ctx, "calendar: remove orphan event failed", slog.Int64("booking_id", bookingID), slog.Int64("user_id", userID), slog.String("error", rerr.Error()))
				}

				continue
			}

			if ref.MeetURL != "" && meetURL == "" {
				meetURL = ref.MeetURL
				ev.Meet = false
				ev.Location = meetURL
			}
		}
	}

	if failed > 0 {
		return meetURL, fmt.Errorf("calendar: add booking events failed for %d of %d hosts", failed, tried)
	}

	return meetURL, nil
}

func (s *Service) RemoveBookingEvents(ctx context.Context, bookingID int64) error {
	rows, err := s.repo.BookingCalendarEvents(ctx, bookingID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking's calendar events to remove", app.ErrAttr(err), slog.Int64("booking_id", bookingID))

		return err
	}

	failed := 0

	for _, row := range rows {
		ref := EventRef{Provider: row.Provider, CalendarID: row.CalendarID, EventID: row.EventID}
		err := s.removeEvent(ctx, row.UserID, ref)
		if err != nil && !isNoCalendar(err) {
			failed++
			continue
		}

		if err := s.repo.DeleteBookingCalendarEvent(ctx, row.BookingID, row.UserID, row.Provider); err != nil && !errors.Is(err, repo.ErrNotFound) {
			failed++
		}
	}

	if failed > 0 {
		return fmt.Errorf("calendar: remove booking events failed for %d of %d events", failed, len(rows))
	}

	return nil
}

func toAPIEvent(ev app.CalendarEvent) calendar_api.Event {
	tz := strings.TrimSpace(ev.TimeZone)
	if _, ok := app.LoadTimeZone(tz); !ok {
		tz = "UTC"
	}

	return calendar_api.Event{
		Title:         strings.TrimSpace(app.LimitRunes(ev.Title, maxEventTitleRunes)),
		Description:   strings.TrimSpace(app.LimitRunes(ev.Description, maxEventDescriptionRunes)),
		Location:      strings.TrimSpace(app.LimitRunes(ev.Location, maxEventLocationRunes)),
		Start:         ev.Start.UTC(),
		End:           ev.End.UTC(),
		TimeZone:      tz,
		AttendeeName:  strings.TrimSpace(app.LimitRunes(ev.AttendeeName, maxEventNameRunes)),
		AttendeeEmail: strings.TrimSpace(ev.AttendeeEmail),
	}
}

// eventCalendar picks the calendar a booking event goes on: the chosen destination. For a Google Meet
// link (needsLink) a Google calendar is always found, because the link only exists as part of an event,
// so without a destination the primary writable calendar (or the first writable one) is used.
func eventCalendar(cals []repo.TblConnectedCalendar, needsLink bool) string {
	for _, cal := range cals {
		if cal.IsDestination {
			return cal.CalendarID
		}
	}

	if !needsLink {
		return ""
	}

	first := ""

	for _, cal := range cals {
		if !cal.Writable {
			continue
		}

		if cal.Primary {
			return cal.CalendarID
		}

		if first == "" {
			first = cal.CalendarID
		}
	}

	return first
}

// MeetReady reports whether the user can have Google Meet links made: a working Google connection
// with at least one calendar a booking event can be written to.
func (s *Service) MeetReady(ctx context.Context, userID int64) (bool, error) {
	if _, ok := s.provider(Google); !ok {
		return false, nil
	}

	conn, err := s.repo.CalendarConnection(ctx, userID, Google)
	if errors.Is(err, repo.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to check the Google connection for Meet links", app.ErrAttr(err), slog.Int64("user_id", userID))

		return false, err
	}

	if conn.Status != repo.CalendarStatusOK {
		return false, nil
	}

	cals, err := s.repo.ConnectedCalendars(ctx, userID, conn.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the Google calendars for Meet links", app.ErrAttr(err), slog.Int64("user_id", userID))

		return false, err
	}

	return eventCalendar(cals, true) != "", nil
}
