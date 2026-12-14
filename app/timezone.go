package app

import (
	"time"
	"unicode/utf8"
)

func LoadTimeZone(tz string) (*time.Location, bool) {
	if tz == "" || tz == "Local" || utf8.RuneCountInString(tz) > maxTimeZoneRunes {
		return nil, false
	}

	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, false
	}

	return loc, true
}

func ValidTimeZone(tz string) bool {
	_, ok := LoadTimeZone(tz)
	return ok
}
