package booking

import "time"

const (
	bookingWindow   = 60 * 24 * time.Hour
	maxSpan         = 62 * 24 * time.Hour
	listPageSize    = 50
	maxWebhookBytes = 1 << 20
	rangeLimit      = 500
	maxNameRunes    = 100
	maxPhoneRunes   = 30
	maxGuests       = 10
	maxNotesRunes   = 1000
	maxReasonRunes  = 500
	uidBytes        = 16
	maxUIDRunes     = 64
	maxHandleRunes  = 40
	maxSlugRunes    = 64
	dateLayout      = "2006-01-02"
	defaultDayStart = 9 * 60
	defaultDayEnd   = 17 * 60
	syncTimeout     = 45 * time.Second
	identityBytes   = 8
	defaultJoinName = "Guest"
	joinEarly       = 15 * time.Minute
	joinLate        = time.Hour
	joinTokenTTL    = 4 * time.Hour

	locationMeet     = "google-meet"
	locationInPerson = "in-person"
	locationZoom     = "zoom"
	locationTeams    = "microsoft-teams"
	locationLiveKit  = "livekit"

	checkoutTTL         = 31 * time.Minute
	paymentTTL          = 33 * time.Minute
	maxPaymentTextRunes = 200
	reasonUnpaid        = "Payment not completed"
	paymentPending      = "pending"
	paymentPaid         = "paid"
	paymentRefundDue    = "refund-due"
	paymentRefunded     = "refunded"
	paymentExpired      = "expired"
)

var listTabs = map[string]bool{
	"upcoming":    true,
	"unconfirmed": true,
	"past":        true,
	"canceled":    true,
}
