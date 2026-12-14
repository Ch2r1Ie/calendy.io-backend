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
)

var minPriceCents = map[string]int{
	"usd": 50,
	"eur": 50,
	"gbp": 30,
	"thb": 1000,
	"sgd": 50,
	"aud": 50,
	"cad": 50,
	"jpy": 50,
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
