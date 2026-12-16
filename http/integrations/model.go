package integrations

import (
	"time"

	"golang.org/x/oauth2"
)

type Provider struct {
	ID           string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	AuthURL      string
	TokenURL     string
	Scopes       []string
	ProfileURL   string
	AuthStyle    oauth2.AuthStyle
	PKCE         bool
}

type Credentials struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type Grant struct {
	AccountID    string    `json:"accountId"`
	AccountName  string    `json:"accountName"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	Expiry       time.Time `json:"expiry"`
}

type Meeting struct {
	Title string
	Start time.Time
	End   time.Time
	Notes string
}

type CreatedMeeting struct {
	ID  string
	URL string
}

type accountProfile struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	Mail        string `json:"mail"`
	Principal   string `json:"userPrincipalName"`
	DisplayName string `json:"displayName"`
}
