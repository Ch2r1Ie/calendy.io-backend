package repo

import (
	"context"
	"time"
)

type ScheduleRepository interface {
	Schedules(ctx context.Context, userID int64) ([]TblSchedule, error)
	Schedule(ctx context.Context, userID, id int64) (TblSchedule, error)
	AddSchedule(ctx context.Context, s TblSchedule, limit int) (TblSchedule, error)
	UpdateSchedule(ctx context.Context, s TblSchedule) (TblSchedule, error)
	SetDefaultSchedule(ctx context.Context, userID, id int64, now time.Time) error
	DeleteSchedule(ctx context.Context, userID, id int64) error
	DefaultSchedules(ctx context.Context, userIDs []int64) ([]TblSchedule, error)
}

var _ ScheduleRepository = (*Repo)(nil)

const scheduleColumns = "id, user_id, name, time_zone, is_default, weekly, overrides, created_at, updated_at"

func (r *Repo) Schedules(ctx context.Context, userID int64) ([]TblSchedule, error) {
	return queryAll(ctx, r.q, scanSchedule,
		"SELECT "+scheduleColumns+" FROM schedules WHERE user_id = $1 ORDER BY created_at, id",
		userID,
	)
}

func (r *Repo) Schedule(ctx context.Context, userID, id int64) (TblSchedule, error) {
	return queryOne(ctx, r.q, scanSchedule,
		"SELECT "+scheduleColumns+" FROM schedules WHERE id = $1 AND user_id = $2",
		id, userID,
	)
}

func (r *Repo) AddSchedule(ctx context.Context, s TblSchedule, limit int) (TblSchedule, error) {
	err := r.Transaction(ctx, func(tx *Repo) error {
		if err := tx.lockUser(ctx, s.UserID); err != nil {
			return err
		}

		var count int
		var hasDefault bool
		if err := tx.q.QueryRowContext(ctx,
			"SELECT count(*), COALESCE(bool_or(is_default), false) FROM schedules WHERE user_id = $1",
			s.UserID,
		).Scan(&count, &hasDefault); err != nil {
			return err
		}

		if count >= limit {
			return ErrLimit
		}

		s.IsDefault = !hasDefault
		return tx.q.QueryRowContext(ctx,
			"INSERT INTO schedules (user_id, name, time_zone, is_default, weekly, overrides, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id",
			s.UserID, s.Name, s.TimeZone, s.IsDefault, s.Weekly, s.Overrides, s.CreatedAt, s.UpdatedAt,
		).Scan(&s.ID)
	})

	if err != nil {
		return TblSchedule{}, translate(err)
	}

	return s, nil
}

func (r *Repo) UpdateSchedule(ctx context.Context, s TblSchedule) (TblSchedule, error) {
	return queryOne(ctx, r.q, scanSchedule,
		"UPDATE schedules SET name = $1, time_zone = $2, weekly = $3, overrides = $4, updated_at = $5 WHERE id = $6 AND user_id = $7 RETURNING "+scheduleColumns,
		s.Name, s.TimeZone, s.Weekly, s.Overrides, s.UpdatedAt, s.ID, s.UserID,
	)
}

func (r *Repo) SetDefaultSchedule(ctx context.Context, userID, id int64, now time.Time) error {
	return r.Transaction(ctx, func(tx *Repo) error {
		if _, err := tx.Schedule(ctx, userID, id); err != nil {
			return err
		}

		if _, err := tx.q.ExecContext(ctx,
			"UPDATE schedules SET is_default = false, updated_at = $1 WHERE user_id = $2 AND is_default AND id <> $3",
			now, userID, id,
		); err != nil {
			return err
		}

		return affectedOne(tx.q.ExecContext(ctx,
			"UPDATE schedules SET is_default = true, updated_at = $1 WHERE id = $2 AND user_id = $3",
			now, id, userID,
		))
	})
}

func (r *Repo) DeleteSchedule(ctx context.Context, userID, id int64) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM schedules WHERE id = $1 AND user_id = $2 AND NOT is_default",
		id, userID,
	))
}

func (r *Repo) DefaultSchedules(ctx context.Context, userIDs []int64) ([]TblSchedule, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	return queryAll(ctx, r.q, scanSchedule,
		"SELECT "+scheduleColumns+" FROM schedules WHERE user_id = ANY($1) AND is_default",
		userIDs,
	)
}

func scanSchedule(s scanner, out *TblSchedule) error {
	return s.Scan(&out.ID, &out.UserID, &out.Name, &out.TimeZone, &out.IsDefault, &out.Weekly, &out.Overrides, &out.CreatedAt, &out.UpdatedAt)
}
