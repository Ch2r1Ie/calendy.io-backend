package calendar_api

import "time"

type Grant struct {
	RefreshToken string
	AccessToken  string
	Expiry       time.Time
	Subject      string
	Email        string
	Scopes       []string
}

type Token struct {
	AccessToken  string
	RefreshToken string
	Expiry       time.Time
}

type Calendar struct {
	ID       string
	Name     string
	Color    string
	Primary  bool
	Writable bool
}

type Interval struct {
	Start time.Time
	End   time.Time
}

type Event struct {
	Title         string
	Description   string
	Location      string
	Start         time.Time
	End           time.Time
	TimeZone      string
	AttendeeName  string
	AttendeeEmail string
	MeetRequestID string
}

type Created struct {
	ID      string
	MeetURL string
}
