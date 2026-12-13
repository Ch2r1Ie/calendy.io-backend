package httpx

import (
	"errors"
	"fmt"
)

var (
	ErrRejected     = errors.New("oauth: grant rejected")
	ErrUnauthorized = errors.New("oauth: access revoked or expired")
)

type StatusError struct {
	Status int
	Body   []byte
}

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Status) }
