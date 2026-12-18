package integrations

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
)

type Client interface {
	AuthURL(string, string) (string, error)
	Exchange(context.Context, string, string) (Grant, error)
	Adopt(context.Context, string) (Grant, error)
}

type MeetingClient interface {
	Client
	Refresh(context.Context, Grant) (Grant, error)
	CreateMeeting(context.Context, string, Meeting) (CreatedMeeting, error)
	DeleteMeeting(context.Context, string, string) error
}

type client struct {
	provider Provider
	oauth    *oauth2.Config
	http     *resty.Client
}

type meetingAPI struct {
	createURL  string
	deleteURL  string
	joinField  string
	createBody func(Meeting) any
}

var meetingAPIs = map[string]meetingAPI{
	providerZoom: {
		createURL: zoomMeetingsURL,
		deleteURL: zoomMeetingURL,
		joinField: "join_url",
		createBody: func(m Meeting) any {
			return map[string]any{"topic": m.Title, "type": zoomMeetingType, "start_time": m.Start.UTC().Format(time.RFC3339), "duration": int(m.End.Sub(m.Start).Minutes()), "agenda": m.Notes}
		},
	},
	providerTeams: {
		createURL: teamsMeetingsURL,
		deleteURL: teamsMeetingsURL + "/",
		joinField: "joinWebUrl",
		createBody: func(m Meeting) any {
			return map[string]any{"subject": m.Title, "startDateTime": m.Start.UTC().Format(time.RFC3339), "endDateTime": m.End.UTC().Format(time.RFC3339)}
		},
	},
}

func New(p Provider) MeetingClient {
	return &client{
		provider: p,
		oauth: &oauth2.Config{
			ClientID:     p.ClientID,
			ClientSecret: p.ClientSecret,
			RedirectURL:  p.RedirectURL,
			Endpoint:     oauth2.Endpoint{AuthURL: p.AuthURL, TokenURL: p.TokenURL, AuthStyle: p.AuthStyle},
			Scopes:       p.Scopes,
		},
		http: httpx.NewClient(requestTimeout),
	}
}

func Providers(zoom, teams, stripe Credentials) map[string]Client {
	out := map[string]Client{}

	if zoom.complete() {
		zoomProvider := Provider{ID: providerZoom, ClientID: zoom.ClientID, ClientSecret: zoom.ClientSecret, RedirectURL: zoom.RedirectURL,
			AuthURL: "https://zoom.us/oauth/authorize", TokenURL: "https://zoom.us/oauth/token", ProfileURL: "https://api.zoom.us/v2/users/me", AuthStyle: oauth2.AuthStyleInHeader}
		out[providerZoom] = New(zoomProvider)
	}

	if teams.complete() {
		teamsProvider := Provider{ID: providerTeams, ClientID: teams.ClientID, ClientSecret: teams.ClientSecret, RedirectURL: teams.RedirectURL,
			AuthURL: "https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize", TokenURL: "https://login.microsoftonline.com/organizations/oauth2/v2.0/token",
			ProfileURL: "https://graph.microsoft.com/v1.0/me", Scopes: []string{"User.Read", "OnlineMeetings.ReadWrite", "offline_access"}, AuthStyle: oauth2.AuthStyleInParams, PKCE: true}
		out[providerTeams] = New(teamsProvider)
	}

	if stripe.complete() {
		stripeProvider := Provider{ID: providerStripe, ClientID: stripe.ClientID, ClientSecret: stripe.ClientSecret, RedirectURL: stripe.RedirectURL,
			AuthURL: "https://connect.stripe.com/oauth/authorize", TokenURL: "https://connect.stripe.com/oauth/token", Scopes: []string{"read_write"}, AuthStyle: oauth2.AuthStyleInParams}
		out[providerStripe] = New(stripeProvider)
	}

	return out
}

func (c Credentials) complete() bool {
	return c.ClientID != "" && c.ClientSecret != "" && c.RedirectURL != ""
}

func (c *client) AuthURL(state, verifier string) (string, error) {
	if c.provider.ClientID == "" || c.provider.ClientSecret == "" || c.provider.RedirectURL == "" {
		return "", errProvider
	}

	if c.provider.PKCE {
		return c.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), nil
	}

	return c.oauth.AuthCodeURL(state), nil
}

func (c *client) Exchange(ctx context.Context, code, verifier string) (Grant, error) {
	token, err := c.exchangeToken(ctx, code, verifier)
	if err != nil || token.AccessToken == "" {
		return Grant{}, errProvider
	}

	if c.provider.ID == providerTeams {
		scope, _ := token.Extra("scope").(string)
		if !strings.Contains(strings.ToLower(scope), teamsMeetingScope) {
			return Grant{}, errProvider
		}
	}

	grant := Grant{AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, Expiry: token.Expiry}

	if c.provider.ID == providerStripe {
		grant.AccountID, _ = token.Extra("stripe_user_id").(string)
		grant.AccountName = grant.AccountID
	} else if err := c.loadProfile(ctx, &grant); err != nil {
		return Grant{}, err
	}

	if !validAccount(grant) {
		return Grant{}, errProvider
	}

	if c.provider.ID != providerStripe && grant.RefreshToken == "" {
		return Grant{}, errProvider
	}

	return grant, nil
}

// Adopt turns a refresh token issued at sign-in into a connection grant. Only Microsoft Teams
// supports it. The token is refreshed with this client first, which proves it was issued to
// the same application and carries the meeting scope.
func (c *client) Adopt(ctx context.Context, refreshToken string) (Grant, error) {
	if c.provider.ID != providerTeams || refreshToken == "" {
		return Grant{}, errProvider
	}

	token, err := httpx.Refresh(ctx, c.http, c.oauth, refreshToken)
	if err != nil || token.AccessToken == "" {
		return Grant{}, errProvider
	}

	scope, _ := token.Extra("scope").(string)
	if !strings.Contains(strings.ToLower(scope), teamsMeetingScope) {
		return Grant{}, errProvider
	}

	grant := Grant{AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, Expiry: token.Expiry}
	if grant.RefreshToken == "" {
		grant.RefreshToken = refreshToken
	}

	if err := c.loadProfile(ctx, &grant); err != nil {
		return Grant{}, err
	}

	if !validAccount(grant) {
		return Grant{}, errProvider
	}

	return grant, nil
}

func validAccount(g Grant) bool {
	return g.AccountID != "" && len(g.AccountID) <= maxAccountIDLen && len(g.AccountName) <= maxAccountNameLen
}

func (c *client) exchangeToken(ctx context.Context, code, verifier string) (*oauth2.Token, error) {
	if !c.provider.PKCE {
		verifier = ""
	}

	return httpx.Exchange(ctx, c.http, c.oauth, code, verifier)
}

func (c *client) loadProfile(ctx context.Context, grant *Grant) error {
	var account accountProfile

	request := httpx.Request{Method: http.MethodGet, URL: c.provider.ProfileURL, Bearer: grant.AccessToken}
	if err := httpx.Do(ctx, c.http, request, &account); err != nil {
		return errProvider
	}

	grant.AccountID = account.ID

	for _, name := range []string{account.Email, account.Mail, account.Principal, account.DisplayName} {
		if name != "" {
			grant.AccountName = name
			break
		}
	}

	return nil
}

func (c *client) Refresh(ctx context.Context, grant Grant) (Grant, error) {
	if grant.RefreshToken == "" {
		return Grant{}, errProvider
	}

	token, err := httpx.Refresh(ctx, c.http, c.oauth, grant.RefreshToken)
	if errors.Is(err, httpx.ErrUnauthorized) {
		return Grant{}, httpx.ErrUnauthorized
	}

	if err != nil || token.AccessToken == "" {
		return Grant{}, errProvider
	}

	grant.AccessToken = token.AccessToken
	grant.Expiry = token.Expiry

	if token.RefreshToken != "" {
		grant.RefreshToken = token.RefreshToken
	}

	return grant, nil
}

func (c *client) CreateMeeting(ctx context.Context, token string, m Meeting) (CreatedMeeting, error) {
	api, ok := meetingAPIs[c.provider.ID]
	if !ok || !m.End.After(m.Start) || strings.TrimSpace(m.Title) == "" {
		return CreatedMeeting{}, errProvider
	}

	var data map[string]any

	if err := c.meetingRequest(ctx, http.MethodPost, api.createURL, token, api.createBody(m), &data); err != nil {
		return CreatedMeeting{}, err
	}

	var id string

	switch v := data["id"].(type) {
	case string:
		id = v
	case float64:
		id = strconv.FormatFloat(v, 'f', -1, 64)
	}

	address, _ := data[api.joinField].(string)
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || id == "" {
		return CreatedMeeting{}, errProvider
	}

	return CreatedMeeting{ID: id, URL: address}, nil
}

func (c *client) DeleteMeeting(ctx context.Context, token, id string) error {
	api, ok := meetingAPIs[c.provider.ID]
	if !ok || id == "" || len(id) > maxMeetingIDLen {
		return errProvider
	}

	return c.meetingRequest(ctx, http.MethodDelete, api.deleteURL+url.PathEscape(id), token, nil, nil)
}

func (c *client) meetingRequest(ctx context.Context, method, endpoint, token string, body any, out any) error {
	request := httpx.Request{Method: method, URL: endpoint, Bearer: token, JSON: body}
	err := httpx.Do(ctx, c.http, request, out)
	status := httpx.Status(err)

	switch {
	case err == nil, method == http.MethodDelete && status == http.StatusNotFound:
		return nil
	case status != 0:
		return fmt.Errorf("%w: HTTP %d", errProvider, status)
	}

	return errProvider
}
