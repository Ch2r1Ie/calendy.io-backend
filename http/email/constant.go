package email

import "time"

const (
	apiBaseURL = "https://api.cloudflare.com/client/v4"
	sendPath   = "/accounts/{accountID}/email/sending/send"

	requestTimeout = 10 * time.Second

	dispositionAttachment = "attachment"
)
