package app

import "time"

type CalendarEvent struct {
	Title         string
	Description   string
	Location      string
	Start         time.Time
	End           time.Time
	TimeZone      string
	AttendeeName  string
	AttendeeEmail string
	Meet          bool
}
