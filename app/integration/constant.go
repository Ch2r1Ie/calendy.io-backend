package integration

import "time"

const (
	stateTTL       = 10 * time.Minute
	requestTimeout = 15 * time.Second
	cookieName     = "calendy_integration_oauth"
	cookiePath     = "/api/integration"

	providerZoom    = "zoom"
	providerTeams   = "microsoft-teams"
	providerStripe  = "stripe"
	providerLiveKit = "livekit"

	statusConnected = "connected"
	statusReconnect = "reconnect"
)

var supportedProviders = []string{
	providerZoom,
	providerTeams,
	providerStripe,
}

func isMeetingProvider(provider string) bool {
	return provider == providerZoom || provider == providerTeams
}
