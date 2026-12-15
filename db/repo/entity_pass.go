package repo

import "time"

const (
	OfferPackage    = "package"
	OfferMembership = "membership"

	PassPending  = "pending"
	PassActive   = "active"
	PassCanceled = "canceled"
	PassExpired  = "expired"

	PassPurchase = "purchase"
	PassRenewal  = "renewal"
)

type TblOffer struct {
	ID           int64
	UserID       int64
	Kind         string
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
	ID                   int64
	UserID               int64
	OfferID              int64
	Kind                 string
	OfferName            string
	Credits              int
	PriceCents           int
	Currency             string
	EventTypeIDs         []byte
	Code                 string
	HolderName           string
	HolderEmail          string
	Status               string
	ExpiresAt            *time.Time
	PeriodStart          *time.Time
	PeriodEnd            *time.Time
	CancelAtPeriodEnd    bool
	StripeAccountID      string
	CheckoutSessionID    string
	CheckoutURL          string
	StripeSubscriptionID string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type TblPassPayment struct {
	ID              int64
	PassID          int64
	Kind            string
	InvoiceID       string
	PaymentIntentID string
	AmountCents     int
	Currency        string
	CreatedAt       time.Time
}
