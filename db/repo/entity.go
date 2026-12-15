package repo

import "time"

type TblUser struct {
	ID         int64
	Email      string
	Name       string
	Picture    string
	Handle     string
	Headline   string
	Bio        string
	Location   string
	Website    string
	Socials    []byte
	TimeZone   string
	TimeFormat string
	WeekStart  string
	Onboarded  bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type TblUserIdentity struct {
	ID        int64
	UserID    int64
	Provider  string
	Subject   string
	Email     string
	CreatedAt time.Time
}

type TblEventType struct {
	ID                     int64
	UserID                 int64
	Title                  string
	Slug                   string
	Description            string
	DurationMinutes        int
	Hidden                 bool
	Kind                   string
	TimeZone               string
	Location               string
	LocationURL            string
	LocationAddress        string
	LocationOptions        []byte
	PriceCents             int
	Currency               string
	SeatsPerSlot           int
	SeatsShowAttendees     bool
	SeatsShowAvailability  bool
	Questions              []byte
	DurationOptions        []byte
	MinNoticeMinutes       int
	BufferBeforeMinutes    int
	BufferAfterMinutes     int
	RecurringIntervalWeeks int
	RecurringMax           int
	Addons                 []byte
	DurationPrices         []byte
	CheckoutMethods        []byte
	CheckoutTitle          string
	CheckoutMessage        string
	CheckoutImageURL       string
	DateRules              []byte
	ConfirmationMessage    string
	ConfirmationTitle      string
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type TblSchedule struct {
	ID        int64
	UserID    int64
	Name      string
	TimeZone  string
	IsDefault bool
	Weekly    []byte
	Overrides []byte
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TblBooking struct {
	ID               int64
	UID              string
	Title            string
	EventTypeID      int64
	StartAt          time.Time
	EndAt            time.Time
	Status           string
	AttendeeName     string
	AttendeeEmail    string
	AttendeeTimeZone string
	AttendeePhone    string
	Notes            string
	Answers          []byte
	GuestEmails      []byte
	MeetingURL       string
	LocationOption   []byte
	CancelReason     string
	SeriesUID        string
	SeriesIndex      int
	SeriesTotal      int
	Addons           []byte
	AddonsCents      int
	PassID           int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type TblCalendarConnection struct {
	ID              int64
	UserID          int64
	Provider        string
	AccountSubject  string
	AccountEmail    string
	RefreshTokenEnc []byte
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type TblConnectedCalendar struct {
	ConnectionID   int64
	CalendarID     string
	Name           string
	Color          string
	Primary        bool
	Writable       bool
	CheckConflicts bool
	IsDestination  bool
	Position       int
}

type TblBookingCalendarEvent struct {
	BookingID  int64
	UserID     int64
	Provider   string
	CalendarID string
	EventID    string
	CreatedAt  time.Time
}

type TblTimeOff struct {
	ID        int64
	UserID    int64
	StartDate string
	EndDate   string
	TimeZone  string
	Reason    string
	Note      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TblTimeOffHoliday struct {
	UserID    int64
	Country   string
	Date      string
	Name      string
	TimeZone  string
	CreatedAt time.Time
}

type TblPayment struct {
	ID                int64
	BookingID         int64
	StripeAccountID   string
	CheckoutSessionID string
	CheckoutURL       string
	PaymentIntentID   string
	AmountCents       int
	Currency          string
	Status            string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type IntegrationConnection struct {
	UserID         int64
	Provider       string
	AccountID      string
	AccountName    string
	CredentialsEnc []byte
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type IntegrationMeeting struct {
	BookingID int64
	UserID    int64
	Provider  string
	MeetingID string
}
