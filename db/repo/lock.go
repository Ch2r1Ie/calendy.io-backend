package repo

import (
	"context"
	"database/sql"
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
			_ = tx.Rollback()
			panic(p)
		}

		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = fn(r.with(tx, true)); err != nil {
		return translate(err)
	}

	return tx.Commit()
}
