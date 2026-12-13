package timeoff

const (
	dateLayout = "2006-01-02"

	maxEntries        = 200
	maxRangeDays      = 366
	maxNoteRunes      = 200
	pastWindowDays    = 366
	futureWindowYears = 3

	maxHolidaysPerCountry = 200
	maxHolidayRows        = 500
	maxHolidayNameRunes   = 100
)

var validReasons = map[string]bool{
	"vacation":       true,
	"travel":         true,
	"sick":           true,
	"public-holiday": true,
	"other":          true,
}
