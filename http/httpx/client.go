package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/go-resty/resty/v2"
)

type Request struct {
	Method      string
	URL         string
	Bearer      string
	Header      map[string]string
	JSON        any
	Form        url.Values
	Body        io.Reader
	ContentType string
}

type cappedTransport struct {
	next http.RoundTripper
}

type cappedBody struct {
	io.Reader
	io.Closer
}

func (t cappedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if resp != nil && resp.Body != nil {
		resp.Body = cappedBody{Reader: io.LimitReader(resp.Body, maxResponseBytes), Closer: resp.Body}
	}

	return resp, err
}

func NewClient(timeout time.Duration) *resty.Client {
	hc := &http.Client{Timeout: timeout, Transport: cappedTransport{next: http.DefaultTransport}}

	client := resty.NewWithClient(hc).
		SetRedirectPolicy(resty.RedirectPolicyFunc(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })).
		SetRetryCount(0)

	return LogRestyClient(client)
}

func Do(ctx context.Context, c *resty.Client, r Request, out any) error {
	req := c.R().SetContext(ctx)

	if r.Bearer != "" {
		req.SetAuthToken(r.Bearer)
	}

	switch {
	case r.JSON != nil:
		req.SetHeader("Content-Type", "application/json").SetBody(r.JSON)
	case r.Form != nil:
		req.SetFormDataFromValues(r.Form)
	case r.Body != nil:
		req.SetBody(r.Body)

		if r.ContentType != "" {
			req.SetHeader("Content-Type", r.ContentType)
		}
	}

	if _, raw := out.(*[]byte); out != nil && !raw {
		req.SetHeader("Accept", "application/json")
	}

	req.SetHeaders(r.Header)

	resp, err := req.Execute(r.Method, r.URL)
	if err != nil {
		return redact(err)
	}

	if resp.StatusCode() < 200 || resp.StatusCode() >= 300 {
		body := resp.Body()
		if len(body) > maxErrorBytes {
			body = body[:maxErrorBytes]
		}

		return &StatusError{Status: resp.StatusCode(), Body: body}
	}

	if out == nil {
		return nil
	}

	if raw, ok := out.(*[]byte); ok {
		*raw = resp.Body()

		return nil
	}

	if err := json.NewDecoder(bytes.NewReader(resp.Body())).Decode(out); err != nil {
		return errors.New("bad response")
	}

	return nil
}

func Status(err error) int {
	var se *StatusError

	if errors.As(err, &se) {
		return se.Status
	}

	return 0
}

func redact(err error) error {
	var urlErr *url.Error

	if errors.As(err, &urlErr) {
		return urlErr.Err
	}

	return err
}
