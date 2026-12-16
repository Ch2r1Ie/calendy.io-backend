package google_calendar

import "time"

type idTokenClaims struct {
	Issuer   string `json:"iss"`
	Audience string `json:"aud"`
	Subject  string `json:"sub"`
	Email    string `json:"email"`
	Expiry   int64  `json:"exp"`
}

type calendarListResponse struct {
	Items         []calendarListEntry `json:"items"`
	NextPageToken string              `json:"nextPageToken"`
}

type calendarListEntry struct {
	ID              string `json:"id"`
	Summary         string `json:"summary"`
	SummaryOverride string `json:"summaryOverride"`
	BackgroundColor string `json:"backgroundColor"`
	Primary         bool   `json:"primary"`
	AccessRole      string `json:"accessRole"`
	Deleted         bool   `json:"deleted"`
}

type freeBusyRequest struct {
	TimeMin string         `json:"timeMin"`
	TimeMax string         `json:"timeMax"`
	Items   []freeBusyItem `json:"items"`
}

type freeBusyItem struct {
	ID string `json:"id"`
}

type freeBusyResponse struct {
	Calendars map[string]freeBusyCalendar `json:"calendars"`
}

type freeBusyCalendar struct {
	Busy   []freeBusyPeriod `json:"busy"`
	Errors []struct {
		Reason string `json:"reason"`
	} `json:"errors"`
}

type freeBusyPeriod struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type eventBody struct {
	Summary      string          `json:"summary"`
	Description  string          `json:"description,omitempty"`
	Location     string          `json:"location,omitempty"`
	Start        eventTime       `json:"start"`
	End          eventTime       `json:"end"`
	Attendees    []eventAttendee `json:"attendees,omitempty"`
	Transparency string          `json:"transparency"`
	GuestsCanSee bool            `json:"guestsCanSeeOtherGuests"`
	Conference   *conference     `json:"conferenceData,omitempty"`
}

type conference struct {
	CreateRequest conferenceRequest `json:"createRequest"`
}

type conferenceRequest struct {
	RequestID string             `json:"requestId"`
	Solution  conferenceSolution `json:"conferenceSolutionKey"`
}

type conferenceSolution struct {
	Type string `json:"type"`
}

type eventTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone,omitempty"`
}

type eventAttendee struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
}

type eventResponse struct {
	ID          string           `json:"id"`
	HangoutLink string           `json:"hangoutLink"`
	Conference  conferenceResult `json:"conferenceData"`
}

type conferenceResult struct {
	CreateRequest conferenceResultRequest `json:"createRequest"`
	EntryPoints   []entryPoint            `json:"entryPoints"`
}

type conferenceResultRequest struct {
	Status conferenceStatus `json:"status"`
}

type conferenceStatus struct {
	Code string `json:"statusCode"`
}

type entryPoint struct {
	Type string `json:"entryPointType"`
	URI  string `json:"uri"`
}
