package repo

import (
	"context"
	"database/sql"
	"log/slog"
)

type beginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

func (r *Repo) Transaction(ctx context.Context, fn func(*Repo) error) (err error) {
	if r.inTx {
		return fn(r)
	}

	b, ok := r.q.(beginner)
	if !ok {
		b = r.pool
	}

	tx, err := b.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			if rerr := tx.Rollback(); rerr != nil {
				slog.Error("transaction rollback after panic failed: " + rerr.Error())
			}

			panic(p)
		}

		if err != nil {
			if rerr := tx.Rollback(); rerr != nil {
				slog.Error("transaction rollback failed: " + rerr.Error())
			}
		}
	}()

	if err = fn(r.with(tx, true)); err != nil {
		return translate(err)
	}

	return tx.Commit()
}
