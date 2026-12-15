package event_type

const (
	maxTitleRunes   = 100
	maxDescRunes    = 1000
	maxSlugRunes    = 64
	minDuration     = 5
	maxDuration     = 720
	maxDurations    = 6
	maxURLRunes     = 2048
	maxAddressRunes = 200
	maxCopyAttempts = 100

	copyTitleSuffix = " (copy)"
	copySlugSuffix  = "-copy"

	locationZoom     = "zoom"
	locationTeams    = "microsoft-teams"
	locationCustom   = "custom"
	locationInPerson = "in-person"

	maxPriceCents = 99999999
	minSeats      = 2
	maxSeats      = 1000

	defaultMinNoticeMinutes = 0
	maxMinNoticeMinutes     = 43200
	maxBufferMinutes        = 120
	maxRecurringInterval    = 4
	minRecurringSessions    = 2
	maxRecurringSessions    = 26
	maxAddons               = 10
	maxAddonNameRunes       = 60
	maxConfirmationRunes    = 500
	maxOnlyDates            = 366
	dateLayout              = "2006-01-02"
	maxCheckoutTitleRunes   = 100
	maxCheckoutMessageRunes = 500
	maxCheckoutImageRunes   = 2048
	methodCard              = "card"
	methodPromptPay         = "promptpay"
	methodLink              = "link"
	currencyTHB             = "thb"
)

var checkoutMethods = map[string]bool{
	methodCard:      true,
	methodPromptPay: true,
	methodLink:      true,
}

var kinds = map[string]bool{
	"personal": true,
	"template": true,
}

var locations = map[string]bool{
	"google-meet":    true,
	locationZoom:     true,
	locationTeams:    true,
	"phone":          true,
	locationInPerson: true,
	locationCustom:   true,
}
