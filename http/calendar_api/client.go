package calendar_api

import (
	"context"
	"time"
)

type Client interface {
	AuthURL(state, codeVerifier string) string
	Exchange(ctx context.Context, code, codeVerifier string) (Grant, error)
	Refresh(ctx context.Context, refreshToken string) (Token, error)
	Identify(ctx context.Context, accessToken string) (subject, email string, err error)
	Revoke(ctx context.Context, token string) error
	Calendars(ctx context.Context, accessToken string) ([]Calendar, error)
	FreeBusy(ctx context.Context, accessToken string, calendarIDs []string, from, to time.Time) ([]Interval, error)
	InsertEvent(ctx context.Context, accessToken, calendarID string, ev Event) (Created, error)
	DeleteEvent(ctx context.Context, accessToken, calendarID, eventID string) error
}
