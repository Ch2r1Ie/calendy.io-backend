package repo

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestPostgresEventTypeSchedule(t *testing.T) {
	dsn := os.Getenv("CALENDY_TEST_DSN")
	if dsn == "" {
		t.Skip("CALENDY_TEST_DSN not set")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	r := New(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	var userID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO users (email, handle, created_at, updated_at) VALUES ('sched@b.co', 'schedhost', $1, $1) RETURNING id", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	weekly := []byte(`[[],[],[],[],[],[],[]]`)
	sched, err := r.AddSchedule(ctx, TblSchedule{UserID: userID, Name: "Evenings", TimeZone: "UTC", Weekly: weekly, Overrides: []byte(`[]`), CreatedAt: now, UpdatedAt: now}, 10)
	if err != nil {
		t.Fatal(err)
	}

	link := TblEventType{UserID: userID, Title: "Talk", Slug: "talk", DurationMinutes: 30, Kind: "personal", TimeZone: "UTC", Location: "in-person", LocationAddress: "Here", LocationOptions: []byte(`[]`), CreatedAt: now, UpdatedAt: now, ScheduleID: &sched.ID}
	created, err := r.AddEventType(ctx, link)
	if err != nil {
		t.Fatal(err)
	}

	got, err := r.EventType(ctx, userID, created.ID)
	if err != nil || got.ScheduleID == nil || *got.ScheduleID != sched.ID {
		t.Fatalf("schedule not saved on insert: %+v %v", got.ScheduleID, err)
	}

	created.ScheduleID = nil
	updated, err := r.UpdateEventType(ctx, created)
	if err != nil || updated.ScheduleID != nil {
		t.Fatalf("schedule not cleared on update: %+v %v", updated.ScheduleID, err)
	}

	updated.ScheduleID = &sched.ID
	if _, err := r.UpdateEventType(ctx, updated); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(ctx, "DELETE FROM schedules WHERE id = $1", sched.ID); err != nil {
		t.Fatal(err)
	}

	after, err := r.EventType(ctx, userID, created.ID)
	if err != nil || after.ScheduleID != nil {
		t.Fatalf("deleting the schedule should clear the link's schedule: %+v %v", after.ScheduleID, err)
	}
}

func TestPostgresAddAndReadBooking(t *testing.T) {
	dsn := os.Getenv("CALENDY_TEST_DSN")
	if dsn == "" {
		t.Skip("CALENDY_TEST_DSN not set")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	r := New(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	var userID, linkID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO users (email, handle, created_at, updated_at) VALUES ('book@b.co', 'bookhost', $1, $1) RETURNING id", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(ctx, "INSERT INTO event_types (user_id, title, slug, duration_minutes, kind, time_zone, location, location_options, created_at, updated_at) VALUES ($1, 'Talk', 'talk', 30, 'personal', 'UTC', 'google-meet', '[]', $2, $2) RETURNING id", userID, now).Scan(&linkID); err != nil {
		t.Fatal(err)
	}

	b := TblBooking{UID: "uid-1", Title: "Talk", EventTypeID: linkID, StartAt: now.Add(24 * time.Hour), EndAt: now.Add(25 * time.Hour), Status: BookingAccepted, AttendeeName: "Guest", AttendeeEmail: "g@b.co", AttendeeTimeZone: "UTC", CreatedAt: now}
	if _, err := r.AddBooking(ctx, b, userID, Buffer{}, func(busy []Busy) error { return nil }); err != nil {
		t.Fatal(err)
	}

	view, err := r.BookingByUID(ctx, "uid-1")
	if err != nil || view.Booking.UID != "uid-1" {
		t.Fatalf("booking not stored or readable: %v", err)
	}
}
