package repo

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

const (
	BookingAccepted    = "accepted"
	BookingUnconfirmed = "unconfirmed"
	BookingCanceled    = "canceled"
	BookingAwaitingPay = "awaiting-payment"

	BookingTabUpcoming    = "upcoming"
	BookingTabUnconfirmed = "unconfirmed"
	BookingTabPast        = "past"
	BookingTabCanceled    = "canceled"
	BookingTabRange       = "range"
)
