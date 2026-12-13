package insights

import "time"

const (
	unitDay   = "day"
	unitWeek  = "week"
	unitMonth = "month"

	maxSpan      = 366 * 24 * time.Hour
	daySpanLimit = 31 * 24 * time.Hour
	weekSpanMax  = 183 * 24 * time.Hour
	topLimit     = 10
	dateLayout   = "2006-01-02"
)
