package awsses

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type Sender interface {
	Send(ctx context.Context, m Message) error
}

// New returns a sender that only logs when local is true, otherwise one that sends through
// Amazon SES. When accessKeyID and secretAccessKey are both set they are used directly;
// otherwise the standard AWS chain applies (for example an instance role on EC2).
// Outside local mode it fails at startup when from or region is empty, or when only one
// of the two keys is set, so a misconfigured deploy never starts silently dropping mail.
func New(local bool, from, region, accessKeyID, secretAccessKey string) (Sender, error) {
	if local {
		return &logSender{}, nil
	}

	if from == "" {
		return nil, fmt.Errorf("%w: EMAIL_FROM is empty", errNotConfigured)
	}

	if region == "" {
		return nil, fmt.Errorf("%w: AWS_REGION is empty", errNotConfigured)
	}

	if (accessKeyID == "") != (secretAccessKey == "") {
		return nil, fmt.Errorf("%w: set both AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY, or neither", errNotConfigured)
	}

	opts := []func(*config.LoadOptions) error{config.WithRegion(region)}
	if accessKeyID != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")))
	}

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNotConfigured, err)
	}

	return &sesSender{from: from, client: sesv2.NewFromConfig(cfg)}, nil
}

type logSender struct{}

// Send logs metadata only: bodies carry booking-management links that act as access tokens.
func (s *logSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "email (local, not sent)",
		slog.String("subject", m.Subject),
		slog.Int("attachments", len(m.Attachments)),
	)
	return nil
}

type sesSender struct {
	from   string
	client *sesv2.Client
}

func (s *sesSender) Send(ctx context.Context, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	body := &types.Body{Text: content(m.Text)}
	if m.HTML != "" {
		body.Html = content(m.HTML)
	}

	out, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(s.from),
		Destination:      &types.Destination{ToAddresses: []string{m.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject:     content(m.Subject),
			Body:        body,
			Attachments: toSendAttachments(m.Attachments),
		}},
	})

	if err != nil {
		slog.InfoContext(ctx, "email: ses send failed", slog.String("error", err.Error()))

		var rejected *types.MessageRejected
		var badRequest *types.BadRequestException
		var domain *types.MailFromDomainNotVerifiedException

		if errors.As(err, &rejected) || errors.As(err, &badRequest) || errors.As(err, &domain) {
			return fmt.Errorf("%w: %w: %v", errSendFailed, ErrRejected, err)
		}

		return fmt.Errorf("%w: %v", errSendFailed, err)
	}

	slog.InfoContext(ctx, "email: ses send", slog.String("message-id", aws.ToString(out.MessageId)))

	return nil
}

func content(s string) *types.Content {
	return &types.Content{Data: aws.String(s), Charset: aws.String(charset)}
}
