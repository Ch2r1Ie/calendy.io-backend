package user

import (
	"regexp"
	"time"
)

const (
	maxNameRunes     = 100
	maxHeadlineRunes = 100
	maxBioRunes      = 500
	maxLocationRunes = 100
	maxURLRunes      = 200
	maxSocials       = 8

	accountDeleteTimeout = 10 * time.Second

	defaultTimeZone = "UTC"

	timeFormat12h = "12h"
	timeFormat24h = "24h"

	weekStartSunday = "sunday"
	weekStartMonday = "monday"
)

var handlePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

var timeFormats = map[string]bool{timeFormat12h: true, timeFormat24h: true}

var weekStarts = map[string]bool{weekStartSunday: true, weekStartMonday: true}

var socialHosts = map[string][]string{
	"linkedin":  {"linkedin.com"},
	"x":         {"x.com", "twitter.com"},
	"instagram": {"instagram.com"},
	"github":    {"github.com"},
	"youtube":   {"youtube.com"},
	"tiktok":    {"tiktok.com"},
	"facebook":  {"facebook.com"},
	"threads":   {"threads.com", "threads.net"},
	"bluesky":   {"bsky.app"},
	"dribbble":  {"dribbble.com"},
	"behance":   {"behance.net"},
	"medium":    {"medium.com"},
	"fastwork":  {"fastwork.co", "fastwork.com"},
}
