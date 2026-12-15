package notify

import (
	"time"

	"backend/db/repo"
)

type person struct {
	name  string
	email string
	zone  string
	phone string
}

type notice struct {
	uid             string
	title           string
	start           time.Time
	end             time.Time
	notes           string
	answers         []repo.Answer
	guests          []string
	reason          string
	where           string
	guest           person
	hosts           []person
	manageURL       string
	hostBookingsURL string
	series          []notice
}

type icsEvent struct {
	method   string
	sequence int
	stamp    time.Time
	url      string
}
