package httpx

import (
	"context"
	"errors"
	"net/http"

	"golang.org/x/oauth2"
)

func Exchange(ctx context.Context, c *http.Client, cfg *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c)
	var opts []oauth2.AuthCodeOption

	if verifier != "" {
		opts = append(opts, oauth2.VerifierOption(verifier))
	}

	tok, err := cfg.Exchange(ctx, code, opts...)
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

func Refresh(ctx context.Context, c *http.Client, cfg *oauth2.Config, refreshToken string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c)
	token := &oauth2.Token{RefreshToken: refreshToken}
	tok, err := cfg.TokenSource(ctx, token).Token()
	if err != nil {
		var re *oauth2.RetrieveError

		if errors.As(err, &re) && (re.ErrorCode == "invalid_grant" || (re.Response != nil && re.Response.StatusCode == http.StatusUnauthorized)) {
			return nil, ErrUnauthorized
		}

		return nil, redact(err)
	}

	return tok, nil
}
