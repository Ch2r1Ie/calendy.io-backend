package repo

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"
)

type TimeOffRepository interface {
	TimeOffs(ctx context.Context, userID int64) ([]TblTimeOff, error)
	AddTimeOff(ctx context.Context, t TblTimeOff, maxEntries int) (TblTimeOff, error)
	UpdateTimeOff(ctx context.Context, t TblTimeOff) (TblTimeOff, error)
	DeleteTimeOff(ctx context.Context, userID, id int64) error
	TimeOffHolidays(ctx context.Context, userID int64) ([]TblTimeOffHoliday, error)
	TimeOffHolidayCountry(ctx context.Context, userID int64) (string, error)
	ReplaceTimeOffHolidays(ctx context.Context, userID int64, country string, holidays []TblTimeOffHoliday, pick bool, maxRows int, now time.Time) error
	TimeOffSpans(ctx context.Context, userIDs []int64, from, to time.Time) ([]Busy, error)
}

var _ TimeOffRepository = (*Repo)(nil)

const (
	timeOffDate           = "2006-01-02"
	timeOffColumns        = "id, user_id, to_char(start_date, 'YYYY-MM-DD'), to_char(end_date, 'YYYY-MM-DD'), time_zone, reason, note, created_at, updated_at"
	timeOffHolidayColumns = "user_id, country, to_char(holiday_date, 'YYYY-MM-DD'), name, time_zone, created_at"
)

func (r *Repo) TimeOffs(ctx context.Context, userID int64) ([]TblTimeOff, error) {
	return queryAll(ctx, r.q, scanTimeOff,
		"SELECT "+timeOffColumns+" FROM time_off WHERE user_id = $1 ORDER BY start_date, id",
		userID,
	)
}

func (r *Repo) AddTimeOff(ctx context.Context, t TblTimeOff, maxEntries int) (TblTimeOff, error) {
	var out TblTimeOff
	err := r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.lockUser(ctx, t.UserID); err != nil {
			return err
		}

		var count int

		if err := tx.q.QueryRowContext(ctx, "SELECT count(*) FROM time_off WHERE user_id = $1", t.UserID).Scan(&count); err != nil {
			return err
		}

		if count >= maxEntries {
			return ErrTimeOffLimit
		}

		if err := tx.checkTimeOffOverlap(ctx, t, 0); err != nil {
			return err
		}

		var err error
		out, err = queryOne(ctx, tx.q, scanTimeOff,
			"INSERT INTO time_off (user_id, start_date, end_date, time_zone, reason, note, created_at, updated_at) VALUES ($1, $2::date, $3::date, $4, $5, $6, $7, $8) RETURNING "+timeOffColumns,
			t.UserID, t.StartDate, t.EndDate, t.TimeZone, t.Reason, t.Note, t.CreatedAt, t.UpdatedAt,
		)

		return err
	})

	if err != nil {
		return TblTimeOff{}, translate(err)
	}

	return out, nil
}

func (r *Repo) UpdateTimeOff(ctx context.Context, t TblTimeOff) (TblTimeOff, error) {
	var out TblTimeOff
	err := r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.lockUser(ctx, t.UserID); err != nil {
			return err
		}

		var exists bool
		if err := tx.q.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM time_off WHERE id = $1 AND user_id = $2)",
			t.ID, t.UserID,
		).Scan(&exists); err != nil {
			return err
		}

		if !exists {
			return ErrNotFound
		}

		if err := tx.checkTimeOffOverlap(ctx, t, t.ID); err != nil {
			return err
		}

		var err error
		out, err = queryOne(ctx, tx.q, scanTimeOff,
			"UPDATE time_off SET start_date = $1::date, end_date = $2::date, time_zone = $3, reason = $4, note = $5, updated_at = $6 WHERE id = $7 AND user_id = $8 RETURNING "+timeOffColumns,
			t.StartDate, t.EndDate, t.TimeZone, t.Reason, t.Note, t.UpdatedAt, t.ID, t.UserID,
		)

		return err
	})

	if err != nil {
		return TblTimeOff{}, translate(err)
	}

	return out, nil
}

func (r *Repo) DeleteTimeOff(ctx context.Context, userID, id int64) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM time_off WHERE id = $1 AND user_id = $2",
		id, userID,
	))
}

func (r *Repo) TimeOffHolidays(ctx context.Context, userID int64) ([]TblTimeOffHoliday, error) {
	return queryAll(ctx, r.q, scanTimeOffHoliday,
		"SELECT "+timeOffHolidayColumns+" FROM time_off_holidays WHERE user_id = $1 ORDER BY holiday_date, country, name",
		userID,
	)
}

func (r *Repo) TimeOffHolidayCountry(ctx context.Context, userID int64) (string, error) {
	return queryOne(ctx, r.q, scanString,
		"SELECT holiday_country FROM time_off_settings WHERE user_id = $1",
		userID,
	)
}

func (r *Repo) ReplaceTimeOffHolidays(ctx context.Context, userID int64, country string, holidays []TblTimeOffHoliday, pick bool, maxRows int, now time.Time) error {
	err := r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.lockUser(ctx, userID); err != nil {
			return err
		}

		if _, err := tx.q.ExecContext(ctx,
			"DELETE FROM time_off_holidays WHERE user_id = $1 AND country = $2",
			userID, country,
		); err != nil {
			return err
		}

		for _, h := range holidays {
			if _, err := tx.q.ExecContext(ctx,
				"INSERT INTO time_off_holidays (user_id, country, holiday_date, name, time_zone, created_at) VALUES ($1, $2, $3::date, $4, $5, $6)",
				userID, country, h.Date, h.Name, h.TimeZone, now,
			); err != nil {
				return err
			}
		}

		var count int

		if err := tx.q.QueryRowContext(ctx, "SELECT count(*) FROM time_off_holidays WHERE user_id = $1", userID).Scan(&count); err != nil {
			return err
		}

		if count > maxRows {
			return ErrTimeOffLimit
		}

		if !pick {
			return nil
		}

		_, err := tx.q.ExecContext(ctx,
			"INSERT INTO time_off_settings (user_id, holiday_country, updated_at) VALUES ($1, $2, $3) ON CONFLICT (user_id) DO UPDATE SET holiday_country = EXCLUDED.holiday_country, updated_at = EXCLUDED.updated_at",
			userID, country, now,
		)
		return err
	})
	return translate(err)
}

func (r *Repo) TimeOffSpans(ctx context.Context, userIDs []int64, from, to time.Time) ([]Busy, error) {
	if len(userIDs) == 0 || !to.After(from) {
		return []Busy{}, nil
	}

	fromDate := from.UTC().AddDate(0, 0, -2).Format(timeOffDate)
	toDate := to.UTC().AddDate(0, 0, 2).Format(timeOffDate)

	rows, err := r.q.QueryContext(ctx,
		`SELECT user_id, to_char(start_date, 'YYYY-MM-DD'), to_char(end_date, 'YYYY-MM-DD'), time_zone
		   FROM time_off
		  WHERE user_id = ANY($1) AND start_date <= $3::date AND end_date >= $2::date
		 UNION ALL
		 SELECT user_id, to_char(holiday_date, 'YYYY-MM-DD'), to_char(holiday_date, 'YYYY-MM-DD'), time_zone
		   FROM time_off_holidays
		  WHERE user_id = ANY($1) AND holiday_date BETWEEN $2::date AND $3::date`,
		userIDs, fromDate, toDate,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	out := []Busy{}
	zones := map[string]*time.Location{}

	for rows.Next() {
		var (
			userID     int64
			start, end string
			zone       string
		)

		if err := rows.Scan(&userID, &start, &end, &zone); err != nil {
			return nil, err
		}

		loc, ok := zones[zone]
		if !ok {
			loc, err = time.LoadLocation(zone)
			if err != nil {
				slog.ErrorContext(ctx, "unknown time off time zone, using UTC", slog.String("error", err.Error()), slog.String("time_zone", zone))

				loc = time.UTC
			}

			zones[zone] = loc
		}

		startAt, err := localMidnight(start, 0, loc)
		if err != nil {
			return nil, err
		}

		endAt, err := localMidnight(end, 1, loc)
		if err != nil {
			return nil, err
		}

		if startAt.Before(to) && endAt.After(from) {
			out = append(out, Busy{UserID: userID, StartAt: startAt, EndAt: endAt})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	slices.SortFunc(out, func(a, b Busy) int {
		return cmp.Or(cmp.Compare(a.UserID, b.UserID), a.StartAt.Compare(b.StartAt), a.EndAt.Compare(b.EndAt))
	})
	return out, nil
}

func localMidnight(date string, addDays int, loc *time.Location) (time.Time, error) {
	d, err := time.Parse(timeOffDate, date)
	if err != nil {
		return time.Time{}, err
	}

	return time.Date(d.Year(), d.Month(), d.Day()+addDays, 0, 0, 0, 0, loc).UTC(), nil
}

func (r *Repo) checkTimeOffOverlap(ctx context.Context, t TblTimeOff, ignoreID int64) error {
	var overlap bool
	if err := r.q.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM time_off WHERE user_id = $1 AND id <> $2 AND start_date <= $4::date AND end_date >= $3::date)",
		t.UserID, ignoreID, t.StartDate, t.EndDate,
	).Scan(&overlap); err != nil {
		return err
	}

	if overlap {
		return ErrTimeOffOverlap
	}

	return nil
}

func scanTimeOff(s scanner, t *TblTimeOff) error {
	return s.Scan(&t.ID, &t.UserID, &t.StartDate, &t.EndDate, &t.TimeZone, &t.Reason, &t.Note, &t.CreatedAt, &t.UpdatedAt)
}

func scanTimeOffHoliday(s scanner, h *TblTimeOffHoliday) error {
	return s.Scan(&h.UserID, &h.Country, &h.Date, &h.Name, &h.TimeZone, &h.CreatedAt)
}
