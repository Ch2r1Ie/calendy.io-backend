package booking

import (
	"context"
	"testing"

	"backend/db/repo"
)

type scheduleStore struct {
	repo.ScheduleRepository
	byID     map[int64]repo.TblSchedule
	defaults []repo.TblSchedule
}

func (r scheduleStore) Schedule(_ context.Context, userID, id int64) (repo.TblSchedule, error) {
	if s, ok := r.byID[id]; ok && s.UserID == userID {
		return s, nil
	}

	return repo.TblSchedule{}, repo.ErrNotFound
}

func (r scheduleStore) DefaultSchedules(context.Context, []int64) ([]repo.TblSchedule, error) {
	return r.defaults, nil
}

func TestLinkScheduleUsesPickedScheduleThenFallsBackToDefault(t *testing.T) {
	picked := repo.TblSchedule{ID: 5, UserID: 1, Name: "Evenings"}
	fallback := repo.TblSchedule{ID: 1, UserID: 1, Name: "Working hours", IsDefault: true}
	s := &Service{schedules: scheduleStore{byID: map[int64]repo.TblSchedule{5: picked}, defaults: []repo.TblSchedule{fallback}}}
	ctx := context.Background()
	id := int64(5)
	gone := int64(6)

	if got, ok, err := s.linkSchedule(ctx, 1, &id); err != nil || !ok || got.ID != 5 {
		t.Fatalf("picked schedule not used: %+v %v %v", got, ok, err)
	}

	if got, ok, err := s.linkSchedule(ctx, 1, nil); err != nil || !ok || got.ID != 1 {
		t.Fatalf("no pick must use the default: %+v %v %v", got, ok, err)
	}

	if got, ok, err := s.linkSchedule(ctx, 1, &gone); err != nil || !ok || got.ID != 1 {
		t.Fatalf("a deleted schedule must fall back to the default: %+v %v %v", got, ok, err)
	}

	if got, ok, err := s.linkSchedule(ctx, 2, &id); err != nil || !ok || got.ID != 1 {
		t.Fatalf("another user's schedule must never be used: %+v %v %v", got, ok, err)
	}

	empty := &Service{schedules: scheduleStore{}}
	if _, ok, err := empty.linkSchedule(ctx, 1, nil); err != nil || ok {
		t.Fatalf("no schedule at all must report not found: %v %v", ok, err)
	}
}
