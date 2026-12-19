package integration

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/integrations"
)

type Service struct {
	repo        repo.IntegrationRepository
	providers   map[string]integrations.Client
	signer      app.StateSigner
	tokenKey    []byte
	frontendURL string
	now         func() time.Time
}

func NewService(r repo.IntegrationRepository, providers map[string]integrations.Client, stateKey, tokenKey []byte, frontendURL string, now func() time.Time) *Service {
	return &Service{repo: r, providers: providers, signer: app.NewStateSigner(stateKey, "integration"), tokenKey: tokenKey, frontendURL: frontendURL, now: now}
}

func (s *Service) configured(provider string) bool {
	return s.providers[provider] != nil && len(s.tokenKey) == 32
}

func mapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repo.ErrNotFound):
		return &app.Err_NotFound
	}

	slog.ErrorContext(context.Background(), "integration failed", app.ErrAttr(err))
	return &app.Err_Technical
}

func (s *Service) List(ctx context.Context, userID int64) (ConnectionsResponse, error) {
	rows, err := s.repo.IntegrationConnections(ctx, userID)
	if err != nil {
		return ConnectionsResponse{}, mapError(err)
	}

	out := ConnectionsResponse{Available: []string{}, Connections: []Connection{}}

	for _, provider := range supportedProviders {
		if s.configured(provider) {
			out.Available = append(out.Available, provider)
		}
	}

	out.Available = append(out.Available, providerLiveKit)

	for _, row := range rows {
		account := row.AccountName
		if row.Provider == "stripe" {
			account = ""
		}

		out.Connections = append(out.Connections, Connection{Provider: row.Provider, Account: account, Status: row.Status})
	}

	return out, nil
}

func (s *Service) Start(userID int64, provider string) (authURL, cookie string, err error) {
	if !s.configured(provider) {
		return "", "", &app.Err_NotFound
	}

	st := state{UserID: userID, Provider: provider, Nonce: app.RandomToken(32), Verifier: app.RandomToken(32)}
	cookie, err = s.signer.Seal(st, s.now().Add(stateTTL))
	if err != nil {
		return "", "", mapError(err)
	}

	authURL, err = s.providers[provider].AuthURL(st.Nonce, st.Verifier)
	if err != nil {
		return "", "", mapError(err)
	}

	return authURL, cookie, nil
}

func (s *Service) Callback(ctx context.Context, provider, code, oauthError, nonce, cookie string) string {
	dest := strings.TrimRight(s.frontendURL, "/") + "/apps/" + url.PathEscape(provider)

	switch {
	case oauthError == "access_denied":
		return dest + "?error=denied"
	case oauthError != "" || s.connect(ctx, provider, code, nonce, cookie) != nil:
		return dest + "?error=failed"
	}

	return dest + "?connected=1"
}

func (s *Service) connect(ctx context.Context, provider, code, nonce, cookie string) error {
	var st state

	if !s.signer.Open(cookie, s.now(), &st) || st.UserID <= 0 || st.Provider != provider || st.Nonce == "" || !app.Equal([]byte(st.Nonce), []byte(nonce)) || code == "" {
		return &app.Err_InvalidRequest
	}

	if !s.configured(provider) {
		return &app.Err_NotFound
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	grant, err := s.providers[provider].Exchange(ctx, code, st.Verifier)
	if err != nil {
		return mapError(err)
	}

	return s.store(ctx, st.UserID, provider, grant)
}

func (s *Service) store(ctx context.Context, userID int64, provider string, grant integrations.Grant) error {
	encrypted, err := s.seal(grant)
	if err != nil {
		return err
	}

	connection := repo.IntegrationConnection{UserID: userID, Provider: provider, AccountID: grant.AccountID, AccountName: grant.AccountName, CredentialsEnc: encrypted, Status: statusConnected, UpdatedAt: s.now().UTC()}

	return s.repo.SaveIntegrationConnection(ctx, connection)
}

// Adopt saves the Microsoft refresh token received at sign-in as the Teams connection, so the
// user does not have to connect the same account again. It does nothing when already connected.
func (s *Service) Adopt(ctx context.Context, userID int64, provider, refreshToken string) (bool, error) {
	if provider != providerTeams || !s.configured(provider) {
		return false, &app.Err_NotFound
	}

	if refreshToken == "" {
		return false, &app.Err_InvalidRequest
	}

	if row, err := s.repo.IntegrationConnection(ctx, userID, provider); err == nil && row.Status == statusConnected {
		return false, nil
	} else if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return false, mapError(err)
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	grant, err := s.providers[provider].Adopt(ctx, refreshToken)
	if err != nil {
		slog.InfoContext(ctx, "sign-in tokens cannot be used for the meeting connection", app.ErrAttr(err), slog.String("provider", provider))
		return false, &app.Err_CalendarAuth
	}

	if err := s.store(ctx, userID, provider, grant); err != nil {
		return false, mapError(err)
	}

	return true, nil
}

func (s *Service) seal(grant integrations.Grant) ([]byte, error) {
	raw, err := json.Marshal(grant)
	if err != nil {
		return nil, err
	}

	return app.Encrypt(s.tokenKey, raw)
}

func (s *Service) Disconnect(ctx context.Context, userID int64, provider string) error {
	if !slices.Contains(supportedProviders, provider) {
		return &app.Err_NotFound
	}

	return mapError(s.repo.DeleteIntegrationConnection(ctx, userID, provider))
}
