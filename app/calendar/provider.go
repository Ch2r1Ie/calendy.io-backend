package calendar

import (
	"backend/http/calendarapi"
)

type provider struct {
	id         string
	client     calendarapi.Client
	oauth      bool
	failClosed bool
	scopes     func([]string) bool
	appPath    string
	cookie     string
}

var providerSpecs = []provider{
	{id: Google, oauth: true, scopes: hasScopes, appPath: "/apps/google-calendar", cookie: "calendy_calendar_oauth"},
	{id: Outlook, oauth: true, appPath: "/apps/outlook-calendar", cookie: "calendy_outlook_oauth"},
	{id: Apple, failClosed: true, appPath: "/apps/apple-calendar"},
}

func specFor(id string) (provider, bool) {
	for _, p := range providerSpecs {
		if p.id == id {
			return p, true
		}
	}

	return provider{}, false
}

func (p provider) cookiePath() string { return oauthCookiePathPrefix + p.id }

func (s *Service) provider(id string) (provider, bool) {
	for _, p := range s.providers {
		if p.id == id {
			return p, true
		}
	}

	return provider{}, false
}
