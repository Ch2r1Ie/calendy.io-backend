package calendar

import (
	"time"

	"backend/db/repo"
)

const (
	Google  = repo.CalendarProviderGoogle
	Outlook = "outlook"
	Apple   = "apple"
)

const (
	oauthStateTTL   = 10 * time.Minute
	oauthTokenBytes = 32

	frontendConnectedPath = "/apps/connected"
	oauthCookiePathPrefix = "/api/calendar/"

	maxCalendars       = 250
	maxCalendarIDBytes = 1024
	maxNameRunes       = 255
	maxColorBytes      = 32
	maxEmailBytes      = 254
	maxPasswordBytes   = 256
	maxSubjectBytes    = 255
	maxEventIDBytes    = 1024
	defaultColor       = "#4285F4"

	accessTokenMargin   = time.Minute
	providerCallTimeout = 10 * time.Second
	appleConnectTimeout = 25 * time.Second
	busyCallTimeout     = 8 * time.Second
	revokeTimeout       = 5 * time.Second
	busyCacheTTL        = 60 * time.Second
	busyBucket          = time.Hour
	busyChunk           = 30 * 24 * time.Hour
	busyMaxRange        = 366 * 24 * time.Hour
	busyWorkers         = 8
	busyCacheMax        = 2000
	blocksMaxRange      = 62 * 24 * time.Hour

	maxEventTitleRunes       = 200
	maxEventDescriptionRunes = 4000
	maxEventLocationRunes    = 500
	maxEventNameRunes        = 100
	meetRequestBytes         = 16
	meetURLPrefix            = "https://meet.google.com/"
)

const (
	callbackErrDenied      = "denied"
	callbackErrScope       = "scope"
	callbackErrState       = "state"
	callbackErrUnavailable = "unavailable"
	callbackErrFailed      = "failed"
)
