package stripe

import (
	"encoding/json"
	"time"
)

type CheckoutInput struct {
	Reference   string
	Description string
	Email       string
	AmountCents int
	Currency    string
	SuccessURL  string
	CancelURL   string
	Methods     []string
	Message     string
	ImageURL    string
	ExpiresAt   time.Time
	Extras      []Line
	Monthly     bool
}

type Line struct {
	Name  string
	Cents int
}

type Checkout struct {
	SessionID string
	URL       string
}

type CheckoutState struct {
	Status          string
	PaymentStatus   string
	PaymentIntentID string
	SubscriptionID  string
	InvoiceID       string
	AmountCents     int
	Currency        string
}

type SubscriptionState struct {
	Status            string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	CancelAtPeriodEnd bool
}

type Event struct {
	ID              string
	Type            string
	Account         string
	ObjectID        string
	SubscriptionID  string
	InvoiceID       string
	AmountPaidCents int
	Currency        string
	PaymentIntentID string
	BillingReason   string
	PeriodStart     time.Time
	PeriodEnd       time.Time
}

type sessionResponse struct {
	ID            string          `json:"id"`
	URL           string          `json:"url"`
	Status        string          `json:"status"`
	PaymentStatus string          `json:"payment_status"`
	PaymentIntent json.RawMessage `json:"payment_intent"`
	Subscription  json.RawMessage `json:"subscription"`
	Invoice       json.RawMessage `json:"invoice"`
	AmountTotal   int             `json:"amount_total"`
	Currency      string          `json:"currency"`
}

type subscriptionResponse struct {
	Status             string `json:"status"`
	CancelAtPeriodEnd  bool   `json:"cancel_at_period_end"`
	CurrentPeriodStart int64  `json:"current_period_start"`
	CurrentPeriodEnd   int64  `json:"current_period_end"`
	Items              struct {
		Data []struct {
			CurrentPeriodStart int64 `json:"current_period_start"`
			CurrentPeriodEnd   int64 `json:"current_period_end"`
		} `json:"data"`
	} `json:"items"`
}

type intentResponse struct {
	ID string `json:"id"`
}

type eventResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Account string `json:"account"`
	Data    struct {
		Object struct {
			ID            string          `json:"id"`
			Subscription  json.RawMessage `json:"subscription"`
			AmountPaid    int             `json:"amount_paid"`
			Currency      string          `json:"currency"`
			PaymentIntent json.RawMessage `json:"payment_intent"`
			BillingReason string          `json:"billing_reason"`
			Lines         struct {
				Data []struct {
					Period struct {
						Start int64 `json:"start"`
						End   int64 `json:"end"`
					} `json:"period"`
				} `json:"data"`
			} `json:"lines"`
		} `json:"object"`
	} `json:"data"`
}
