package calendar_api

import (
	"errors"
	"fmt"

	"backend/http/httpx"
)

var (
	ErrRejected     = errors.New("calendar: code rejected")
	ErrUnauthorized = errors.New("calendar: access revoked or expired")
	ErrNotFound     = errors.New("calendar: not found")
)

func ExchangeError(provider string, err error) error {
	if errors.Is(err, httpx.ErrRejected) {
		return ErrRejected
	}

	return fmt.Errorf("%s: token exchange: %w", provider, err)
}

func RefreshError(provider string, err error) error {
	if errors.Is(err, httpx.ErrUnauthorized) {
		return ErrUnauthorized
	}

	return fmt.Errorf("%s: refresh: %w", provider, err)
}
