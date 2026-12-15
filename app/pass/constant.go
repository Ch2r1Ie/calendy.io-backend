package pass

import "time"

const (
	maxOffers       = 50
	maxLinks        = 50
	maxCredits      = 1000
	maxValidDays    = 3650
	maxPriceCents   = 99999999
	maxNameRunes    = 100
	maxDescRunes    = 500
	maxEmailRunes   = 254
	checkoutTTL     = 31 * time.Minute
	codeLength      = 12
	codeAlphabet    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	maxPassSessions = 200
)
