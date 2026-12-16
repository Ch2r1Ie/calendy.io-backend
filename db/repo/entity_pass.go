package repo

import "time"

const (
	PassPending = "pending"
	PassActive  = "active"
)

type TblOffer struct {
	ID           int64
	UserID       int64
	Name         string
	Description  string
	Credits      int
	PriceCents   int
	Currency     string
	ValidDays    int
	EventTypeIDs []byte
	Active       bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type TblPass struct {
	ID                int64
	UserID            int64
	OfferID           int64
	OfferName         string
	Credits           int
	PriceCents        int
	Currency          string
	ValidDays         int
	EventTypeIDs      []byte
	Code              string
	HolderName        string
	HolderEmail       string
	Status            string
	ExpiresAt         *time.Time
	StripeAccountID   string
	CheckoutSessionID string
	CheckoutURL       string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type TblPassPayment struct {
	ID              int64
	PassID          int64
	PaymentIntentID string
	AmountCents     int
	Currency        string
	CreatedAt       time.Time
}
