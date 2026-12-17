package booking

import (
	"context"
	"time"

	"backend/app"
	"backend/db/repo"
)

type Store interface {
	repo.BookingRepository
	repo.PaymentRepository
}

type paymentAccounts interface {
	PaymentAccount(context.Context, int64) (string, error)
}

type calendarSync interface {
	AddBookingEvents(ctx context.Context, bookingID int64, hostUserIDs []int64, ev app.CalendarEvent) (string, error)
	RemoveBookingEvents(ctx context.Context, bookingID int64) error
}

type meetings interface {
	VideoReady(context.Context, int64, string) (bool, error)
	CreateMeeting(context.Context, int64, int64, string, string, string, time.Time, time.Time) (string, error)
	RemoveMeetings(context.Context, int64) error
}

type notifier interface {
	BookingConfirmed(ctx context.Context, uid, meetingURL string)
	BookingCanceledByHost(ctx context.Context, uid string)
	BookingCanceledByGuest(ctx context.Context, uid string)
	SeriesConfirmed(ctx context.Context, uids []string)
	SeriesCanceled(ctx context.Context, uids []string, byHost bool)
}
