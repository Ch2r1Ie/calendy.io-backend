package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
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
	apiVersion    string
	baseURL       string
	http          *resty.Client
}

func New(secretKey, webhookSecret, apiVersion string) Client {
	return &client{secretKey: secretKey, webhookSecret: webhookSecret, apiVersion: apiVersion, baseURL: apiBaseURL, http: httpx.NewClient(requestTimeout)}
}

func (c *client) CreateCheckout(ctx context.Context, account string, in CheckoutInput) (Checkout, error) {
	form := url.Values{}
	form.Set("success_url", in.SuccessURL)
	form.Set("cancel_url", in.CancelURL)

	if in.Reference != "" {
		form.Set("client_reference_id", in.Reference)
		form.Set("metadata[reference]", in.Reference)
	}

	form.Set("expires_at", strconv.FormatInt(in.ExpiresAt.Unix(), 10))
	methods := in.Methods

	if len(methods) == 0 {
		methods = []string{"card"}
	}

	for i, m := range methods {
		form.Set("payment_method_types["+strconv.Itoa(i)+"]", m)
	}

	form.Set("mode", "payment")
	form.Set("customer_email", in.Email)
	form.Set("payment_intent_data[description]", in.Description)

	next := 0
	lines := make([]Line, 0, len(in.Extras)+1)

	if in.AmountCents > 0 {
		lines = append(lines, Line{Name: in.Description, Cents: in.AmountCents})
	}

	lines = append(lines, in.Extras...)

	for _, l := range lines {
		key := "line_items[" + strconv.Itoa(next) + "]"
		form.Set(key+"[quantity]", "1")
		form.Set(key+"[price_data][currency]", in.Currency)
		form.Set(key+"[price_data][unit_amount]", strconv.Itoa(l.Cents))
		form.Set(key+"[price_data][product_data][name]", l.Name)

		next++
	}

	if in.Message != "" {
		form.Set("custom_text[submit][message]", in.Message)
	}

	if in.ImageURL != "" {
		form.Set("line_items[0][price_data][product_data][images][0]", in.ImageURL)
	}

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

	state := CheckoutState{Status: out.Status, PaymentStatus: out.PaymentStatus, AmountCents: out.AmountTotal, Currency: out.Currency}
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
	err := c.send(ctx, http.MethodPost, "/v1/refunds", account, "refund-"+paymentIntentID, form, nil)
	if errors.Is(err, errAlreadyRefunded) {
		return nil
	}

	return err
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

	o := raw.Data.Object
	ev := Event{ID: raw.ID, Type: raw.Type, Account: raw.Account, ObjectID: o.ID}

	return ev, nil
}

func (c *client) do(ctx context.Context, method, path, account string, form url.Values, result any) error {
	return c.send(ctx, method, path, account, "", form, result)
}

func (c *client) send(ctx context.Context, method, path, account, idempotencyKey string, form url.Values, result any) error {
	r := httpx.Request{Method: method, URL: c.baseURL + path, Bearer: c.secretKey, Form: form, Header: map[string]string{}}

	if account != "" {
		r.Header["Stripe-Account"] = account
	}

	if c.apiVersion != "" {
		r.Header["Stripe-Version"] = c.apiVersion
	}

	if idempotencyKey != "" {
		r.Header["Idempotency-Key"] = idempotencyKey
	}

	err := httpx.Do(ctx, c.http, r, result)
	if err == nil {
		return nil
	}

	var status *httpx.StatusError
	if errors.As(err, &status) && isAlreadyRefunded(status.Body) {
		return errAlreadyRefunded
	}

	return errStripe
}

func isAlreadyRefunded(body []byte) bool {
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	return json.Unmarshal(body, &out) == nil && out.Error.Code == "charge_already_refunded"
}

func expandedID(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}

	var id string

	if json.Unmarshal(raw, &id) == nil {
		return id
	}

	var object expandedObject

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
