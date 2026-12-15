package repo

import (
	"context"
	"encoding/json"
	"time"
)

type EventTypeRepository interface {
	EventTypes(ctx context.Context, userID int64) ([]TblEventType, error)
	EventType(ctx context.Context, userID, id int64) (TblEventType, error)
	EventTypeBySlug(ctx context.Context, userID int64, slug string) (TblEventType, error)
	EventTypeSlugs(ctx context.Context, userID int64) ([]string, error)
	AddEventType(ctx context.Context, e TblEventType) (TblEventType, error)
	UpdateEventType(ctx context.Context, e TblEventType) (TblEventType, error)
	SetEventTypeHidden(ctx context.Context, userID, id int64, hidden bool, now time.Time) (TblEventType, error)
	DeleteEventType(ctx context.Context, userID, id int64) error
}

var _ EventTypeRepository = (*Repo)(nil)

const eventTypeColumns = "id, user_id, title, slug, description, duration_minutes, hidden, kind, time_zone, location, location_url, location_address, location_options, price_cents, currency, seats_per_slot, seats_show_attendees, seats_show_availability, questions, duration_options, min_notice_minutes, buffer_before_minutes, buffer_after_minutes, recurring_interval_weeks, recurring_max, addons, duration_prices, checkout_methods, checkout_title, checkout_message, checkout_image_url, date_rules, confirmation_message, confirmation_title, created_at, updated_at"

func (r *Repo) EventTypes(ctx context.Context, userID int64) ([]TblEventType, error) {
	return queryAll(ctx, r.q, scanEventType,
		"SELECT "+eventTypeColumns+" FROM event_types WHERE user_id = $1 ORDER BY created_at, id",
		userID,
	)
}

func (r *Repo) EventType(ctx context.Context, userID, id int64) (TblEventType, error) {
	return queryOne(ctx, r.q, scanEventType,
		"SELECT "+eventTypeColumns+" FROM event_types WHERE id = $1 AND user_id = $2",
		id, userID,
	)
}

func (r *Repo) EventTypeBySlug(ctx context.Context, userID int64, slug string) (TblEventType, error) {
	return queryOne(ctx, r.q, scanEventType,
		"SELECT "+eventTypeColumns+" FROM event_types WHERE user_id = $1 AND slug = $2",
		userID, slug,
	)
}

func (r *Repo) EventTypeSlugs(ctx context.Context, userID int64) ([]string, error) {
	return queryAll(ctx, r.q, scanString,
		"SELECT slug FROM event_types WHERE user_id = $1",
		userID,
	)
}

func (r *Repo) AddEventType(ctx context.Context, e TblEventType) (TblEventType, error) {
	err := r.q.QueryRowContext(ctx,
		"INSERT INTO event_types (user_id, title, slug, duration_minutes, hidden, kind, time_zone, location, location_url, location_address, location_options, created_at, updated_at,"+
			" price_cents, currency, seats_per_slot, seats_show_attendees, seats_show_availability, description, questions, duration_options,"+
			" min_notice_minutes, duration_prices, checkout_methods, checkout_title, checkout_message, checkout_image_url, date_rules, confirmation_message, confirmation_title, buffer_before_minutes, buffer_after_minutes, recurring_interval_weeks, recurring_max, addons)"+
			" VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, COALESCE($20::jsonb, '[]'::jsonb), COALESCE($21::jsonb, '[]'::jsonb),"+
			" $22, COALESCE($23::jsonb, '{}'::jsonb), COALESCE($24::jsonb, '[\"card\"]'::jsonb), $25, $26, $27, COALESCE($28::jsonb, '{}'::jsonb), $29, $30, $31, $32, $33, $34, COALESCE($35::jsonb, '[]'::jsonb)) RETURNING id",
		e.UserID, e.Title, e.Slug, e.DurationMinutes, e.Hidden, e.Kind, e.TimeZone, e.Location, e.LocationURL, e.LocationAddress, e.LocationOptions, e.CreatedAt, e.UpdatedAt,
		e.PriceCents, e.Currency, e.SeatsPerSlot, e.SeatsShowAttendees, e.SeatsShowAvailability, e.Description, e.Questions, e.DurationOptions,
		e.MinNoticeMinutes, e.DurationPrices, e.CheckoutMethods, e.CheckoutTitle, e.CheckoutMessage, e.CheckoutImageURL, e.DateRules, e.ConfirmationMessage, e.ConfirmationTitle,
		e.BufferBeforeMinutes, e.BufferAfterMinutes, e.RecurringIntervalWeeks, e.RecurringMax, e.Addons,
	).Scan(&e.ID)

	if err != nil {
		return TblEventType{}, translate(err)
	}

	return e, nil
}

func (r *Repo) UpdateEventType(ctx context.Context, e TblEventType) (TblEventType, error) {
	return queryOne(ctx, r.q, scanEventType,
		"UPDATE event_types SET title = $1, slug = $2, duration_minutes = $3, kind = $4, time_zone = $5, location = $6, location_url = $7, location_address = $8, location_options = $9,"+
			" price_cents = $10, currency = $11, seats_per_slot = $12, seats_show_attendees = $13, seats_show_availability = $14, updated_at = $15, description = $16, questions = COALESCE($17::jsonb, '[]'::jsonb), duration_options = COALESCE($18::jsonb, '[]'::jsonb),"+
			" min_notice_minutes = $19, duration_prices = COALESCE($20::jsonb, '{}'::jsonb), checkout_methods = COALESCE($21::jsonb, '[\"card\"]'::jsonb), checkout_title = $22, checkout_message = $23, checkout_image_url = $24, date_rules = COALESCE($25::jsonb, '{}'::jsonb), confirmation_message = $26, confirmation_title = $27, buffer_before_minutes = $28, buffer_after_minutes = $29, recurring_interval_weeks = $30, recurring_max = $31, addons = COALESCE($32::jsonb, '[]'::jsonb)"+
			" WHERE id = $33 AND user_id = $34 RETURNING "+eventTypeColumns,
		e.Title,
		e.Slug,
		e.DurationMinutes,
		e.Kind,
		e.TimeZone,
		e.Location,
		e.LocationURL,
		e.LocationAddress,
		e.LocationOptions,
		e.PriceCents,
		e.Currency,
		e.SeatsPerSlot,
		e.SeatsShowAttendees,
		e.SeatsShowAvailability,
		e.UpdatedAt,
		e.Description,
		e.Questions,
		e.DurationOptions,
		e.MinNoticeMinutes,
		e.DurationPrices,
		e.CheckoutMethods,
		e.CheckoutTitle,
		e.CheckoutMessage,
		e.CheckoutImageURL,
		e.DateRules,
		e.ConfirmationMessage,
		e.ConfirmationTitle,
		e.BufferBeforeMinutes,
		e.BufferAfterMinutes,
		e.RecurringIntervalWeeks,
		e.RecurringMax,
		e.Addons,
		e.ID,
		e.UserID,
	)
}

func (r *Repo) SetEventTypeHidden(ctx context.Context, userID, id int64, hidden bool, now time.Time) (TblEventType, error) {
	return queryOne(ctx, r.q, scanEventType,
		"UPDATE event_types SET hidden = $1, updated_at = $2 WHERE id = $3 AND user_id = $4 RETURNING "+eventTypeColumns,
		hidden, now, id, userID,
	)
}

func (r *Repo) DeleteEventType(ctx context.Context, userID, id int64) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM event_types WHERE id = $1 AND user_id = $2",
		id, userID,
	))
}

func scanEventType(s scanner, e *TblEventType) error {
	return s.Scan(&e.ID, &e.UserID, &e.Title, &e.Slug, &e.Description, &e.DurationMinutes, &e.Hidden, &e.Kind, &e.TimeZone, &e.Location, &e.LocationURL, &e.LocationAddress, &e.LocationOptions,
		&e.PriceCents, &e.Currency, &e.SeatsPerSlot, &e.SeatsShowAttendees, &e.SeatsShowAvailability, &e.Questions, &e.DurationOptions,
		&e.MinNoticeMinutes, &e.BufferBeforeMinutes, &e.BufferAfterMinutes, &e.RecurringIntervalWeeks, &e.RecurringMax, &e.Addons, &e.DurationPrices, &e.CheckoutMethods, &e.CheckoutTitle, &e.CheckoutMessage, &e.CheckoutImageURL, &e.DateRules, &e.ConfirmationMessage, &e.ConfirmationTitle,
		&e.CreatedAt, &e.UpdatedAt)
}

func ParseDurationOptions(raw []byte) []int {
	out := []int{}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return []int{}
	}

	return out
}

func ParseDurationPrices(raw []byte) map[int]int {
	out := map[int]int{}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[int]int{}
	}

	return out
}

func ParseCheckoutMethods(raw []byte) []string {
	out := []string{}
	if json.Unmarshal(raw, &out) != nil || len(out) == 0 {
		return []string{"card"}
	}

	return out
}

type DateRules struct {
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Only     []string `json:"only,omitempty"`
	TimeFrom string   `json:"timeFrom,omitempty"`
	TimeTo   string   `json:"timeTo,omitempty"`
}

func ParseDateRules(raw []byte) DateRules {
	var out DateRules
	if json.Unmarshal(raw, &out) != nil {
		return DateRules{}
	}

	return out
}
