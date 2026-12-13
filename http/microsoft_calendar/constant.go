package microsoft_calendar

import "time"

const (
	authURL  = "https://login.microsoftonline.com/common/oauth2/v2.0/authorize"
	tokenURL = "https://login.microsoftonline.com/common/oauth2/v2.0/token"
	graphURL = "https://graph.microsoft.com/v1.0"

	requestTimeout    = 10 * time.Second
	calendarListTop   = "100"
	calendarListPages = 20
	eventPages        = 20
	eventsTop         = "100"
	preferUTC         = `outlook.timezone="UTC"`
	scopeCalendars    = "calendars.readwrite"
	graphLocalTime    = "2006-01-02T15:04:05"
	graphParseTime    = "2006-01-02T15:04:05.999999999"
)

var scopes = []string{"User.Read", "Calendars.ReadWrite", "offline_access"}
