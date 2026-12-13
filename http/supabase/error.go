package supabase

import "errors"

var (
	ErrInvalidToken = errors.New("supabase: invalid access token")
	ErrNotFound     = errors.New("supabase: user not found")
)
