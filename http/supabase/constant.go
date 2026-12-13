package supabase

import "time"

const (
	authPath          = "/auth/v1"
	jwksPath          = authPath + "/.well-known/jwks.json"
	adminUsersPath    = authPath + "/admin/users/"
	audience          = "authenticated"
	roleAuthenticated = "authenticated"
	factorVerified    = "verified"
	maxTokenBytes     = 8192
	httpTimeout       = 10 * time.Second
)
