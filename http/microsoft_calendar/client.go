package microsoft_calendar

import (
	"context"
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
	oauth *oauth2.Config
	http  *resty.Client
}

func New(id, secret, redirect string) calendar_api.Client {
	return &client{
		oauth: &oauth2.Config{
			ClientID:     id,
			ClientSecret: secret,
			RedirectURL:  redirect,
			Endpoint:     oauth2.Endpoint{AuthURL: authURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
			Scopes:       scopes,
		},
		http: httpx.NewClient(requestTimeout),
	}
}

func (c *client) AuthURL(state, verifier string) string {
	return c.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

func (c *client) Exchange(ctx context.Context, code, verifier string) (calendar_api.Grant, error) {
	tok, err := httpx.Exchange(ctx, c.http, c.oauth, code, verifier)
	if err != nil {
		return calendar_api.Grant{}, calendar_api.ExchangeError("microsoft calendar", err)
	}

	if tok.RefreshToken == "" {
		return calendar_api.Grant{}, calendar_api.ErrRejected
	}

	subject, email, err := c.Identify(ctx, tok.AccessToken)
	if err != nil {
		return calendar_api.Grant{}, err
	}

	granted, _ := tok.Extra("scope").(string)
	if !strings.Contains(strings.ToLower(granted), scopeCalendars) {
		return calendar_api.Grant{}, calendar_api.ErrRejected
	}

	return calendar_api.Grant{Subject: subject, Email: email, AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, Expiry: tok.Expiry, Scopes: scopes}, nil
}

// Identify returns the Microsoft account behind an access token, so a token that came from
// signing in can be saved as a calendar connection.
func (c *client) Identify(ctx context.Context, accessToken string) (string, string, error) {
	var me graphMe

	if err := c.do(ctx, http.MethodGet, graphURL+"/me?$select=id,mail,userPrincipalName", accessToken, nil, &me); err != nil {
		return "", "", err
	}

	if me.Mail == "" {
		me.Mail = me.Principal
	}

	if me.ID == "" || me.Mail == "" {
		return "", "", calendar_api.ErrRejected
	}

	return me.ID, me.Mail, nil
}

func (c *client) Refresh(ctx context.Context, refresh string) (calendar_api.Token, error) {
	tok, err := httpx.Refresh(ctx, c.http, c.oauth, refresh)
	if err != nil {
		return calendar_api.Token{}, calendar_api.RefreshError("microsoft calendar", err)
	}

	return calendar_api.Token{AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, Expiry: tok.Expiry}, nil
}

func (c *client) Revoke(context.Context, string) error { return nil }

func (c *client) do(ctx context.Context, method, endpoint, token string, body any, out any) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("microsoft calendar: invalid URL")
	}

	base, err := url.Parse(graphURL)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || !strings.HasPrefix(u.Path, base.Path+"/") {
		return errors.New("microsoft calendar: invalid API endpoint")
	}

	request := httpx.Request{Method: method, URL: endpoint, Bearer: token, JSON: body, Header: map[string]string{"Prefer": preferUTC}}
	err = httpx.Do(ctx, c.http, request, out)
	switch status := httpx.Status(err); {
	case err == nil:
		return nil
	case status == http.StatusUnauthorized:
		return calendar_api.ErrUnauthorized
	case status == http.StatusNotFound:
		return calendar_api.ErrNotFound
	case status != 0:
		return fmt.Errorf("microsoft calendar: HTTP %d", status)
	}

	return fmt.Errorf("microsoft calendar: %w", err)
}

func (c *client) Calendars(ctx context.Context, token string) ([]calendar_api.Calendar, error) {
	endpoint := graphURL + "/me/calendars?$select=id,name,canEdit,isDefaultCalendar,hexColor&$top=" + calendarListTop
	out := []calendar_api.Calendar{}

	for page := 0; endpoint != "" && page < calendarListPages; page++ {
		var result calendarsPage

		if err := c.do(ctx, http.MethodGet, endpoint, token, nil, &result); err != nil {
			return nil, err
		}

		for _, v := range result.Value {
			out = append(out, calendar_api.Calendar{ID: v.ID, Name: v.Name, Color: v.Color, Primary: v.Default, Writable: v.CanEdit})
		}

		endpoint = result.Next
	}

	if endpoint != "" {
		return nil, errors.New("microsoft calendar: too many pages")
	}

	return out, nil
}

func (c *client) FreeBusy(ctx context.Context, token string, ids []string, from, to time.Time) ([]calendar_api.Interval, error) {
	out := []calendar_api.Interval{}

	for _, id := range ids {
		params := url.Values{"startDateTime": {from.UTC().Format(time.RFC3339)}, "endDateTime": {to.UTC().Format(time.RFC3339)}, "$select": {"start,end,showAs,isCancelled"}, "$top": {eventsTop}}
		endpoint := graphURL + "/me/calendars/" + url.PathEscape(id) + "/calendarView?" + params.Encode()
		for page := 0; endpoint != "" && page < eventPages; page++ {
			var result eventsPage

			if err := c.do(ctx, http.MethodGet, endpoint, token, nil, &result); err != nil {
				return nil, err
			}

			for _, v := range result.Value {
				if v.Canceled || v.ShowAs == "free" {
					continue
				}

				start, errStart := graphTime(v.Start.DateTime)
				end, errEnd := graphTime(v.End.DateTime)
				if errStart != nil || errEnd != nil {
					return nil, errors.New("microsoft calendar: invalid event time")
				}

				if end.After(start) {
					out = append(out, calendar_api.Interval{Start: start, End: end})
				}
			}

			endpoint = result.Next
		}

		if endpoint != "" {
			return nil, errors.New("microsoft calendar: too many event pages")
		}
	}

	return out, nil
}

func graphTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}

	return time.Parse(graphParseTime, s)
}

func (c *client) InsertEvent(ctx context.Context, token, id string, ev calendar_api.Event) (calendar_api.Created, error) {
	body := map[string]any{"subject": ev.Title, "body": map[string]string{"contentType": "text", "content": ev.Description}, "start": map[string]string{"dateTime": ev.Start.UTC().Format(graphLocalTime), "timeZone": "UTC"}, "end": map[string]string{"dateTime": ev.End.UTC().Format(graphLocalTime), "timeZone": "UTC"}, "location": map[string]string{"displayName": ev.Location}, "showAs": "busy"}
	var result graphCreated

	if err := c.do(ctx, http.MethodPost, graphURL+"/me/calendars/"+url.PathEscape(id)+"/events", token, body, &result); err != nil {
		return calendar_api.Created{}, err
	}

	if result.ID == "" {
		return calendar_api.Created{}, errors.New("microsoft calendar: no event id")
	}

	return calendar_api.Created{ID: result.ID}, nil
}

func (c *client) DeleteEvent(ctx context.Context, token, calendarID, eventID string) error {
	return c.do(ctx, http.MethodDelete, graphURL+"/me/calendars/"+url.PathEscape(calendarID)+"/events/"+url.PathEscape(eventID), token, nil, nil)
}
