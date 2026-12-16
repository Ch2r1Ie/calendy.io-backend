package repo

import (
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound          = errors.New("repo: not found")
	ErrDuplicate         = errors.New("repo: duplicate entry")
	ErrLimit             = errors.New("repo: limit reached")
	ErrInUse             = errors.New("repo: still referenced")
	ErrStripeConnected   = errors.New("repo: Stripe account is connected")
	ErrUnsettledPayments = errors.New("repo: payments are not settled")

	ErrEmailNotVerified = errors.New("repo: email not verified")
	ErrSlotTaken        = errors.New("repo: slot taken")
	ErrTimeOffOverlap   = errors.New("repo: time off overlaps another entry")
	ErrTimeOffLimit     = errors.New("repo: time off limit reached")
)

func translate(err error) error {
	var pgErr *pgconn.PgError

	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation:
		return ErrDuplicate
	case errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation:
		return ErrInUse
	default:
		return err
	}
}

func affectedOne(res sql.Result, err error) error {
	if err != nil {
		return translate(err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}
