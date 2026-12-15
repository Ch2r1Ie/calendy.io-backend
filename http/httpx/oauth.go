package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"golang.org/x/oauth2"
)

func Exchange(ctx context.Context, c *resty.Client, cfg *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.GetClient())
	var opts []oauth2.AuthCodeOption

	if verifier != "" {
		opts = append(opts, oauth2.VerifierOption(verifier))
	}

	started := time.Now()
	tok, err := cfg.Exchange(ctx, code, opts...)
	logToken(ctx, "exchange", cfg, started, err)

	if err != nil {
		var re *oauth2.RetrieveError

		if errors.As(err, &re) && (re.Response == nil || re.Response.StatusCode < http.StatusInternalServerError) {
			return nil, ErrRejected
		}

		return nil, redact(err)
	}

	if tok == nil || tok.AccessToken == "" {
		return nil, ErrRejected
	}

	return tok, nil
}

func Refresh(ctx context.Context, c *resty.Client, cfg *oauth2.Config, refreshToken string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.GetClient())
	token := &oauth2.Token{RefreshToken: refreshToken}
	started := time.Now()
	tok, err := cfg.TokenSource(ctx, token).Token()
	logToken(ctx, "refresh", cfg, started, err)

	if err != nil {
		var re *oauth2.RetrieveError

		if errors.As(err, &re) && (re.ErrorCode == "invalid_grant" || (re.Response != nil && re.Response.StatusCode == http.StatusUnauthorized)) {
			return nil, ErrUnauthorized
		}

		return nil, redact(err)
	}

	return tok, nil
}

func logToken(ctx context.Context, grant string, cfg *oauth2.Config, started time.Time, err error) {
	attrs := []slog.Attr{
		slog.String("method", http.MethodPost),
		slog.String("url", loggableURL(cfg.Endpoint.TokenURL)),
		slog.String("grant", grant),
		slog.String("duration", time.Since(started).Round(time.Millisecond).String()),
	}

	if err == nil {
		slog.LogAttrs(ctx, slog.LevelInfo, "RESPONSE", append(attrs, slog.Int("status", http.StatusOK))...)

		return
	}

	var re *oauth2.RetrieveError

	if errors.As(err, &re) && re.Response != nil {
		attrs = append(attrs, slog.Int("status", re.Response.StatusCode), slog.String("error_code", re.ErrorCode))
	} else {
		attrs = append(attrs, slog.Int("status", 0), slog.String("error", redact(err).Error()))
	}

	slog.LogAttrs(ctx, slog.LevelError, "RESPONSE", attrs...)
}
