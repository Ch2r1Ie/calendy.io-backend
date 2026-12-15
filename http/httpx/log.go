package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-resty/resty/v2"
)

const (
	maxLoggedBodyBytes = 2000
	omittedLogValue    = "[omitted]"
)

var omittedXMLTags = regexp.MustCompile(`(?is)(<(?:\w+:)?(?:username|password|displayname|calendar-data|email|summary|description|location)\b[^>]*>).*?(</(?:\w+:)?(?:username|password|displayname|calendar-data|email|summary|description|location)>)`)

var omittedFieldParts = []string{
	"authorization",
	"token",
	"secret",
	"password",
	"passwd",
	"code",
	"verifier",
	"key",
	"signature",
	"email",
	"name",
	"phone",
	"picture",
	"image",
	"attendee",
	"organizer",
	"creator",
	"guest",
	"summary",
	"subject",
	"description",
	"location",
	"content",
	"body",
	"text",
	"html",
	"notes",
	"answers",
	"joinurl",
	"join_url",
	"joinweburl",
	"starturl",
	"start_url",
	"hangoutlink",
	"conference",
	"uri",
	"url",
	"link",
	"state",
	"session",
	"card",
	"account",
	"customer",
	"client_reference_id",
	"address",
	"mail",
	"uid",
	"topic",
	"agenda",
}

var omittedExactFields = map[string]bool{"to": true, "from": true, "cc": true, "bcc": true}

var keptFields = map[string]bool{
	"error": true, "error_description": true, "message": true, "type": true, "status": true, "reason": true,
	"decline_code": true, "id": true, "object": true, "mode": true, "payment_status": true,
}

func LogRestyClient(client *resty.Client) *resty.Client {
	client.OnBeforeRequest(func(_ *resty.Client, r *resty.Request) error {
		slog.DebugContext(r.Context(), "REQUEST",
			slog.String("method", r.Method),
			slog.String("url", loggableURL(r.URL)),
			slog.String("body", loggableRequestBody(r)),
		)

		return nil
	})

	client.OnAfterResponse(func(_ *resty.Client, r *resty.Response) error {
		level := slog.LevelDebug

		if !r.IsSuccess() {
			level = slog.LevelError
		}

		slog.LogAttrs(r.Request.Context(), level, "RESPONSE",
			slog.String("method", r.Request.Method),
			slog.String("url", loggableURL(r.Request.URL)),
			slog.Int("status", r.StatusCode()),
			slog.String("duration", r.Time().Round(time.Millisecond).String()),
			slog.String("body", LoggableBody(r.Body(), r.Header().Get("Content-Type"))),
		)

		return nil
	})

	client.OnError(func(r *resty.Request, err error) {
		var failed *resty.ResponseError

		if errors.As(err, &failed) && failed.Response != nil && failed.Response.RawResponse != nil {
			return
		}

		slog.ErrorContext(r.Context(), "RESPONSE",
			slog.String("method", r.Method),
			slog.String("url", loggableURL(r.URL)),
			slog.Int("status", 0),
			slog.String("error", redact(err).Error()),
		)
	})

	return client
}

func loggableRequestBody(r *resty.Request) string {
	if len(r.FormData) > 0 {
		return truncate(omitForm([]byte(r.FormData.Encode())), maxLoggedBodyBytes)
	}

	var raw []byte

	switch body := r.Body.(type) {
	case nil:
		return ""
	case []byte:
		raw = body
	case string:
		raw = []byte(body)
	case io.Reader:
		return ""
	default:
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Sprintf("<body not loggable: %T>", body)
		}

		raw = encoded
	}

	return LoggableBody(raw, r.Header.Get("Content-Type"))
}

func loggableURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return omittedLogValue
	}

	segments := strings.Split(u.EscapedPath(), "/")

	for i, s := range segments {
		if d, err := url.PathUnescape(s); err == nil && strings.Contains(d, "@") {
			segments[i] = omittedLogValue
		}
	}

	return u.Scheme + "://" + u.Host + strings.Join(segments, "/")
}

func LoggableBody(raw []byte, contentType string) string {
	if len(raw) == 0 || !textLike(contentType) {
		return ""
	}

	ct := strings.ToLower(contentType)

	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
		return truncate(omitForm(raw), maxLoggedBodyBytes)
	}

	return truncate(omitFields(raw), maxLoggedBodyBytes)
}

func omitForm(raw []byte) string {
	values, err := url.ParseQuery(string(raw))
	if err != nil {
		return omittedLogValue
	}

	for k := range values {
		if omittedField(k, false) {
			values[k] = []string{omittedLogValue}
		}
	}

	return values.Encode()
}

func omitFields(raw []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var v any

	if err := decoder.Decode(&v); err != nil {
		return omittedXMLTags.ReplaceAllString(string(raw), "${1}"+omittedLogValue+"${2}")
	}

	omit(v)

	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(v); err != nil {
		return omittedLogValue
	}

	return strings.TrimSpace(buf.String())
}

func omit(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if omittedField(k, true) {
				t[k] = omittedLogValue
				continue
			}

			omit(child)
		}
	case []any:
		for _, child := range t {
			omit(child)
		}
	}
}

func omittedField(key string, json bool) bool {
	k := strings.ToLower(key)

	if keptFields[k] || json && k == "code" {
		return false
	}

	if omittedExactFields[k] {
		return true
	}

	for _, p := range omittedFieldParts {
		if strings.Contains(k, p) {
			return true
		}
	}

	return false
}

func textLike(contentType string) bool {
	ct := strings.ToLower(contentType)

	switch {
	case strings.HasPrefix(ct, "text/"),
		strings.Contains(ct, "json"),
		strings.Contains(ct, "xml"),
		strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		return true
	default:
		return ct == ""
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}

	return s[:n] + "...(truncated)"
}
