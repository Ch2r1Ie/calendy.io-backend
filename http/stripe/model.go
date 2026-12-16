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
	AmountCents     int
	Currency        string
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
	AmountTotal   int             `json:"amount_total"`
	Currency      string          `json:"currency"`
}

type intentResponse struct {
	ID string `json:"id"`
}

type expandedObject struct {
	ID string `json:"id"`
}

type eventResponse struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Account string    `json:"account"`
	Data    eventData `json:"data"`
}

type eventData struct {
	Object eventObject `json:"object"`
}

type eventObject struct {
	ID string `json:"id"`
}
