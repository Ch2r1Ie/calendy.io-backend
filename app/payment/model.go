package payment

import "time"

type Totals struct {
	Currency         string `json:"currency"`
	ReceivedCents    int64  `json:"receivedCents"`
	RefundedCents    int64  `json:"refundedCents"`
	OutstandingCents int64  `json:"outstandingCents"`
	PaidCount        int    `json:"paidCount"`
	RefundedCount    int    `json:"refundedCount"`
	RefundDueCents   int64  `json:"refundDueCents"`
	RefundDueCount   int    `json:"refundDueCount"`
	PendingCount     int    `json:"pendingCount"`
	PassCents        int64  `json:"passCents"`
	PassCount        int    `json:"passCount"`
}

type Guest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Item struct {
	ID            string    `json:"id"`
	BookingID     string    `json:"bookingId"`
	Title         string    `json:"title"`
	LinkSlug      string    `json:"linkSlug"`
	Guest         Guest     `json:"guest"`
	Start         time.Time `json:"start"`
	BookingStatus string    `json:"bookingStatus"`
	Status        string    `json:"status"`
	Currency      string    `json:"currency"`
	AmountCents   int       `json:"amountCents"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type HistoryRequest struct {
	Status string `query:"status"`
	Cursor string `query:"cursor"`
}

type HistoryResponse struct {
	Totals     []Totals `json:"totals"`
	Payments   []Item   `json:"payments"`
	NextCursor string   `json:"nextCursor"`
}
