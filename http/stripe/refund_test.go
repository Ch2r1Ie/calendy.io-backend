package stripe

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"backend/http/httpx"
)

func refundClient(t *testing.T, status int, body string, seen *http.Request) *client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = *r
			_ = r.ParseForm()
			seen.PostForm = r.PostForm
		}

		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return &client{secretKey: "sk_test", baseURL: srv.URL, http: httpx.NewClient(5 * time.Second)}
}

func TestRefundSendsFullRefundWithIdempotencyKey(t *testing.T) {
	var seen http.Request

	c := refundClient(t, http.StatusOK, `{"id":"re_1"}`, &seen)

	if err := c.Refund(t.Context(), "acct_1", "pi_9"); err != nil {
		t.Fatal(err)
	}

	if seen.URL.Path != "/v1/refunds" || seen.PostForm.Get("payment_intent") != "pi_9" || seen.PostForm.Get("amount") != "" {
		t.Errorf("request: %s %v", seen.URL.Path, seen.PostForm)
	}

	if seen.Header.Get("Idempotency-Key") != "refund-pi_9" || seen.Header.Get("Stripe-Account") != "acct_1" {
		t.Errorf("headers: %v", seen.Header)
	}
}

func TestRefundAlreadyRefundedIsSuccess(t *testing.T) {
	c := refundClient(t, http.StatusBadRequest, `{"error":{"code":"charge_already_refunded","message":"x"}}`, nil)

	if err := c.Refund(t.Context(), "acct_1", "pi_9"); err != nil {
		t.Errorf("an already refunded payment must count as refunded: %v", err)
	}
}

func TestRefundOtherFailureIsError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		c := refundClient(t, status, `{"error":{"code":"something_else"}}`, nil)

		if err := c.Refund(t.Context(), "acct_1", "pi_9"); err == nil {
			t.Errorf("status %d: want an error", status)
		}
	}
}
