package awsses

import "errors"

var (
	errNotConfigured = errors.New("email: sender not configured")
	errSendFailed    = errors.New("email: send failed")
	ErrRejected      = errors.New("email: request rejected")
)
