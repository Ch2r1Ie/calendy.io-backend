package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
)

type Sender interface {
	Send(ctx context.Context, m Message) error
}

func New(local bool, from, accountID, apiToken string) Sender {
	if local {
		return &logSender{}
	}

	return &cloudflareSender{
		client:    httpx.NewClient(requestTimeout),
		from:      from,
		accountID: accountID,
		apiToken:  apiToken,
	}
}

type logSender struct{}

func (s *logSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "email (local, not sent)",
		slog.String("subject", m.Subject),
		slog.String("text", m.Text),
		slog.Int("attachments", len(m.Attachments)),
	)
	return nil
}

type cloudflareSender struct {
	client    *resty.Client
	from      string
	accountID string
	apiToken  string
}

func (s *cloudflareSender) Send(ctx context.Context, m Message) error {
	if s.from == "" || s.accountID == "" || s.apiToken == "" {
		return errNotConfigured
	}

	var out sendResponse
	request := httpx.Request{
		Method: http.MethodPost,
		URL:    strings.Replace(apiBaseURL+sendPath, "{accountID}", s.accountID, 1),
		Bearer: s.apiToken,
		JSON: sendRequest{
			To:          m.To,
			From:        s.from,
			Subject:     m.Subject,
			Text:        m.Text,
			HTML:        m.HTML,
			Attachments: toSendAttachments(m.Attachments),
		},
	}

	err := httpx.Do(ctx, s.client, request, &out)

	var statusErr *httpx.StatusError

	if errors.As(err, &statusErr) {
		_ = json.Unmarshal(statusErr.Body, &out)
	}

	status := httpx.Status(err)
	slog.InfoContext(ctx, "email: cloudflare send",
		slog.Int("status", status),
		slog.Bool("success", out.Success),
		slog.String("errors", out.errorCodes()),
	)

	if status == http.StatusBadRequest {
		return fmt.Errorf("%w: %w", errSendFailed, ErrRejected)
	}

	if err != nil {
		return fmt.Errorf("%w: %v", errSendFailed, err)
	}

	if !out.Success {
		return fmt.Errorf("%w: errors %s", errSendFailed, out.errorCodes())
	}

	return nil
}
