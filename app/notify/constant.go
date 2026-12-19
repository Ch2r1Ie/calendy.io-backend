package notify

import "time"

const (
	sendTimeout     = 90 * time.Second
	sendConcurrency = 4

	icsMethodRequest = "REQUEST"
	icsMethodCancel  = "CANCEL"
	icsTimeLayout    = "20060102T150405Z"
	icsUIDDomain     = "@calendy"
	icsProdID        = "-//calendy.io//Bookings//EN"

	sequenceBooked   = 0
	sequenceCanceled = 1

	dateLayout = "Monday, 2 January 2006"
	timeLayout = "15:04"

	defaultZone = "UTC"
	productName = "calendy.io"
)

var retryBackoff = []time.Duration{time.Second, 3 * time.Second}

var locationLabels = map[string]string{
	"google-meet":     "Google Meet",
	"zoom":            "Zoom",
	"microsoft-teams": "Microsoft Teams",
	"livekit":         "Calendy Meet",
	"phone":           "Phone call",
}

var linkedLabels = []string{"Google Meet", "Zoom", "Microsoft Teams", "Calendy Meet"}
