package event_type

import (
	"context"
	"errors"
	"testing"

	"backend/db/repo"
)

type scheduleRepo struct {
	repo.EventTypeRepository
	owned map[int64]int64 // schedule id -> owner
}

func (r scheduleRepo) Schedule(_ context.Context, userID, id int64) (repo.TblSchedule, error) {
	if r.owned[id] != userID {
		return repo.TblSchedule{}, repo.ErrNotFound
	}

	return repo.TblSchedule{ID: id, UserID: userID}, nil
}

func TestCheckScheduleResolvesOnlyTheOwnersSchedules(t *testing.T) {
	s := &Service{repo: scheduleRepo{owned: map[int64]int64{7: 1, 8: 2}}}
	ctx := context.Background()

	if id, err := s.checkSchedule(ctx, 1, ""); err != nil || id != nil {
		t.Fatalf("empty must mean the default schedule, got %v %v", id, err)
	}

	if id, err := s.checkSchedule(ctx, 1, "7"); err != nil || id == nil || *id != 7 {
		t.Fatalf("owner's own schedule must be accepted, got %v %v", id, err)
	}

	for _, raw := range []string{"8", "99", "abc", "-1", "0"} {
		if _, err := s.checkSchedule(ctx, 1, raw); err == nil {
			t.Fatalf("%q must be rejected", raw)
		} else if errors.Is(err, repo.ErrNotFound) {
			t.Fatalf("%q must map to an invalid request, not leak not-found: %v", raw, err)
		}
	}
}
