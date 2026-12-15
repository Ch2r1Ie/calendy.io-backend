package supabase

import (
	"encoding/json"
	"time"
)

type Claims struct {
	Subject string
	Name    string
	Picture string
	AAL     string
	MFAAt   *time.Time
}

type amr struct {
	Method    string `json:"method"`
	Timestamp int64  `json:"timestamp"`
}

type userMetadata struct {
	FullName  string `json:"full_name"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	Picture   string `json:"picture"`
}

type rawClaims struct {
	Issuer      string          `json:"iss"`
	Subject     string          `json:"sub"`
	Audience    json.RawMessage `json:"aud"`
	Expiry      int64           `json:"exp"`
	Role        string          `json:"role"`
	AAL         string          `json:"aal"`
	AMR         []amr           `json:"amr"`
	IsAnonymous bool            `json:"is_anonymous"`
	Metadata    userMetadata    `json:"user_metadata"`
}

type adminUser struct {
	Factors          []factor   `json:"factors"`
	Email            string     `json:"email"`
	EmailConfirmedAt *time.Time `json:"email_confirmed_at"`
}

type factor struct {
	Status string `json:"status"`
}
