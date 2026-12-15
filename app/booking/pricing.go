package booking

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"backend/app"
	"backend/db/repo"
)

func pickAddons(e repo.TblEventType, ids []string) ([]repo.Addon, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	offered := map[string]repo.Addon{}
	for _, a := range repo.ParseAddons(e.Addons) {
		offered[a.ID] = a
	}

	out := make([]repo.Addon, 0, len(ids))
	seen := map[string]bool{}

	for _, id := range ids {
		a, ok := offered[id]
		if !ok || seen[id] {
			return nil, &app.Err_InvalidRequest
		}

		seen[id] = true
		out = append(out, a)
	}

	return out, nil
}

func (s *Service) passFor(ctx context.Context, hostID int64, e repo.TblEventType, email, raw string, now time.Time) (int64, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return 0, nil
	}

	p, err := s.bookings.PassByCode(ctx, code)
	if errors.Is(err, repo.ErrNotFound) {
		return 0, &app.Err_PassInvalid
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to look up the guest's pass for the booking", app.ErrAttr(err), slog.Int64("host_id", hostID))

		return 0, err
	}

	if p.UserID != hostID || !strings.EqualFold(p.HolderEmail, strings.TrimSpace(email)) || !p.Usable(now) || !p.AppliesTo(e.ID) || p.Left() == 0 {
		return 0, &app.Err_PassInvalid
	}

	return p.ID, nil
}
