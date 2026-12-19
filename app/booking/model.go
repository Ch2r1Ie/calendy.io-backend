package booking

import (
	"time"

	"backend/db/repo"
)

type Attendee struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	TimeZone string `json:"timeZone"`
}

type BookingLink struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
}

type BookingHost struct {
	Name string `json:"name"`
	IsMe bool   `json:"isMe"`
}

type Booking struct {
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	Start        time.Time      `json:"start"`
	End          time.Time      `json:"end"`
	Status       string         `json:"status"`
	Attendee     Attendee       `json:"attendee"`
	Notes        string         `json:"notes"`
	Answers      []repo.Answer  `json:"answers"`
	Guests       []string       `json:"guests"`
	CancelReason string         `json:"cancelReason"`
	Link         *BookingLink   `json:"link"`
	Location     *GuestLocation `json:"location"`
	Hosts        []BookingHost  `json:"hosts"`
	Payment      *PaymentInfo   `json:"payment"`
	Addons       []repo.Addon   `json:"addons"`
}

type PaymentInfo struct {
	Status      string `json:"status"`
	AmountCents int    `json:"amountCents"`
	Currency    string `json:"currency"`
	CheckoutURL string `json:"checkoutUrl,omitempty"`
}

type PublicPrice struct {
	AmountCents    int         `json:"amountCents"`
	Currency       string      `json:"currency"`
	DurationPrices map[int]int `json:"durationPrices,omitempty"`
}

type PublicSeats struct {
	PerSlot          int  `json:"perSlot"`
	ShowAvailability bool `json:"showAvailability"`
}

type ListRequest struct {
	Tab    string `query:"tab"`
	Cursor string `query:"cursor"`
}

type RangeRequest struct {
	From string `query:"from"`
	To   string `query:"to"`
}

type ListResponse struct {
	Bookings   []Booking `json:"bookings"`
	NextCursor string    `json:"nextCursor"`
}

type ReasonRequest struct {
	Reason string `json:"reason"`
}

type SlotsRequest struct {
	From     string `query:"from"`
	To       string `query:"to"`
	Duration int    `query:"duration"`
}

type SlotsResponse struct {
	Slots     []time.Time    `json:"slots"`
	SeatsLeft map[string]int `json:"seatsLeft,omitempty"`
}

type BookRequest struct {
	Start    string            `json:"start"`
	Name     string            `json:"name"`
	Email    string            `json:"email"`
	Phone    string            `json:"phone"`
	Notes    string            `json:"notes"`
	Answers  map[string]string `json:"answers"`
	Guests   []string          `json:"guests"`
	TimeZone string            `json:"timeZone"`
	Location string            `json:"location"`
	Duration int               `json:"duration"`
	Addons   []string          `json:"addons"`
}

type BookResponse struct {
	UID         string    `json:"uid"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Hosts       []string  `json:"hosts"`
	LocationURL string    `json:"locationUrl"`
	Status      string    `json:"status"`
	CheckoutURL string    `json:"checkoutUrl,omitempty"`
}

type GuestAttendee struct {
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
}

type GuestLink struct {
	Slug   string `json:"slug"`
	Handle string `json:"handle"`
}

type GuestLocation struct {
	Kind    string `json:"kind"`
	Address string `json:"address"`
	URL     string `json:"url"`
}

type GuestBooking struct {
	UID                 string         `json:"uid"`
	Title               string         `json:"title"`
	Start               time.Time      `json:"start"`
	End                 time.Time      `json:"end"`
	JoinFrom            time.Time      `json:"joinFrom"`
	JoinUntil           time.Time      `json:"joinUntil"`
	Status              string         `json:"status"`
	Attendee            GuestAttendee  `json:"attendee"`
	Notes               string         `json:"notes"`
	Hosts               []string       `json:"hosts"`
	Link                *GuestLink     `json:"link"`
	Location            *GuestLocation `json:"location"`
	CancelReason        string         `json:"cancelReason"`
	CanCancel           bool           `json:"canCancel"`
	Addons              []repo.Addon   `json:"addons"`
	Payment             *PaymentInfo   `json:"payment"`
	OtherGuests         []string       `json:"otherGuests"`
	ConfirmationTitle   string         `json:"confirmationTitle"`
	ConfirmationMessage string         `json:"confirmationMessage"`
}

type PublicSocial struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type PublicHost struct {
	Name     string         `json:"name"`
	Handle   string         `json:"handle"`
	Picture  string         `json:"picture"`
	Headline string         `json:"headline"`
	Bio      string         `json:"bio"`
	Location string         `json:"location"`
	Website  string         `json:"website"`
	Socials  []PublicSocial `json:"socials"`
	TimeZone string         `json:"timeZone"`
}

type PublicEventType struct {
	ID                string          `json:"id"`
	Title             string          `json:"title"`
	Slug              string          `json:"slug"`
	Description       string          `json:"description"`
	DurationMinutes   int             `json:"durationMinutes"`
	DurationOptions   []int           `json:"durationOptions"`
	Location          string          `json:"location"`
	LocationAddress   string          `json:"locationAddress"`
	LocationOptions   []string        `json:"locationOptions"`
	Price             *PublicPrice    `json:"price"`
	Seats             *PublicSeats    `json:"seats"`
	Addons            []repo.Addon    `json:"addons"`
	Questions         []repo.Question `json:"questions"`
	Confirmation      string          `json:"confirmationMessage"`
	ConfirmationTitle string          `json:"confirmationTitle"`
}

type PublicProfile struct {
	Host  PublicHost        `json:"host"`
	Links []PublicEventType `json:"links"`
}

type PublicUserLink struct {
	Host PublicHost      `json:"host"`
	Link PublicEventType `json:"link"`
}

type JoinRequest struct {
	Name string `json:"name"`
}

type JoinResponse struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}
