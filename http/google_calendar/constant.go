package google_calendar

import "time"

const (
	authURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL    = "https://oauth2.googleapis.com/token"
	revokeURL   = "https://oauth2.googleapis.com/revoke"
	apiURL      = "https://www.googleapis.com/calendar/v3"
	userInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"

	calendarListPath = "/users/me/calendarList"
	freeBusyPath     = "/freeBusy"

	requestTimeout     = 10 * time.Second
	calendarListPages  = 10
	calendarListMax    = "250"
	maxFreeBusyItems   = 50
	sendUpdatesNone    = "none"
	meetSolution       = "hangoutsMeet"
	accessRoleOwner    = "owner"
	accessRoleWriter   = "writer"
	googleIssuer       = "https://accounts.google.com"
	googleIssuerNoHTTP = "accounts.google.com"
)

const (
	scopeOpenID       = "openid"
	scopeEmail        = "email"
	scopeCalendarList = "https://www.googleapis.com/auth/calendar.calendarlist.readonly"
	scopeFreeBusy     = "https://www.googleapis.com/auth/calendar.freebusy"
	scopeEvents       = "https://www.googleapis.com/auth/calendar.events"
)

var scopes = []string{scopeOpenID, scopeEmail, scopeCalendarList, scopeFreeBusy, scopeEvents}

var RequiredScopes = []string{scopeCalendarList, scopeFreeBusy, scopeEvents}
