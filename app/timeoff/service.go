package timeoff

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	repo repo.TimeOffRepository
	now  func() time.Time
}

func NewService(r repo.TimeOffRepository, now func() time.Time) *Service {
	return &Service{repo: r, now: now}
}

func (s *Service) List(ctx context.Context, userID int64) (TimeOffResponse, error) {
	rows, err := s.repo.TimeOffs(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's time off entries", app.ErrAttr(err), slog.Int64("user_id", userID))

		return TimeOffResponse{}, err
	}

	holidayRows, err := s.repo.TimeOffHolidays(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's holiday time off", app.ErrAttr(err), slog.Int64("user_id", userID))

		return TimeOffResponse{}, err
	}

	var country *string
	c, err := s.repo.TimeOffHolidayCountry(ctx, userID)

	switch {
	case errors.Is(err, repo.ErrNotFound):
	case err != nil:
		slog.ErrorContext(ctx, "failed to load the user's holiday country", app.ErrAttr(err), slog.Int64("user_id", userID))

		return TimeOffResponse{}, err
	default:
		country = &c
	}

	entries := make([]Entry, 0, len(rows))

	for _, row := range rows {
		entries = append(entries, toEntry(row))
	}

	holidays := make([]BlockedHoliday, 0, len(holidayRows))

	for _, row := range holidayRows {
		holidays = append(holidays, toBlockedHoliday(row))
	}

	return TimeOffResponse{Entries: entries, HolidayCountry: country, Holidays: holidays}, nil
}

func (s *Service) Create(ctx context.Context, userID int64, req EntryRequest) (Entry, error) {
	clean, today, ok := s.cleanEntry(req)
	if !ok || clean.EndDate < today {
		return Entry{}, &app.Err_InvalidRequest
	}

	now := s.now().UTC()
	clean.UserID = userID
	clean.CreatedAt = now
	clean.UpdatedAt = now
	row, err := s.repo.AddTimeOff(ctx, clean, maxEntries)

	switch {
	case errors.Is(err, repo.ErrTimeOffLimit):
		return Entry{}, &app.Err_InvalidRequest
	case errors.Is(err, repo.ErrTimeOffOverlap):
		return Entry{}, &app.Err_Conflict
	case err != nil:
		slog.ErrorContext(ctx, "failed to create the time off entry", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Entry{}, err
	}

	return toEntry(row), nil
}

func (s *Service) Update(ctx context.Context, userID, id int64, req EntryRequest) (Entry, error) {
	clean, today, ok := s.cleanEntry(req)
	if !ok || clean.EndDate < today {
		return Entry{}, &app.Err_InvalidRequest
	}

	clean.ID = id
	clean.UserID = userID
	clean.UpdatedAt = s.now().UTC()
	row, err := s.repo.UpdateTimeOff(ctx, clean)

	switch {
	case errors.Is(err, repo.ErrNotFound):
		return Entry{}, &app.Err_NotFound
	case errors.Is(err, repo.ErrTimeOffOverlap):
		return Entry{}, &app.Err_Conflict
	case err != nil:
		slog.ErrorContext(ctx, "failed to save the time off entry changes", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Entry{}, err
	}

	return toEntry(row), nil
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	err := s.repo.DeleteTimeOff(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to delete the time off entry", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))
	}

	return err
}

func (s *Service) SetHolidays(ctx context.Context, userID int64, req HolidaysRequest) (TimeOffResponse, error) {
	country := strings.ToUpper(strings.TrimSpace(req.Country))
	timeZone := strings.TrimSpace(req.TimeZone)
	loc, ok := app.LoadTimeZone(timeZone)

	if !ok || !validCountry(country) || len(req.Holidays) > maxHolidaysPerCountry {
		return TimeOffResponse{}, &app.Err_InvalidRequest
	}

	earliest, latest := window(s.now(), loc)
	seen := make(map[string]bool, len(req.Holidays))
	rows := make([]repo.TblTimeOffHoliday, 0, len(req.Holidays))

	for _, h := range req.Holidays {
		name := strings.TrimSpace(h.Name)
		if !validDate(h.Date) ||
			h.Date < earliest ||
			h.Date > latest ||
			name == "" || utf8.RuneCountInString(name) > maxHolidayNameRunes {
			return TimeOffResponse{}, &app.Err_InvalidRequest
		}

		key := h.Date + "|" + name
		if seen[key] {
			continue
		}

		seen[key] = true
		rows = append(rows, repo.TblTimeOffHoliday{
			Date:     h.Date,
			Name:     name,
			TimeZone: timeZone,
		})
	}

	err := s.repo.ReplaceTimeOffHolidays(
		ctx,
		userID,
		country,
		rows,
		req.Pick,
		maxHolidayRows,
		s.now().UTC(),
	)

	if errors.Is(err, repo.ErrTimeOffLimit) {
		return TimeOffResponse{}, &app.Err_InvalidRequest
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to save the user's holiday time off", app.ErrAttr(err), slog.Int64("user_id", userID))

		return TimeOffResponse{}, err
	}

	return s.List(ctx, userID)
}

func (s *Service) cleanEntry(req EntryRequest) (repo.TblTimeOff, string, bool) {
	timeZone := strings.TrimSpace(req.TimeZone)
	note := strings.TrimSpace(req.Note)
	reason := strings.TrimSpace(req.Reason)
	loc, ok := app.LoadTimeZone(timeZone)

	if !ok || !validReasons[reason] || utf8.RuneCountInString(note) > maxNoteRunes ||
		!validDate(req.Start) || !validDate(req.End) || req.End < req.Start {
		return repo.TblTimeOff{}, "", false
	}

	start, _ := time.Parse(dateLayout, req.Start)
	end, _ := time.Parse(dateLayout, req.End)
	if int(end.Sub(start).Hours()/24)+1 > maxRangeDays {
		return repo.TblTimeOff{}, "", false
	}

	now := s.now()
	earliest, latest := window(now, loc)
	if req.Start < earliest || req.End > latest {
		return repo.TblTimeOff{}, "", false
	}

	return repo.TblTimeOff{
		StartDate: req.Start,
		EndDate:   req.End,
		TimeZone:  timeZone,
		Reason:    reason,
		Note:      note,
	}, now.In(loc).Format(dateLayout), true
}

func window(now time.Time, loc *time.Location) (string, string) {
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	return today.AddDate(0, 0, -pastWindowDays).Format(dateLayout), today.AddDate(futureWindowYears, 0, 0).Format(dateLayout)
}

func validDate(s string) bool {
	t, err := time.Parse(dateLayout, s)
	return err == nil && t.Format(dateLayout) == s
}

func validCountry(c string) bool {
	return len(c) == 2 && c[0] >= 'A' && c[0] <= 'Z' && c[1] >= 'A' && c[1] <= 'Z'
}

func toEntry(row repo.TblTimeOff) Entry {
	return Entry{
		ID:       strconv.FormatInt(row.ID, 10),
		Start:    row.StartDate,
		End:      row.EndDate,
		TimeZone: row.TimeZone,
		Reason:   row.Reason,
		Note:     row.Note,
	}
}

func toBlockedHoliday(row repo.TblTimeOffHoliday) BlockedHoliday {
	return BlockedHoliday{
		Country:  row.Country,
		Date:     row.Date,
		Name:     row.Name,
		TimeZone: row.TimeZone,
	}
}
