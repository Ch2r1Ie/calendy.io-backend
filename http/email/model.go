package email

import (
	"encoding/base64"
	"strconv"
	"strings"
)

type Message struct {
	To          string
	Subject     string
	Text        string
	HTML        string
	Attachments []Attachment
}

type Attachment struct {
	Filename    string
	ContentType string
	Content     []byte
}

type sendRequest struct {
	To          string           `json:"to"`
	From        string           `json:"from"`
	Subject     string           `json:"subject"`
	Text        string           `json:"text"`
	HTML        string           `json:"html,omitempty"`
	Attachments []sendAttachment `json:"attachments,omitempty"`
}

type sendAttachment struct {
	Content     string `json:"content"`
	Filename    string `json:"filename"`
	Type        string `json:"type"`
	Disposition string `json:"disposition"`
}

type sendResponse struct {
	Success bool       `json:"success"`
	Errors  []apiError `json:"errors"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (r sendResponse) errorCodes() string {
	parts := make([]string, 0, len(r.Errors))

	for _, e := range r.Errors {
		parts = append(parts, strconv.Itoa(e.Code)+" "+e.Message)
	}

	return strings.Join(parts, ", ")
}

func toSendAttachments(in []Attachment) []sendAttachment {
	if len(in) == 0 {
		return nil
	}

	out := make([]sendAttachment, 0, len(in))

	for _, a := range in {
		out = append(out, sendAttachment{
			Content:     base64.StdEncoding.EncodeToString(a.Content),
			Filename:    a.Filename,
			Type:        a.ContentType,
			Disposition: dispositionAttachment,
		})
	}

	return out
}
