package microsoft_calendar

type graphMe struct {
	ID        string `json:"id"`
	Mail      string `json:"mail"`
	Principal string `json:"userPrincipalName"`
}

type graphCreated struct {
	ID string `json:"id"`
}

type calendarsPage struct {
	Value []graphCalendar `json:"value"`
	Next  string          `json:"@odata.nextLink"`
}

type graphCalendar struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	CanEdit bool   `json:"canEdit"`
	Default bool   `json:"isDefaultCalendar"`
	Color   string `json:"hexColor"`
}

type eventsPage struct {
	Value []graphEvent `json:"value"`
	Next  string       `json:"@odata.nextLink"`
}

type graphEvent struct {
	Start    graphDateTime `json:"start"`
	End      graphDateTime `json:"end"`
	ShowAs   string        `json:"showAs"`
	Canceled bool          `json:"isCancelled"`
}

type graphDateTime struct {
	DateTime string `json:"dateTime"`
}
