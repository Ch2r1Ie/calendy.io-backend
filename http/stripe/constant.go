package stripe

import "time"

const (
	apiBaseURL         = "https://api.stripe.com"
	requestTimeout     = 15 * time.Second
	signatureTolerance = 5 * time.Minute

	EventCheckoutCompleted = "checkout.session.completed"
	EventCheckoutExpired   = "checkout.session.expired"
	EventAsyncPaymentPaid  = "checkout.session.async_payment_succeeded"
	EventInvoicePaid       = "invoice.paid"
	EventSubDeleted        = "customer.subscription.deleted"

	SessionComplete = "complete"
	SessionExpired  = "expired"
	PaymentPaid     = "paid"
)
