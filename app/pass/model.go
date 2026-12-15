package pass

import "time"

type Offer struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Credits     int       `json:"credits"`
	PriceCents  int       `json:"priceCents"`
	Currency    string    `json:"currency"`
	ValidDays   int       `json:"validDays"`
	LinkIDs     []string  `json:"linkIds"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"createdAt"`
}

type OfferRequest struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Credits     int      `json:"credits"`
	PriceCents  int      `json:"priceCents"`
	Currency    string   `json:"currency"`
	ValidDays   int      `json:"validDays"`
	LinkIDs     []string `json:"linkIds"`
	Active      *bool    `json:"active"`
}

type OffersResponse struct {
	Offers []Offer `json:"offers"`
}

type HostPass struct {
	ID                 string     `json:"id"`
	OfferName          string     `json:"offerName"`
	Kind               string     `json:"kind"`
	HolderName         string     `json:"holderName"`
	HolderEmail        string     `json:"holderEmail"`
	Status             string     `json:"status"`
	Credits            int        `json:"credits"`
	Used               int        `json:"used"`
	PriceCents         int        `json:"priceCents"`
	Currency           string     `json:"currency"`
	ExpiresAt          *time.Time `json:"expiresAt"`
	PeriodEnd          *time.Time `json:"periodEnd"`
	CancelsAtPeriodEnd bool       `json:"cancelAtPeriodEnd"`
	CreatedAt          time.Time  `json:"createdAt"`
}

type HostPassesResponse struct {
	Passes []HostPass `json:"passes"`
}

type PublicOffer struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Credits     int    `json:"credits"`
	PriceCents  int    `json:"priceCents"`
	Currency    string `json:"currency"`
	ValidDays   int    `json:"validDays"`
}

type PublicOffersResponse struct {
	Offers []PublicOffer `json:"offers"`
}

type BuyRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type BuyResponse struct {
	Code        string `json:"code"`
	CheckoutURL string `json:"checkoutUrl"`
}

type PassLink struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type PassSession struct {
	UID    string    `json:"uid"`
	Title  string    `json:"title"`
	Start  time.Time `json:"start"`
	Status string    `json:"status"`
}

type PassInfo struct {
	Code              string        `json:"code"`
	Kind              string        `json:"kind"`
	Name              string        `json:"name"`
	HostName          string        `json:"hostName"`
	HostHandle        string        `json:"hostHandle"`
	HolderName        string        `json:"holderName"`
	Status            string        `json:"status"`
	Credits           int           `json:"credits"`
	Used              int           `json:"used"`
	Left              int           `json:"left"`
	PriceCents        int           `json:"priceCents"`
	Currency          string        `json:"currency"`
	ExpiresAt         *time.Time    `json:"expiresAt"`
	PeriodEnd         *time.Time    `json:"periodEnd"`
	CancelAtPeriodEnd bool          `json:"cancelAtPeriodEnd"`
	CheckoutURL       string        `json:"checkoutUrl"`
	Links             []PassLink    `json:"links"`
	Sessions          []PassSession `json:"sessions"`
}
