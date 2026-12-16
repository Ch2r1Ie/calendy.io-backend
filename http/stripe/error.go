package stripe

import "errors"

var (
	errStripe    = errors.New("stripe request failed")
	errSignature = errors.New("stripe signature invalid")

	errAlreadyRefunded = errors.New("stripe payment already refunded")
)
