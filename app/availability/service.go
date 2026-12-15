package availability

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	repo repo.ScheduleRepository
	now  func() time.Time
}

func NewService(
	repo repo.ScheduleRepository,
	now func() time.Time,
) *Service {
	return &Service{
		repo: repo,
		now:  now,
	}
}

func (s *Service) List(ctx context.Context, userID int64) (SchedulesResponse, error) {
	rows, err := s.repo.Schedules(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's schedules", app.ErrAttr(err), slog.Int64("user_id", userID))

		return SchedulesResponse{}, err
	}

	schedules := make([]Schedule, 0, len(rows))

	for _, row := range rows {
		schedule, err := toSchedule(row)
		if err != nil {
			return SchedulesResponse{}, err
		}

		schedules = append(schedules, schedule)
	}

	return SchedulesResponse{Schedules: schedules}, nil
}

func (s *Service) Create(ctx context.Context, userID int64, req CreateRequest) (Schedule, error) {
	name := strings.TrimSpace(req.Name)
	timeZone := strings.TrimSpace(req.TimeZone)

	if !validName(name) || !app.ValidTimeZone(timeZone) {
		return Schedule{}, &app.Err_InvalidRequest
	}

	weekly, overrides, err := encode(workWeek(), []repo.DateOverride{})
	if err != nil {
		return Schedule{}, err
	}

	now := s.now().UTC()
	schedule := repo.TblSchedule{
		UserID:    userID,
		Name:      name,
		TimeZone:  timeZone,
		Weekly:    weekly,
		Overrides: overrides,
		CreatedAt: now,
		UpdatedAt: now,
	}

	row, err := s.repo.AddSchedule(ctx, schedule, maxSchedules)

	if errors.Is(err, repo.ErrLimit) {
		return Schedule{}, &app.Err_Conflict
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to create the schedule", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Schedule{}, err
	}

	return toSchedule(row)
}

func (s *Service) Update(ctx context.Context, userID, id int64, req UpdateRequest) (Schedule, error) {
	name := strings.TrimSpace(req.Name)
	timeZone := strings.TrimSpace(req.TimeZone)
	weeklyRanges, ok := cleanWeekly(req.Weekly)
	if !ok || !validName(name) || !app.ValidTimeZone(timeZone) {
		return Schedule{}, &app.Err_InvalidRequest
	}

	overrideList, ok := cleanOverrides(req.Overrides)
	if !ok {
		return Schedule{}, &app.Err_InvalidRequest
	}

	current, err := s.repo.Schedule(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return Schedule{}, &app.Err_NotFound
	}

	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to load the schedule to update",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

		return Schedule{}, err
	}

	if current.IsDefault && !req.IsDefault {
		return Schedule{}, &app.Err_Conflict
	}

	weekly, overrides, err := encode(weeklyRanges, overrideList)
	if err != nil {
		return Schedule{}, err
	}

	now := s.now().UTC()
	schedule := repo.TblSchedule{
		ID:        id,
		UserID:    userID,
		Name:      name,
		TimeZone:  timeZone,
		Weekly:    weekly,
		Overrides: overrides,
		UpdatedAt: now,
	}

	row, err := s.repo.UpdateSchedule(ctx, schedule)
	if errors.Is(err, repo.ErrNotFound) {
		return Schedule{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(
			ctx,
			"failed to save the schedule changes",
			app.ErrAttr(err),
			slog.Int64("user_id",
				userID),
			slog.Int64("id", id),
		)

		return Schedule{}, err
	}

	if req.IsDefault && !row.IsDefault {
		if err := s.repo.SetDefaultSchedule(ctx, userID, id, now); err != nil {

			slog.ErrorContext(
				ctx,
				"failed to make the schedule the default",
				app.ErrAttr(err),
				slog.Int64("user_id", userID),
				slog.Int64("id", id),
			)

			return Schedule{}, err
		}

		row.IsDefault = true
	}

	return toSchedule(row)
}

func (s *Service) SetDefault(ctx context.Context, userID, id int64) (SchedulesResponse, error) {
	err := s.repo.SetDefaultSchedule(ctx, userID, id, s.now().UTC())
	if errors.Is(err, repo.ErrNotFound) {
		return SchedulesResponse{}, &app.Err_NotFound
	}

	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to make the schedule the default",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

		return SchedulesResponse{}, err
	}

	return s.List(ctx, userID)
}

func (s *Service) Duplicate(ctx context.Context, userID, id int64) (Schedule, error) {
	src, err := s.repo.Schedule(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return Schedule{}, &app.Err_NotFound
	}

	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to load the schedule to duplicate",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

		return Schedule{}, err
	}

	now := s.now().UTC()
	schedule := repo.TblSchedule{
		UserID:    userID,
		Name:      app.CopyName(src.Name, copyNameSuffix, maxNameRunes),
		TimeZone:  src.TimeZone,
		Weekly:    src.Weekly,
		Overrides: src.Overrides,
		CreatedAt: now,
		UpdatedAt: now,
	}

	row, err := s.repo.AddSchedule(ctx, schedule, maxSchedules)
	if errors.Is(err, repo.ErrLimit) {
		return Schedule{}, &app.Err_Conflict
	}

	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to save the duplicated schedule",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

		return Schedule{}, err
	}

	return toSchedule(row)
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	current, err := s.repo.Schedule(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(
			ctx,
			"failed to load the schedule to delete",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

		return err
	}

	if current.IsDefault {
		return &app.Err_Conflict
	}

	err = s.repo.DeleteSchedule(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_Conflict
	}

	if err != nil {

		slog.ErrorContext(
			ctx,
			"failed to delete the schedule",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
			slog.Int64("id", id),
		)

	}

	return err
}

func validName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= maxNameRunes
}

func cleanRanges(ranges []repo.TimeRange) ([]repo.TimeRange, bool) {
	if len(ranges) > maxRangesPerDay {
		return nil, false
	}

	out := slices.Clone(ranges)
	if out == nil {
		out = []repo.TimeRange{}
	}

	for _, r := range out {
		if r.Start < 0 || r.End > dayMinutes || r.Start >= r.End ||
			r.Start%minuteGranularity != 0 || r.End%minuteGranularity != 0 {
			return nil, false
		}
	}

	slices.SortFunc(out, func(a, b repo.TimeRange) int { return cmp.Compare(a.Start, b.Start) })

	for i := 1; i < len(out); i++ {
		if out[i].Start < out[i-1].End {
			return nil, false
		}
	}

	return out, true
}

func cleanWeekly(weekly [][]repo.TimeRange) ([][]repo.TimeRange, bool) {
	if len(weekly) != daysInWeek {
		return nil, false
	}

	out := make([][]repo.TimeRange, 0, daysInWeek)

	for _, day := range weekly {
		ranges, ok := cleanRanges(day)
		if !ok {
			return nil, false
		}

		out = append(out, ranges)
	}

	return out, true
}

func cleanOverrides(overrides []repo.DateOverride) ([]repo.DateOverride, bool) {
	if len(overrides) > maxOverrides {
		return nil, false
	}

	seen := make(map[string]bool, len(overrides))
	out := make([]repo.DateOverride, 0, len(overrides))

	for _, o := range overrides {
		if _, err := time.Parse(overrideDate, o.Date); err != nil || seen[o.Date] {
			return nil, false
		}

		seen[o.Date] = true
		ranges, ok := cleanRanges(o.Ranges)
		if !ok {
			return nil, false
		}

		out = append(out, repo.DateOverride{Date: o.Date, Ranges: ranges})
	}

	slices.SortFunc(out, func(a, b repo.DateOverride) int { return cmp.Compare(a.Date, b.Date) })
	return out, true
}

func workWeek() [][]repo.TimeRange {
	week := make([][]repo.TimeRange, daysInWeek)
	for d := range week {
		week[d] = []repo.TimeRange{}
		if d >= 1 && d <= 5 {
			week[d] = []repo.TimeRange{{Start: defaultStart, End: defaultEnd}}
		}
	}

	return week
}

func encode(weekly [][]repo.TimeRange, overrides []repo.DateOverride) ([]byte, []byte, error) {
	w, err := json.Marshal(weekly)
	if err != nil {
		return nil, nil, err
	}

	o, err := json.Marshal(overrides)
	if err != nil {
		return nil, nil, err
	}

	return w, o, nil
}

func toSchedule(row repo.TblSchedule) (Schedule, error) {
	var weekly [][]repo.TimeRange

	if err := json.Unmarshal(row.Weekly, &weekly); err != nil {
		return Schedule{}, err
	}

	overrides := []repo.DateOverride{}
	if err := json.Unmarshal(row.Overrides, &overrides); err != nil {
		return Schedule{}, err
	}

	return Schedule{
		ID:        strconv.FormatInt(row.ID, 10),
		Name:      row.Name,
		TimeZone:  row.TimeZone,
		IsDefault: row.IsDefault,
		Weekly:    weekly,
		Overrides: overrides,
	}, nil
}
