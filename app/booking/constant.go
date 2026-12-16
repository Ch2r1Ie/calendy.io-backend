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
	syncTimeout     = 45 * time.Second

	locationMeet     = "google-meet"
	locationInPerson = "in-person"
	locationZoom     = "zoom"
	locationTeams    = "microsoft-teams"

	checkoutTTL         = 31 * time.Minute
	refundRetryAfter    = 2 * time.Minute
	refundRetryBatch    = 50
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
