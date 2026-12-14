package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"backend/http/httpx"
)

type Client interface {
	CreateCheckout(ctx context.Context, account string, in CheckoutInput) (Checkout, error)
	Checkout(ctx context.Context, account, sessionID string) (CheckoutState, error)
	ExpireCheckout(ctx context.Context, account, sessionID string) error
	Refund(ctx context.Context, account, paymentIntentID string) error
	VerifyEvent(payload []byte, signature string, now time.Time) (Event, error)
}

type client struct {
	secretKey     string
	webhookSecret string
	baseURL       string
	http          *http.Client
}

func New(secretKey, webhookSecret string) Client {
	return &client{secretKey: secretKey, webhookSecret: webhookSecret, baseURL: apiBaseURL, http: httpx.NewClient(requestTimeout)}
}

func (c *client) CreateCheckout(ctx context.Context, account string, in CheckoutInput) (Checkout, error) {
	form := url.Values{}
	form.Set("success_url", in.SuccessURL)
	form.Set("cancel_url", in.CancelURL)
	form.Set("client_reference_id", in.Reference)
	form.Set("metadata[booking_uid]", in.Reference)
	form.Set("expires_at", strconv.FormatInt(in.ExpiresAt.Unix(), 10))
	form.Set("payment_method_types[0]", "card")
	form.Set("mode", "payment")
	form.Set("customer_email", in.Email)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", in.Currency)
	form.Set("line_items[0][price_data][unit_amount]", strconv.Itoa(in.AmountCents))
	form.Set("line_items[0][price_data][product_data][name]", in.Description)
	form.Set("payment_intent_data[description]", in.Description)
	var out sessionResponse

	if err := c.do(ctx, http.MethodPost, "/v1/checkout/sessions", account, form, &out); err != nil {
		return Checkout{}, err
	}

	if out.ID == "" || out.URL == "" {
		return Checkout{}, errStripe
	}

	return Checkout{SessionID: out.ID, URL: out.URL}, nil
}

func (c *client) Checkout(ctx context.Context, account, sessionID string) (CheckoutState, error) {
	query := url.Values{}
	query.Add("expand[]", "payment_intent")
	var out sessionResponse

	if err := c.do(ctx, http.MethodGet, "/v1/checkout/sessions/"+url.PathEscape(sessionID)+"?"+query.Encode(), account, nil, &out); err != nil {
		return CheckoutState{}, err
	}

	state := CheckoutState{Status: out.Status, PaymentStatus: out.PaymentStatus}
	var intent intentResponse

	if decodeExpanded(out.PaymentIntent, &intent) {
		state.PaymentIntentID = intent.ID
	}

	return state, nil
}

func (c *client) ExpireCheckout(ctx context.Context, account, sessionID string) error {
	return c.do(ctx, http.MethodPost, "/v1/checkout/sessions/"+url.PathEscape(sessionID)+"/expire", account, url.Values{}, nil)
}

func (c *client) Refund(ctx context.Context, account, paymentIntentID string) error {
	form := url.Values{}
	form.Set("payment_intent", paymentIntentID)
	return c.do(ctx, http.MethodPost, "/v1/refunds", account, form, nil)
}

func (c *client) VerifyEvent(payload []byte, signature string, now time.Time) (Event, error) {
	if c.webhookSecret == "" {
		return Event{}, errSignature
	}

	var timestamp string
	var signatures []string

	for _, part := range strings.Split(signature, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}

		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}

	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || len(signatures) == 0 {
		return Event{}, errSignature
	}

	age := now.Sub(time.Unix(seconds, 0))
	if age > signatureTolerance || age < -signatureTolerance {
		return Event{}, errSignature
	}

	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	expected := mac.Sum(nil)
	valid := false

	for _, s := range signatures {
		got, err := hex.DecodeString(s)
		if err == nil && hmac.Equal(got, expected) {
			valid = true
		}
	}

	if !valid {
		return Event{}, errSignature
	}

	var raw eventResponse

	if json.Unmarshal(payload, &raw) != nil || raw.Type == "" {
		return Event{}, errSignature
	}

	return Event{ID: raw.ID, Type: raw.Type, Account: raw.Account, ObjectID: raw.Data.Object.ID}, nil
}

func (c *client) do(ctx context.Context, method, path, account string, form url.Values, result any) error {
	r := httpx.Request{Method: method, URL: c.baseURL + path, Bearer: c.secretKey, Form: form}

	if account != "" {
		r.Header = map[string]string{"Stripe-Account": account}
	}

	err := httpx.Do(ctx, c.http, r, result)
	if err == nil {
		return nil
	}

	return errStripe
}

func expandedID(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}

	var id string

	if json.Unmarshal(raw, &id) == nil {
		return id
	}

	var object struct {
		ID string `json:"id"`
	}

	if json.Unmarshal(raw, &object) == nil {
		return object.ID
	}

	return ""
}

func decodeExpanded(raw json.RawMessage, out *intentResponse) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}

	if raw[0] == '"' {
		out.ID = expandedID(raw)
		return out.ID != ""
	}

	return json.Unmarshal(raw, out) == nil && out.ID != ""
}
