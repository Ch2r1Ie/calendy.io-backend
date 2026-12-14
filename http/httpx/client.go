package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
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

func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func Do(ctx context.Context, c *http.Client, r Request, out any) error {
	body, contentType, err := encode(r)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, body)
	if err != nil {
		return errors.New("invalid request")
	}

	if r.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+r.Bearer)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	if _, raw := out.(*[]byte); out != nil && !raw {
		req.Header.Set("Accept", "application/json")
	}

	for k, v := range r.Header {
		req.Header.Set(k, v)
	}

	resp, err := c.Do(req)
	if err != nil {
		return redact(err)
	}

	defer drain(resp)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		return &StatusError{Status: resp.StatusCode, Body: body}
	}

	if out == nil {
		return nil
	}

	if raw, ok := out.(*[]byte); ok {
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		*raw = b
		return err
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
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

func encode(r Request) (io.Reader, string, error) {
	switch {
	case r.JSON != nil:
		raw, err := json.Marshal(r.JSON)
		if err != nil {
			return nil, "", err
		}

		return bytes.NewReader(raw), "application/json", nil
	case r.Form != nil:
		return strings.NewReader(r.Form.Encode()), "application/x-www-form-urlencoded", nil
	default:
		return r.Body, r.ContentType, nil
	}
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
	_ = resp.Body.Close()
}
