package insights

import "time"

type Request struct {
	From     string `query:"from"`
	To       string `query:"to"`
	TimeZone string `query:"timeZone"`
}

type Totals struct {
	Bookings       int `json:"bookings"`
	Completed      int `json:"completed"`
	Upcoming       int `json:"upcoming"`
	Canceled       int `json:"canceled"`
	AverageMinutes int `json:"averageMinutes"`
}

type Bucket struct {
	Date      string `json:"date"`
	Bookings  int    `json:"bookings"`
	Completed int    `json:"completed"`
	Canceled  int    `json:"canceled"`
}

type Link struct {
	Title    string `json:"title"`
	LinkSlug string `json:"linkSlug"`
	Bookings int    `json:"bookings"`
}

type Guest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Bookings int    `json:"bookings"`
}

type Response struct {
	From         time.Time `json:"from"`
	To           time.Time `json:"to"`
	Unit         string    `json:"unit"`
	TimeZone     string    `json:"timeZone"`
	Totals       Totals    `json:"totals"`
	Previous     Totals    `json:"previous"`
	Trend        []Bucket  `json:"trend"`
	PopularLinks []Link    `json:"popularLinks"`
	TopGuests    []Guest   `json:"topGuests"`
}
