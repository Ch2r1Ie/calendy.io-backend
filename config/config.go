package config

import (
	"encoding/base64"
	"fmt"
	"log"
	"net/url"
	"sync"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Server        Server
	AccessControl AccessControl
	Database      Database
	Header        Header
	RateLimit     RateLimit
	Google        Google
	Supabase      Supabase
	Email         Email
	Auth          Auth
	Calendar      Calendar
	Integrations  Integrations
	LiveKit       LiveKit
}

type Server struct {
	Port           string `env:"PORT,notEmpty"`
	ClientIPHeader string `env:"CLIENT_IP_HEADER" envDefault:"CF-Connecting-IP"`
}

type AccessControl struct {
	AllowOrigin []string `env:"ACCESS_CONTROL_ALLOW_ORIGIN,notEmpty" envSeparator:","`
}

type Database struct {
	URL string `env:"DATABASE_URL,notEmpty"`
}

type Header struct {
	RefIDHeaderKey string `env:"REF_ID_HEADER_KEY" envDefault:"X-Ref-Id"`
}

type RateLimit struct {
	RPS       float64       `env:"RATE_LIMIT_RPS" envDefault:"20"`
	Burst     int           `env:"RATE_LIMIT_BURST" envDefault:"40"`
	ExpiresIn time.Duration `env:"RATE_LIMIT_EXPIRES_IN" envDefault:"3m"`
}

type Google struct {
	ClientID     string `env:"GOOGLE_CLIENT_ID"`
	ClientSecret string `env:"GOOGLE_CLIENT_SECRET"`
}

type Supabase struct {
	URL            string `env:"SUPABASE_URL,notEmpty"`
	ServiceRoleKey string `env:"SUPABASE_SERVICE_ROLE_KEY,notEmpty"`
}

type Email struct {
	From      string `env:"EMAIL_FROM"`
	AWSRegion string `env:"AWS_REGION"`
	SendLocal bool   `env:"EMAIL_SEND_IN_LOCAL" envDefault:"false"`

	AWSAccessKeyID     string `env:"AWS_ACCESS_KEY_ID"`
	AWSSecretAccessKey string `env:"AWS_SECRET_ACCESS_KEY"`
}

type Auth struct {
	FrontendURL  string        `env:"FRONTEND_URL,notEmpty"`
	CookieSecure bool          `env:"COOKIE_SECURE" envDefault:"true"`
	StepUpWindow time.Duration `env:"STEP_UP_WINDOW" envDefault:"10m"`
	StateKey     Key           `env:"AUTH_STATE_KEY,notEmpty"`
}

type Calendar struct {
	GoogleRedirectURL   string `env:"GOOGLE_CALENDAR_REDIRECT_URL"`
	OutlookClientID     string `env:"MS_GRAPH_CLIENT_ID"`
	OutlookClientSecret string `env:"MS_GRAPH_CLIENT_SECRET"`
	OutlookRedirectURL  string `env:"OUTLOOK_CALENDAR_REDIRECT_URL"`
	TokenKey            Key    `env:"CALENDAR_TOKEN_KEY"`
	GoogleEnabled       bool
}

type LiveKit struct {
	URL       string `env:"LIVEKIT_URL"`
	APIKey    string `env:"LIVEKIT_API_KEY"`
	APISecret string `env:"LIVEKIT_API_SECRET"`
}

func (l LiveKit) validate() error {
	if l.URL == "" || l.APIKey == "" || l.APISecret == "" {
		return fmt.Errorf("config: LIVEKIT_URL, LIVEKIT_API_KEY and LIVEKIT_API_SECRET are required")
	}

	if u, err := url.Parse(l.URL); err != nil || (u.Scheme != "wss" && u.Scheme != "ws") || u.Host == "" {
		return fmt.Errorf("config: LIVEKIT_URL must be a ws:// or wss:// address")
	}

	return nil
}

type Integrations struct {
	ZoomClientID      string `env:"ZOOM_CLIENT_ID"`
	ZoomClientSecret  string `env:"ZOOM_CLIENT_SECRET"`
	ZoomRedirectURL   string `env:"ZOOM_REDIRECT_URL"`
	TeamsRedirectURL  string `env:"TEAMS_REDIRECT_URL"`
	StripeClientID    string `env:"STRIPE_CLIENT_ID"`
	StripeSecretKey   string `env:"STRIPE_SECRET_KEY"`
	StripeRedirectURL string `env:"STRIPE_REDIRECT_URL"`
	StripeWebhookKey  string `env:"STRIPE_WEBHOOK_SECRET"`
	StripeAPIVersion  string `env:"STRIPE_API_VERSION"`
}

const keyBytes = 32

type Key []byte

func (k *Key) UnmarshalText(text []byte) error {
	b, err := base64.StdEncoding.DecodeString(string(text))
	if err != nil {
		return fmt.Errorf("config: key is not base64: %w", err)
	}

	if len(b) != keyBytes {
		return fmt.Errorf("config: key must be %d bytes, got %d", keyBytes, len(b))
	}

	*k = b
	return nil
}

var (
	once   sync.Once
	config Config
)

func C() Config {
	once.Do(func() {
		var err error
		config, err = parseEnv[Config](env.Options{})
		if err != nil {
			log.Fatal(err)
		}

		if err := config.LiveKit.validate(); err != nil {
			log.Fatal(err)
		}

		config.Calendar.GoogleEnabled = config.Google.ClientID != "" &&
			config.Google.ClientSecret != "" &&
			config.Calendar.GoogleRedirectURL != "" &&
			len(config.Calendar.TokenKey) == keyBytes
	})

	return config
}
