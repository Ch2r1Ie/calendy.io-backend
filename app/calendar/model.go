package calendar

type CalendarsResponse struct {
	Available   []string     `json:"available"`
	Connections []Connection `json:"connections"`
}

type Connection struct {
	Provider  string     `json:"provider"`
	Account   string     `json:"account"`
	Status    string     `json:"status"`
	Calendars []Calendar `json:"calendars"`
}

type Calendar struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	Primary        bool   `json:"primary"`
	Writable       bool   `json:"writable"`
	CheckConflicts bool   `json:"checkConflicts"`
	IsDestination  bool   `json:"isDestination"`
}

type SaveCalendarsRequest struct {
	Calendars   []CalendarSetting `json:"calendars"`
	Destination string            `json:"destination"`
}

type CalendarSetting struct {
	ID             string `json:"id"`
	CheckConflicts bool   `json:"checkConflicts"`
}

type EventRef struct {
	Provider   string
	CalendarID string
	EventID    string
	MeetURL    string
}

type AdoptRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type AdoptResponse struct {
	Connected bool `json:"connected"`
}

type StartRequest struct {
	ReturnTo string `json:"returnTo"`
}

type StartResponse struct {
	URL string `json:"url"`
}

type CallbackRequest struct {
	Code          string
	State         string
	ProviderError string
	OAuthCookie   string
}

type oauthState struct {
	UserID   int64  `json:"userId"`
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	ReturnTo string `json:"returnTo"`
}

type BusyBlocksRequest struct {
	From string `query:"from"`
	To   string `query:"to"`
}

type BusyBlock struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	Calendar string `json:"calendar"`
	Color    string `json:"color"`
	Provider string `json:"provider"`
}

type BusyBlocksResponse struct {
	Blocks     []BusyBlock `json:"blocks"`
	Incomplete bool        `json:"incomplete"`
}
