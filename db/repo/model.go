package repo

import "time"

type Identity struct {
	Provider      string
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Picture       string
}

type BookingView struct {
	Booking             TblBooking
	LinkSlug            string
	Location            string
	LocationAddress     string
	LocationURL         string
	HostHandle          string
	ConfirmationTitle   string
	ConfirmationMessage string
}

type BookingHost struct {
	BookingID int64
	UserID    int64
	Name      string
	Email     string
	TimeZone  string
}

type MeetingLocation struct {
	Type    string `json:"type"`
	URL     string `json:"url,omitempty"`
	Address string `json:"address,omitempty"`
}

type Busy struct {
	UserID      int64
	StartAt     time.Time
	EndAt       time.Time
	EventTypeID int64
}

type BookingQuery struct {
	Tab        string
	Now        time.Time
	From       time.Time
	To         time.Time
	AfterStart *time.Time
	AfterID    int64
	Limit      int
	Descending bool
}

type BookingGuard func(busy []Busy) error

type SeriesGuard func(i int, busy []Busy) error

type Buffer struct {
	Before, After time.Duration
}

type InsightsScope struct {
	UserID int64
}

type InsightsTotals struct {
	Bookings       int
	Completed      int
	Canceled       int
	AverageMinutes float64
}

type InsightsBucket struct {
	Date      string
	Bookings  int
	Completed int
	Canceled  int
}

type InsightsLink struct {
	Title    string
	LinkSlug string
	Bookings int
}

type InsightsGuest struct {
	Name     string
	Email    string
	Bookings int
}

func (v BookingView) JoinURL() string {
	if v.Booking.MeetingURL != "" {
		return v.Booking.MeetingURL
	}

	return v.LocationURL
}

type TimeRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type DateOverride struct {
	Date   string      `json:"date"`
	Ranges []TimeRange `json:"ranges"`
}
