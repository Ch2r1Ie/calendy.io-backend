package middleware

import (
	"time"

	"backend/http/supabase"
)

const (
	xUserID     = "x-user-id"
	xSubject    = "x-auth-subject"
	xMFAPending = "x-mfa-pending"
	xClaims     = "x-auth-claims"

	identityProvider = "supabase"
	bearerPrefix     = "Bearer "
	factorCacheTTL   = time.Minute
	authCallTimeout  = 10 * time.Second
	maxFactorEntries = 10000
	aal2             = "aal2"
)

func UserID(c interface{ Get(string) any }) int64 {
	id, _ := c.Get(xUserID).(int64)
	return id
}

func Subject(c interface{ Get(string) any }) string {
	sub, _ := c.Get(xSubject).(string)
	return sub
}

func MFAPending(c interface{ Get(string) any }) bool {
	pending, _ := c.Get(xMFAPending).(bool)
	return pending
}

func MFAVerified(c interface{ Get(string) any }) bool {
	claims, _ := c.Get(xClaims).(supabase.Claims)
	return claims.AAL == aal2
}
