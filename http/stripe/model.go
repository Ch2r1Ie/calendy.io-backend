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
	ExpiresAt   time.Time
}

type Checkout struct {
	SessionID string
	URL       string
}

type CheckoutState struct {
	Status          string
	PaymentStatus   string
	PaymentIntentID string
}

type Event struct {
	ID       string
	Type     string
	Account  string
	ObjectID string
}

type sessionResponse struct {
	ID            string          `json:"id"`
	URL           string          `json:"url"`
	Status        string          `json:"status"`
	PaymentStatus string          `json:"payment_status"`
	PaymentIntent json.RawMessage `json:"payment_intent"`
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
			ID string `json:"id"`
		} `json:"object"`
	} `json:"data"`
}
