package event_type

import "backend/db/repo"

type EventType struct {
	ID                  string                 `json:"id"`
	Title               string                 `json:"title"`
	Slug                string                 `json:"slug"`
	Description         string                 `json:"description"`
	DurationMinutes     int                    `json:"durationMinutes"`
	DurationOptions     []int                  `json:"durationOptions"`
	Hidden              bool                   `json:"hidden"`
	Kind                string                 `json:"kind"`
	TimeZone            string                 `json:"timeZone"`
	Location            string                 `json:"location"`
	LocationURL         string                 `json:"locationUrl"`
	LocationAddress     string                 `json:"locationAddress"`
	LocationOptions     []repo.MeetingLocation `json:"locationOptions"`
	Payment             *Payment               `json:"payment"`
	Seats               *Seats                 `json:"seats"`
	Questions           []repo.Question        `json:"questions"`
	MinNoticeMinutes    int                    `json:"minNoticeMinutes"`
	BufferBeforeMinutes int                    `json:"bufferBeforeMinutes"`
	BufferAfterMinutes  int                    `json:"bufferAfterMinutes"`
	Recurring           *Recurring             `json:"recurring"`
	Addons              []repo.Addon           `json:"addons"`
	Dates               repo.DateRules         `json:"dates"`
	ConfirmationMessage string                 `json:"confirmationMessage"`
	ConfirmationTitle   string                 `json:"confirmationTitle"`
}

type Payment struct {
	PriceCents     int         `json:"priceCents"`
	Currency       string      `json:"currency"`
	DurationPrices map[int]int `json:"durationPrices,omitempty"`
	Checkout       *Checkout   `json:"checkout,omitempty"`
}

type Checkout struct {
	Methods  []string `json:"methods"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	ImageURL string   `json:"imageUrl"`
}

type Recurring struct {
	IntervalWeeks  int `json:"intervalWeeks"`
	MaxOccurrences int `json:"maxOccurrences"`
}

type Seats struct {
	PerSlot          int  `json:"perSlot"`
	ShowAttendees    bool `json:"showAttendees"`
	ShowAvailability bool `json:"showAvailability"`
}

type EventTypesResponse struct {
	EventTypes []EventType `json:"eventTypes"`
}

type CreateRequest struct {
	Title               string                 `json:"title"`
	Slug                string                 `json:"slug"`
	Description         string                 `json:"description"`
	DurationMinutes     int                    `json:"durationMinutes"`
	DurationOptions     []int                  `json:"durationOptions"`
	Kind                string                 `json:"kind"`
	TimeZone            string                 `json:"timeZone"`
	Location            string                 `json:"location"`
	LocationURL         string                 `json:"locationUrl"`
	LocationAddress     string                 `json:"locationAddress"`
	LocationOptions     []repo.MeetingLocation `json:"locationOptions"`
	Payment             *Payment               `json:"payment"`
	Seats               *Seats                 `json:"seats"`
	Questions           []repo.Question        `json:"questions"`
	MinNoticeMinutes    *int                   `json:"minNoticeMinutes"`
	BufferBeforeMinutes *int                   `json:"bufferBeforeMinutes"`
	BufferAfterMinutes  *int                   `json:"bufferAfterMinutes"`
	Recurring           *Recurring             `json:"recurring"`
	Addons              []repo.Addon           `json:"addons"`
	Dates               *repo.DateRules        `json:"dates"`
	ConfirmationMessage string                 `json:"confirmationMessage"`
	ConfirmationTitle   string                 `json:"confirmationTitle"`
}

type UpdateRequest CreateRequest

type HiddenRequest struct {
	Hidden *bool `json:"hidden"`
}

type CheckoutImage struct {
	URL string `json:"url"`
}
