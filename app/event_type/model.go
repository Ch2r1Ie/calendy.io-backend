package event_type

import "backend/db/repo"

type EventType struct {
	ID              string                 `json:"id"`
	Title           string                 `json:"title"`
	Slug            string                 `json:"slug"`
	Description     string                 `json:"description"`
	DurationMinutes int                    `json:"durationMinutes"`
	DurationOptions []int                  `json:"durationOptions"`
	Hidden          bool                   `json:"hidden"`
	Kind            string                 `json:"kind"`
	TimeZone        string                 `json:"timeZone"`
	Location        string                 `json:"location"`
	LocationURL     string                 `json:"locationUrl"`
	LocationAddress string                 `json:"locationAddress"`
	LocationOptions []repo.MeetingLocation `json:"locationOptions"`
	Payment         *Payment               `json:"payment"`
	Seats           *Seats                 `json:"seats"`
	Questions       []repo.Question        `json:"questions"`
}

type Payment struct {
	PriceCents int    `json:"priceCents"`
	Currency   string `json:"currency"`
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
	Title           string                 `json:"title"`
	Slug            string                 `json:"slug"`
	Description     string                 `json:"description"`
	DurationMinutes int                    `json:"durationMinutes"`
	DurationOptions []int                  `json:"durationOptions"`
	Kind            string                 `json:"kind"`
	TimeZone        string                 `json:"timeZone"`
	Location        string                 `json:"location"`
	LocationURL     string                 `json:"locationUrl"`
	LocationAddress string                 `json:"locationAddress"`
	LocationOptions []repo.MeetingLocation `json:"locationOptions"`
	Payment         *Payment               `json:"payment"`
	Seats           *Seats                 `json:"seats"`
	Questions       []repo.Question        `json:"questions"`
}

type UpdateRequest CreateRequest

type HiddenRequest struct {
	Hidden *bool `json:"hidden"`
}
