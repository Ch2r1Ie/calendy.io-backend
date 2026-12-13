package apple_calendar

import "time"

const (
	rootURL      = "https://caldav.icloud.com/"
	caldavHost   = "caldav.icloud.com"
	caldavSuffix = "-caldav.icloud.com"
	httpsPort    = "443"

	requestTimeout = 15 * time.Second
	maxRedirects   = 5
	accessTTL      = 30 * time.Minute

	calendarColor = "#5556d9"
	statusOK      = " 200 "
	xmlContent    = "application/xml; charset=utf-8"
	icsContent    = "text/calendar; charset=utf-8"
	icsTime       = "20060102T150405Z"
	icsProdID     = "-//calendy.io//Bookings//EN"
	icsUIDDomain  = "@calendy"
	icsExtension  = ".ics"

	maxDurationUnits = 100000
	maxDuration      = 366 * 24 * time.Hour

	principalQuery = `<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:current-user-principal/></d:prop></d:propfind>`
	homeQuery      = `<?xml version="1.0"?><d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><c:calendar-home-set/></d:prop></d:propfind>`
	calendarsQuery = `<?xml version="1.0"?><d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><d:displayname/><d:resourcetype/><d:current-user-privilege-set/></d:prop></d:propfind>`
	freeBusyQuery  = `<?xml version="1.0"?><c:free-busy-query xmlns:c="urn:ietf:params:xml:ns:caldav"><c:time-range start="%s" end="%s"/></c:free-busy-query>`
)
