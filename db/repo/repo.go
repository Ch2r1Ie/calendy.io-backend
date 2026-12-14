package repo

import (
	"context"
	"database/sql"
)

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scanner interface{ Scan(dest ...any) error }

type Repo struct {
	pool *sql.DB
	q    querier
	inTx bool
}

func NewRepo(db *sql.DB) *Repo {
	return &Repo{pool: db, q: db}
}

func (r *Repo) with(q querier, inTx bool) *Repo {
	return &Repo{pool: r.pool, q: q, inTx: inTx}
}

func queryOne[T any](ctx context.Context, q querier, scan func(scanner, *T) error, query string, args ...any) (T, error) {
	var v T

	if err := scan(q.QueryRowContext(ctx, query, args...), &v); err != nil {
		var zero T
		return zero, translate(err)
	}

	return v, nil
}

func queryAll[T any](ctx context.Context, q querier, scan func(scanner, *T) error, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var out []T

	for rows.Next() {
		var v T

		if err := scan(rows, &v); err != nil {
			return nil, err
		}

		out = append(out, v)
	}

	return out, rows.Err()
}

func scanString(s scanner, v *string) error {
	return s.Scan(v)
}
