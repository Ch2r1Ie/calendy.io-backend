package google_calendar

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"backend/http/calendar_api"
	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
)

type client struct {
	oauth    *oauth2.Config
	http     *resty.Client
	clientID string
	now      func() time.Time
}

func New(clientID, clientSecret, redirectURL string, now func() time.Time) calendar_api.Client {
	return &client{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint: oauth2.Endpoint{
				AuthURL:   authURL,
				TokenURL:  tokenURL,
				AuthStyle: oauth2.AuthStyleInParams,
			},
			Scopes: scopes,
		},
		http:     httpx.NewClient(requestTimeout),
		clientID: clientID,
		now:      now,
	}
}

func (c *client) AuthURL(state, codeVerifier string) string {
	return c.oauth.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.ApprovalForce,
		oauth2.SetAuthURLParam("include_granted_scopes", "true"),
		oauth2.S256ChallengeOption(codeVerifier),
	)
}

func (c *client) Exchange(ctx context.Context, code, codeVerifier string) (calendar_api.Grant, error) {
	token, err := httpx.Exchange(ctx, c.http, c.oauth, code, codeVerifier)
	if err != nil {
		return calendar_api.Grant{}, calendar_api.ExchangeError("google calendar", err)
	}

	if token.RefreshToken == "" {
		return calendar_api.Grant{}, calendar_api.ErrRejected
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	claims, ok := c.idTokenClaims(rawIDToken)
	if !ok {
		return calendar_api.Grant{}, calendar_api.ErrRejected
	}

	scope, _ := token.Extra("scope").(string)
	return calendar_api.Grant{
		RefreshToken: token.RefreshToken,
		AccessToken:  token.AccessToken,
		Expiry:       token.Expiry,
		Subject:      claims.Subject,
		Email:        claims.Email,
		Scopes:       strings.Fields(scope),
	}, nil
}

func (c *client) Refresh(ctx context.Context, refreshToken string) (calendar_api.Token, error) {
	token, err := httpx.Refresh(ctx, c.http, c.oauth, refreshToken)
	if err != nil {
		return calendar_api.Token{}, calendar_api.RefreshError("google calendar", err)
	}

	return calendar_api.Token{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		Expiry:       token.Expiry,
	}, nil
}

// Identify returns the Google account behind an access token, so a token that came from
// signing in can be saved as a calendar connection.
func (c *client) Identify(ctx context.Context, accessToken string) (string, string, error) {
	var info struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
	}

	request := httpx.Request{Method: http.MethodGet, URL: userInfoURL, Bearer: accessToken}
	if err := httpx.Do(ctx, c.http, request, &info); err != nil {
		if errors.Is(err, httpx.ErrUnauthorized) {
			return "", "", calendar_api.ErrUnauthorized
		}

		return "", "", fmt.Errorf("google calendar: identify: %w", err)
	}

	if info.Sub == "" || info.Email == "" {
		return "", "", calendar_api.ErrRejected
	}

	return info.Sub, info.Email, nil
}

func (c *client) Revoke(ctx context.Context, token string) error {
	request := httpx.Request{Method: http.MethodPost, URL: revokeURL, Form: url.Values{"token": {token}}}
	err := httpx.Do(ctx, c.http, request, nil)
	if err == nil || httpx.Status(err) == http.StatusBadRequest {
		return nil
	}

	if status := httpx.Status(err); status != 0 {
		return fmt.Errorf("google calendar: revoke failed: HTTP %d", status)
	}

	return fmt.Errorf("google calendar: revoke: %w", err)
}

func (c *client) Calendars(ctx context.Context, accessToken string) ([]calendar_api.Calendar, error) {
	out := make([]calendar_api.Calendar, 0)
	pageToken := ""
	complete := false

	for range calendarListPages {
		q := url.Values{"maxResults": {calendarListMax}}

		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}

		var page calendarListResponse

		if err := c.do(ctx, http.MethodGet, calendarListPath+"?"+q.Encode(), accessToken, nil, &page); err != nil {
			return nil, err
		}

		for _, item := range page.Items {
			if item.Deleted || item.ID == "" {
				continue
			}

			name := item.SummaryOverride
			if name == "" {
				name = item.Summary
			}

			out = append(out, calendar_api.Calendar{
				ID:       item.ID,
				Name:     name,
				Color:    item.BackgroundColor,
				Primary:  item.Primary,
				Writable: item.AccessRole == accessRoleOwner || item.AccessRole == accessRoleWriter,
			})
		}

		if page.NextPageToken == "" {
			complete = true

			break
		}

		pageToken = page.NextPageToken
	}

	if !complete {
		return nil, errors.New("google calendar: too many calendar list pages")
	}

	return out, nil
}

func (c *client) FreeBusy(ctx context.Context, accessToken string, calendarIDs []string, from, to time.Time) ([]calendar_api.Interval, error) {
	out := make([]calendar_api.Interval, 0)

	for start := 0; start < len(calendarIDs); start += maxFreeBusyItems {
		ids := calendarIDs[start:min(start+maxFreeBusyItems, len(calendarIDs))]
		body := freeBusyRequest{
			TimeMin: from.UTC().Format(time.RFC3339),
			TimeMax: to.UTC().Format(time.RFC3339),
			Items:   make([]freeBusyItem, 0, len(ids)),
		}

		for _, id := range ids {
			body.Items = append(body.Items, freeBusyItem{ID: id})
		}

		var result freeBusyResponse

		if err := c.do(ctx, http.MethodPost, freeBusyPath, accessToken, body, &result); err != nil {
			return nil, err
		}

		for _, cal := range result.Calendars {
			if len(cal.Errors) > 0 {
				return nil, fmt.Errorf("google calendar: free/busy unavailable for a calendar: %s", cal.Errors[0].Reason)
			}

			for _, b := range cal.Busy {
				if b.End.After(b.Start) {
					out = append(out, calendar_api.Interval{Start: b.Start.UTC(), End: b.End.UTC()})
				}
			}
		}
	}

	return out, nil
}

func (c *client) InsertEvent(ctx context.Context, accessToken, calendarID string, ev calendar_api.Event) (calendar_api.Created, error) {
	body := eventBody{
		Summary:      ev.Title,
		Description:  ev.Description,
		Location:     ev.Location,
		Start:        eventTime{DateTime: ev.Start.UTC().Format(time.RFC3339), TimeZone: ev.TimeZone},
		End:          eventTime{DateTime: ev.End.UTC().Format(time.RFC3339), TimeZone: ev.TimeZone},
		Transparency: "opaque",
	}

	if ev.AttendeeEmail != "" {
		body.Attendees = []eventAttendee{{Email: ev.AttendeeEmail, DisplayName: ev.AttendeeName}}
	}

	path := eventsPath(calendarID) + "?sendUpdates=" + sendUpdatesNone

	if ev.MeetRequestID != "" {
		body.Conference = &conference{CreateRequest: conferenceRequest{RequestID: ev.MeetRequestID, Solution: conferenceSolution{Type: meetSolution}}}
		path += "&conferenceDataVersion=1"
	}

	var result eventResponse

	if err := c.do(ctx, http.MethodPost, path, accessToken, body, &result); err != nil {
		return calendar_api.Created{}, err
	}

	if result.ID == "" {
		return calendar_api.Created{}, errors.New("google calendar: insert event: no id")
	}

	created := calendar_api.Created{ID: result.ID, MeetURL: meetURL(result)}
	if ev.MeetRequestID == "" || created.MeetURL != "" {
		return created, nil
	}

	for i := 0; i < 5 && result.Conference.CreateRequest.Status.Code != "failure"; i++ {
		timer := time.NewTimer(time.Second)

		select {
		case <-ctx.Done():
			timer.Stop()
			return created, nil
		case <-timer.C:
		}

		var updated eventResponse

		if err := c.do(ctx, http.MethodGet, eventsPath(calendarID)+"/"+url.PathEscape(created.ID), accessToken, nil, &updated); err != nil {
			return created, nil
		}

		result = updated
		created.MeetURL = meetURL(result)
		if created.MeetURL != "" {
			break
		}
	}

	return created, nil
}

func meetURL(result eventResponse) string {
	if strings.HasPrefix(result.HangoutLink, "https://meet.google.com/") {
		return result.HangoutLink
	}

	for _, entry := range result.Conference.EntryPoints {
		if entry.Type == "video" && strings.HasPrefix(entry.URI, "https://meet.google.com/") {
			return entry.URI
		}
	}

	return ""
}

func (c *client) DeleteEvent(ctx context.Context, accessToken, calendarID, eventID string) error {
	path := eventsPath(calendarID) + "/" + url.PathEscape(eventID) + "?sendUpdates=" + sendUpdatesNone
	return c.do(ctx, http.MethodDelete, path, accessToken, nil, nil)
}

func (c *client) do(ctx context.Context, method, path, accessToken string, body, result any) error {
	request := httpx.Request{Method: method, URL: apiURL + path, Bearer: accessToken, JSON: body}
	err := httpx.Do(ctx, c.http, request, result)
	switch status := httpx.Status(err); {
	case err == nil:
		return nil
	case status == http.StatusUnauthorized:
		return calendar_api.ErrUnauthorized
	case status == http.StatusNotFound || status == http.StatusGone:
		return calendar_api.ErrNotFound
	case status != 0:
		return fmt.Errorf("google calendar: %s %s failed: HTTP %d", method, operation(path), status)
	}

	return fmt.Errorf("google calendar: %s %s: %w", method, operation(path), err)
}

func (c *client) idTokenClaims(raw string) (idTokenClaims, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return idTokenClaims{}, false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return idTokenClaims{}, false
	}

	var claims idTokenClaims

	if err := json.Unmarshal(payload, &claims); err != nil {
		return idTokenClaims{}, false
	}

	if claims.Issuer != googleIssuer && claims.Issuer != googleIssuerNoHTTP {
		return idTokenClaims{}, false
	}

	if claims.Audience != c.clientID || claims.Subject == "" || claims.Email == "" {
		return idTokenClaims{}, false
	}

	if c.now().Unix() >= claims.Expiry {
		return idTokenClaims{}, false
	}

	return claims, true
}

func eventsPath(calendarID string) string {
	return "/calendars/" + url.PathEscape(calendarID) + "/events"
}

func operation(path string) string {
	switch {
	case strings.HasPrefix(path, calendarListPath):
		return "calendarList"
	case strings.HasPrefix(path, freeBusyPath):
		return "freeBusy"
	default:
		return "events"
	}
}
