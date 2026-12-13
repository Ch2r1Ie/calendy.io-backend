package integrations

import "time"

const (
	providerZoom   = "zoom"
	providerTeams  = "microsoft-teams"
	providerStripe = "stripe"

	requestTimeout = 12 * time.Second

	zoomMeetingsURL  = "https://api.zoom.us/v2/users/me/meetings"
	zoomMeetingURL   = "https://api.zoom.us/v2/meetings/"
	teamsMeetingsURL = "https://graph.microsoft.com/v1.0/me/onlineMeetings"

	teamsMeetingScope = "onlinemeetings.readwrite"
	zoomMeetingType   = 2

	maxAccountIDLen   = 255
	maxAccountNameLen = 254
	maxMeetingIDLen   = 1024
)
