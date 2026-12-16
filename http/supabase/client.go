package supabase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
)

type Client interface {
	Verify(ctx context.Context, token string) (Claims, error)
	VerifiedEmail(ctx context.Context, userID string) (string, error)
	HasVerifiedFactor(ctx context.Context, userID string) (bool, error)
	DeleteUser(ctx context.Context, userID string) error
}

type client struct {
	projectURL string
	issuer     string
	serviceKey string
	keys       *oidc.RemoteKeySet
	http       *resty.Client
	now        func() time.Time
}

func New(projectURL, serviceKey string, now func() time.Time) Client {
	base := strings.TrimRight(projectURL, "/")
	hc := httpx.NewClient(httpTimeout)
	ctx := oidc.ClientContext(context.Background(), hc.GetClient())

	return &client{
		projectURL: base,
		issuer:     base + authPath,
		serviceKey: serviceKey,
		keys:       oidc.NewRemoteKeySet(ctx, base+jwksPath),
		http:       hc,
		now:        now,
	}
}

func (c *client) Verify(ctx context.Context, token string) (Claims, error) {
	if token == "" || len(token) > maxTokenBytes {
		return Claims{}, ErrInvalidToken
	}

	payload, err := c.keys.VerifySignature(ctx, token)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}

	var raw rawClaims

	if err := json.Unmarshal(payload, &raw); err != nil {
		return Claims{}, ErrInvalidToken
	}

	if raw.Issuer != c.issuer || raw.Subject == "" || raw.Role != roleAuthenticated || raw.IsAnonymous ||
		!hasAudience(raw.Audience) || c.now().Unix() >= raw.Expiry {
		return Claims{}, ErrInvalidToken
	}

	out := Claims{
		Subject: raw.Subject,
		Name:    firstNonEmpty(raw.Metadata.FullName, raw.Metadata.Name),
		Picture: firstNonEmpty(raw.Metadata.AvatarURL, raw.Metadata.Picture),
		AAL:     raw.AAL,
	}

	for _, m := range raw.AMR {
		if !isSecondFactor(m.Method) || m.Timestamp <= 0 {
			continue
		}

		t := time.Unix(m.Timestamp, 0).UTC()
		if out.MFAAt == nil || t.After(*out.MFAAt) {
			out.MFAAt = &t
		}
	}

	return out, nil
}

func (c *client) VerifiedEmail(ctx context.Context, userID string) (string, error) {
	var u adminUser

	if err := c.admin(ctx, http.MethodGet, userID, &u); err != nil {
		return "", err
	}

	if u.EmailConfirmedAt == nil || strings.TrimSpace(u.Email) == "" {
		return "", ErrInvalidToken
	}

	return strings.TrimSpace(u.Email), nil
}

func (c *client) HasVerifiedFactor(ctx context.Context, userID string) (bool, error) {
	var u adminUser

	if err := c.admin(ctx, http.MethodGet, userID, &u); err != nil {
		return false, err
	}

	return slices.ContainsFunc(u.Factors, func(f factor) bool { return f.Status == factorVerified }), nil
}

func (c *client) DeleteUser(ctx context.Context, userID string) error {
	err := c.admin(ctx, http.MethodDelete, userID, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}

	return err
}

func (c *client) admin(ctx context.Context, method, userID string, result any) error {

	r := httpx.Request{
		Method: method,
		URL:    c.projectURL + adminUsersPath + url.PathEscape(userID),
		Bearer: c.serviceKey,
		Header: map[string]string{"apikey": c.serviceKey},
	}

	err := httpx.Do(ctx, c.http, r, result)
	switch status := httpx.Status(err); {
	case err == nil:
		return nil
	case status == http.StatusNotFound:
		return ErrNotFound
	case status != 0:
		return fmt.Errorf("supabase: admin %s failed: HTTP %d", method, status)
	}

	return fmt.Errorf("supabase: admin %s: %w", method, err)
}

func hasAudience(raw json.RawMessage) bool {
	var one string

	if json.Unmarshal(raw, &one) == nil {
		return one == audience
	}

	var many []string

	if json.Unmarshal(raw, &many) == nil {
		return slices.Contains(many, audience)
	}

	return false
}

func isSecondFactor(method string) bool {
	return method == "totp" || method == "phone" || method == "webauthn" || strings.HasPrefix(method, "mfa/")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}

	return ""
}
