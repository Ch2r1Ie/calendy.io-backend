package integration

import (
	"backend/app"
	"context"
	"errors"
	"log/slog"

	"backend/db/repo"
)

func (s *Service) PaymentAccount(ctx context.Context, userID int64) (string, error) {
	if !s.configured(providerStripe) {
		return "", nil
	}

	row, err := s.repo.IntegrationConnection(ctx, userID, providerStripe)
	if errors.Is(err, repo.ErrNotFound) {
		return "", nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's payment account", app.ErrAttr(err), slog.Int64("user_id", userID))

		return "", err
	}

	if row.Status != statusConnected {
		return "", nil
	}

	return row.AccountID, nil
}
