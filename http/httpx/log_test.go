package httpx

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func capture(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
}

func TestDoLogsRequestAndResponseWithoutSecrets(t *testing.T) {
	buf := capture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_1","status":"open","customer_email":"guest@example.test","url":"https://pay.example/secret"}`))
	}))
	defer srv.Close()

	var out map[string]any

	err := Do(context.Background(), NewClient(time.Second), Request{
		Method: http.MethodPost,
		URL:    srv.URL + "/v1/checkout/sessions?token=abc",
		Bearer: "sk_live_secret",
		Form:   url.Values{"customer_email": {"guest@example.test"}, "currency": {"usd"}, "code": {"authcode"}},
	}, &out)
	if err != nil {
		t.Fatal(err)
	}

	logs := buf.String()

	for _, want := range []string{"REQUEST", "RESPONSE", "method=POST", "/v1/checkout/sessions", "status=200", "duration=", "currency=usd", "cs_1"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log missing %q:\n%s", want, logs)
		}
	}

	for _, secret := range []string{"sk_live_secret", "guest@example.test", "token=abc", "authcode", "pay.example"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log leaks %q:\n%s", secret, logs)
		}
	}
}

func TestDoLogsFailureStatusAndBody(t *testing.T) {
	buf := capture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"type":"card_error","code":"card_declined","message":"Your card was declined."}}`))
	}))
	defer srv.Close()

	err := Do(context.Background(), NewClient(time.Second), Request{Method: http.MethodGet, URL: srv.URL + "/v1/x"}, nil)
	if Status(err) != http.StatusPaymentRequired {
		t.Fatalf("status = %d", Status(err))
	}

	logs := buf.String()

	for _, want := range []string{"level=ERROR", "status=402", "card_declined", "Your card was declined."} {
		if !strings.Contains(logs, want) {
			t.Errorf("log missing %q:\n%s", want, logs)
		}
	}
}

func TestLoggableURLHidesQueryAndEmailSegments(t *testing.T) {
	got := loggableURL("https://api.example/v3/calendars/host%40example.test/events?pageToken=zzz")
	if strings.Contains(got, "example.test") || strings.Contains(got, "zzz") || !strings.Contains(got, "/events") {
		t.Errorf("got %q", got)
	}
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	capture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/target" {
			t.Error("redirect followed")
		}

		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer srv.Close()

	err := Do(context.Background(), NewClient(time.Second), Request{Method: http.MethodGet, URL: srv.URL + "/start"}, nil)
	if Status(err) != http.StatusFound {
		t.Fatalf("status = %d, err = %v", Status(err), err)
	}
}

func TestDoLogsTransportFailureWithoutURLQuery(t *testing.T) {
	buf := capture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	addr := srv.URL
	srv.Close()

	err := Do(context.Background(), NewClient(time.Second), Request{Method: http.MethodGet, URL: addr + "/v1/x?token=abc"}, nil)
	if err == nil {
		t.Fatal("expected error")
	}

	logs := buf.String()

	if !strings.Contains(logs, "RESPONSE") || !strings.Contains(logs, "status=0") || strings.Contains(logs, "token=abc") {
		t.Errorf("logs:\n%s", logs)
	}
}

func TestDoCapsResponseSize(t *testing.T) {
	capture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("a"), 3<<20))
	}))
	defer srv.Close()

	var raw []byte

	if err := Do(context.Background(), NewClient(5*time.Second), Request{Method: http.MethodGet, URL: srv.URL}, &raw); err != nil {
		t.Fatal(err)
	}

	if len(raw) != maxResponseBytes {
		t.Fatalf("len = %d", len(raw))
	}
}
