package apple_calendar

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"backend/http/calendarapi"
	"backend/http/httpx"
	"backend/ics"

	"github.com/go-resty/resty/v2"
)

type client struct {
	http *resty.Client
	now  func() time.Time
}

func New(now func() time.Time) calendarapi.Client {
	return &client{http: httpx.NewClient(requestTimeout), now: now}
}

func safeURL(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && u.User == nil && (host == caldavHost || strings.HasSuffix(host, caldavSuffix)) && (u.Port() == "" || u.Port() == httpsPort)
}

func parseCredentials(token string) (Credentials, bool) {
	var creds Credentials

	if json.Unmarshal([]byte(token), &creds) != nil || creds.Username == "" || creds.Password == "" {
		return Credentials{}, false
	}

	return creds, true
}

func childURL(u *url.URL, name string) string {
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}

	u.Path += name
	return u.String()
}

func (c *client) AuthURL(string, string) string { return "" }

func (c *client) Exchange(context.Context, string, string) (calendarapi.Grant, error) {
	return calendarapi.Grant{}, calendarapi.ErrRejected
}

func (c *client) Refresh(_ context.Context, credentials string) (calendarapi.Token, error) {
	if _, ok := parseCredentials(credentials); !ok {
		return calendarapi.Token{}, calendarapi.ErrUnauthorized
	}

	return calendarapi.Token{AccessToken: credentials, Expiry: c.now().Add(accessTTL)}, nil
}

func (c *client) Revoke(context.Context, string) error { return nil }

func (c *client) request(ctx context.Context, method, endpoint, token, depth, contentType string, body []byte) ([]byte, *url.URL, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !safeURL(u) {
		return nil, nil, errors.New("apple calendar: invalid endpoint")
	}

	creds, ok := parseCredentials(token)
	if !ok {
		return nil, nil, calendarapi.ErrUnauthorized
	}

	final := u
	hc := c.http.Clone().SetRedirectPolicy(resty.RedirectPolicyFunc(func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects || !safeURL(req.URL) {
			return http.ErrUseLastResponse
		}

		req.Header.Set("Authorization", via[0].Header.Get("Authorization"))
		final = req.URL
		return nil
	}))

	header := map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(creds.Username+":"+creds.Password))}

	if depth != "" {
		header["Depth"] = depth
	}

	r := httpx.Request{Method: method, URL: endpoint, Header: header, Body: bytes.NewReader(body), ContentType: contentType}
	var data []byte
	err = httpx.Do(ctx, hc, r, &data)

	switch status := httpx.Status(err); {
	case err == nil:
		return data, final, nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return nil, nil, calendarapi.ErrUnauthorized
	case status == http.StatusNotFound:
		return nil, nil, calendarapi.ErrNotFound
	case status != 0:
		return nil, nil, fmt.Errorf("apple calendar: HTTP %d", status)
	}

	return nil, nil, errors.New("apple calendar: request failed")
}

func (c *client) propfind(ctx context.Context, token, endpoint, depth, request string) (multistatus, *url.URL, error) {
	data, base, err := c.request(ctx, "PROPFIND", endpoint, token, depth, xmlContent, []byte(request))
	if err != nil {
		return multistatus{}, nil, err
	}

	var out multistatus

	if xml.Unmarshal(data, &out) != nil {
		return out, nil, errors.New("apple calendar: invalid DAV response")
	}

	return out, base, nil
}

func resolve(base *url.URL, href string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", errors.New("apple calendar: invalid DAV link")
	}

	u = base.ResolveReference(u)
	if !safeURL(u) {
		return "", errors.New("apple calendar: unsafe DAV link")
	}

	return u.String(), nil
}

func (c *client) discover(ctx context.Context, token, endpoint, depth, request string, pick func(davProp) string, missing string) (string, error) {
	p, base, err := c.propfind(ctx, token, endpoint, depth, request)
	if err != nil {
		return "", err
	}

	found := ""

	for _, r := range p.Responses {
		for _, v := range r.Propstats {
			href := pick(v.Prop)
			if strings.Contains(v.Status, statusOK) && href != "" {
				found, err = resolve(base, href)
				if err != nil {
					return "", err
				}
			}
		}
	}

	if found == "" {
		return "", errors.New(missing)
	}

	return found, nil
}

func (c *client) Calendars(ctx context.Context, token string) ([]calendarapi.Calendar, error) {
	principal, err := c.discover(ctx, token, rootURL, "0", principalQuery, func(p davProp) string { return p.Principal.Href }, "apple calendar: principal missing")
	if err != nil {
		return nil, err
	}

	home, err := c.discover(ctx, token, principal, "0", homeQuery, func(p davProp) string { return p.Home.Href }, "apple calendar: home missing")
	if err != nil {
		return nil, err
	}

	list, lbase, err := c.propfind(ctx, token, home, "1", calendarsQuery)
	if err != nil {
		return nil, err
	}

	out := []calendarapi.Calendar{}
	defaultFound := false

	for _, r := range list.Responses {
		var name string
		isCalendar, writable := false, false

		for _, v := range r.Propstats {
			if !strings.Contains(v.Status, statusOK) {
				continue
			}

			if v.Prop.DisplayName != "" {
				name = v.Prop.DisplayName
			}

			if v.Prop.Resource.Calendar != nil {
				isCalendar = true
			}

			for _, p := range v.Prop.Privileges.Items {
				if p.Write != nil || p.All != nil {
					writable = true
				}
			}
		}

		if !isCalendar {
			continue
		}

		id, err := resolve(lbase, r.Href)
		if err != nil {
			return nil, err
		}

		primary := writable && !defaultFound
		if primary {
			defaultFound = true
		}

		out = append(out, calendarapi.Calendar{ID: id, Name: name, Color: calendarColor, Primary: primary, Writable: writable})
	}

	return out, nil
}

func (c *client) FreeBusy(ctx context.Context, token string, ids []string, from, to time.Time) ([]calendarapi.Interval, error) {
	out := []calendarapi.Interval{}

	for _, id := range ids {
		body := fmt.Sprintf(freeBusyQuery, from.UTC().Format(icsTime), to.UTC().Format(icsTime))
		data, _, err := c.request(ctx, "REPORT", id, token, "1", xmlContent, []byte(body))
		if err != nil {
			return nil, err
		}

		intervals, err := parseFreeBusy(string(data))
		if err != nil {
			return nil, err
		}

		out = append(out, intervals...)
	}

	return out, nil
}

func (c *client) InsertEvent(ctx context.Context, token, id string, ev calendarapi.Event) (calendarapi.Created, error) {
	base, err := url.Parse(id)
	if err != nil || !safeURL(base) {
		return calendarapi.Created{}, errors.New("apple calendar: invalid calendar")
	}

	uid := uuid.NewString()
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:" + icsProdID, "BEGIN:VEVENT", "UID:" + uid + icsUIDDomain, "DTSTAMP:" + c.now().UTC().Format(icsTime), "DTSTART:" + ev.Start.UTC().Format(icsTime), "DTEND:" + ev.End.UTC().Format(icsTime), "SUMMARY:" + ics.Escape(ev.Title), "DESCRIPTION:" + ics.Escape(ev.Description), "LOCATION:" + ics.Escape(ev.Location), "END:VEVENT", "END:VCALENDAR"}
	for i := range lines {
		lines[i] = ics.Fold(lines[i])
	}

	content := strings.Join(lines, "\r\n") + "\r\n"

	eventID := uid + icsExtension
	_, _, err = c.request(ctx, http.MethodPut, childURL(base, eventID), token, "", icsContent, []byte(content))
	if err != nil {
		return calendarapi.Created{}, err
	}

	return calendarapi.Created{ID: eventID}, nil
}

func (c *client) DeleteEvent(ctx context.Context, token, id, eventID string) error {
	u, err := url.Parse(id)
	if err != nil || !safeURL(u) || strings.ContainsAny(eventID, "/?#") || eventID == "" {
		return errors.New("apple calendar: invalid event")
	}

	_, _, err = c.request(ctx, http.MethodDelete, childURL(u, eventID), token, "", "", nil)
	return err
}

func parseFreeBusy(raw string) ([]calendarapi.Interval, error) {
	raw = strings.ReplaceAll(raw, "\r\n ", "")
	raw = strings.ReplaceAll(raw, "\r\n\t", "")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	out := []calendarapi.Interval{}

	if !strings.Contains(raw, "BEGIN:VFREEBUSY") || !strings.Contains(raw, "END:VFREEBUSY") {
		return nil, errors.New("apple calendar: invalid free-busy response")
	}

	for _, line := range strings.Split(raw, "\n") {
		head, body, ok := strings.Cut(line, ":")
		if !ok || !strings.HasPrefix(strings.ToUpper(head), "FREEBUSY") {
			continue
		}

		if strings.Contains(strings.ToUpper(head), "FBTYPE=FREE") {
			continue
		}

		for _, period := range strings.Split(body, ",") {
			startText, endText, ok := strings.Cut(period, "/")
			if !ok {
				return nil, errors.New("apple calendar: invalid free-busy period")
			}

			start, err := time.Parse(icsTime, startText)
			if err != nil {
				return nil, errors.New("apple calendar: invalid free-busy start")
			}

			var end time.Time

			if strings.HasPrefix(endText, "P") {
				dur, err := parseDuration(endText)
				if err != nil {
					return nil, err
				}

				end = start.Add(dur)
			} else {
				end, err = time.Parse(icsTime, endText)
				if err != nil {
					return nil, errors.New("apple calendar: invalid free-busy end")
				}
			}

			if !end.After(start) {
				return nil, errors.New("apple calendar: invalid free-busy range")
			}

			out = append(out, calendarapi.Interval{Start: start, End: end})
		}
	}

	return out, nil
}

func parseDuration(value string) (time.Duration, error) {
	if !strings.HasPrefix(value, "P") {
		return 0, errors.New("apple calendar: invalid duration")
	}

	s := strings.TrimPrefix(value, "P")
	var total time.Duration
	number := ""
	inTime := false

	for _, r := range s {
		if r == 'T' {
			inTime = true
			continue
		}

		if r >= '0' && r <= '9' {
			number += string(r)
			continue
		}

		n, err := strconv.Atoi(number)
		if err != nil || n < 0 || n > maxDurationUnits {
			return 0, errors.New("apple calendar: invalid duration")
		}

		number = ""
		var unit time.Duration

		switch {
		case r == 'W':
			unit = 7 * 24 * time.Hour
		case r == 'D':
			unit = 24 * time.Hour
		case r == 'H' && inTime:
			unit = time.Hour
		case r == 'M' && inTime:
			unit = time.Minute
		case r == 'S' && inTime:
			unit = time.Second
		default:
			return 0, errors.New("apple calendar: invalid duration")
		}

		total += time.Duration(n) * unit

		if total > maxDuration {
			return 0, errors.New("apple calendar: duration too long")
		}
	}

	if number != "" || total <= 0 {
		return 0, errors.New("apple calendar: invalid duration")
	}

	return total, nil
}
