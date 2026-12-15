package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type PassView struct {
	TblPass
	Used int
}

func (p PassView) Left() int { return max(p.Credits-p.Used, 0) }

func (p TblPass) Usable(now time.Time) bool {
	if p.Status != PassActive {
		return false
	}

	switch p.Kind {
	case OfferMembership:
		return p.PeriodEnd != nil && now.Before(*p.PeriodEnd)
	default:
		return p.ExpiresAt == nil || now.Before(*p.ExpiresAt)
	}
}

func (p TblPass) AppliesTo(eventTypeID int64) bool {
	return linkListHas(p.EventTypeIDs, eventTypeID)
}

func (o TblOffer) AppliesTo(eventTypeID int64) bool {
	return linkListHas(o.EventTypeIDs, eventTypeID)
}

func linkListHas(raw []byte, id int64) bool {
	ids := ParseOfferLinks(raw)
	if len(ids) == 0 {
		return true
	}

	for _, x := range ids {
		if x == id {
			return true
		}
	}

	return false
}

type PassActivation struct {
	ExpiresAt      *time.Time
	PeriodStart    *time.Time
	PeriodEnd      *time.Time
	SubscriptionID string
	Payment        TblPassPayment
	Now            time.Time
}

type OfferRepository interface {
	Offers(ctx context.Context, userID int64) ([]TblOffer, error)
	Offer(ctx context.Context, userID, id int64) (TblOffer, error)
	AddOffer(ctx context.Context, o TblOffer) (TblOffer, error)
	UpdateOffer(ctx context.Context, o TblOffer) (TblOffer, error)
	DeleteOffer(ctx context.Context, userID, id int64) error
	HostPasses(ctx context.Context, userID int64) ([]PassView, error)
}

type PassStore interface {
	ActiveOffers(ctx context.Context, userID int64) ([]TblOffer, error)
	OfferByID(ctx context.Context, id int64) (TblOffer, error)
	AddPass(ctx context.Context, p TblPass) (TblPass, error)
	PassByCode(ctx context.Context, code string) (PassView, error)
	PassBySession(ctx context.Context, sessionID string) (PassView, error)
	PassBookings(ctx context.Context, passID int64) ([]TblBooking, error)
	ActivatePass(ctx context.Context, id int64, a PassActivation) (bool, error)
	ExpirePass(ctx context.Context, id int64, now time.Time) error
	RenewPass(ctx context.Context, account, subscriptionID string, start, end time.Time, pay TblPassPayment) (bool, error)
	EndPass(ctx context.Context, account, subscriptionID string, now time.Time) error
	MarkPassCancel(ctx context.Context, id int64, now time.Time) error
}

type PassLookup interface {
	PassByCode(ctx context.Context, code string) (PassView, error)
}

var (
	_ OfferRepository = (*Repo)(nil)
	_ PassStore       = (*Repo)(nil)
	_ PassLookup      = (*Repo)(nil)
)

const offerColumns = "o.id, o.user_id, o.kind, o.name, o.description, o.credits, o.price_cents, o.currency, o.valid_days, o.event_type_ids, o.active, o.created_at, o.updated_at"

func scanOffer(s scanner, o *TblOffer) error {
	return s.Scan(&o.ID, &o.UserID, &o.Kind, &o.Name, &o.Description, &o.Credits, &o.PriceCents, &o.Currency, &o.ValidDays, &o.EventTypeIDs, &o.Active, &o.CreatedAt, &o.UpdatedAt)
}

func (r *Repo) Offers(ctx context.Context, userID int64) ([]TblOffer, error) {
	return queryAll(ctx, r.q, scanOffer,
		"SELECT "+offerColumns+" FROM offers o WHERE o.user_id = $1 ORDER BY o.created_at DESC, o.id DESC", userID)
}

func (r *Repo) ActiveOffers(ctx context.Context, userID int64) ([]TblOffer, error) {
	return queryAll(ctx, r.q, scanOffer,
		"SELECT "+offerColumns+" FROM offers o WHERE o.user_id = $1 AND o.active ORDER BY o.kind, o.price_cents, o.id", userID)
}

func (r *Repo) Offer(ctx context.Context, userID, id int64) (TblOffer, error) {
	return queryOne(ctx, r.q, scanOffer,
		"SELECT "+offerColumns+" FROM offers o WHERE o.id = $1 AND o.user_id = $2", id, userID)
}

func (r *Repo) OfferByID(ctx context.Context, id int64) (TblOffer, error) {
	return queryOne(ctx, r.q, scanOffer,
		"SELECT "+offerColumns+" FROM offers o WHERE o.id = $1", id)
}

func (r *Repo) AddOffer(ctx context.Context, o TblOffer) (TblOffer, error) {
	err := r.q.QueryRowContext(ctx,
		"INSERT INTO offers (user_id, kind, name, description, credits, price_cents, currency, valid_days, event_type_ids, active, created_at, updated_at)"+
			" VALUES ($1, $2, $3, $4, $5, $6, $7, $8, COALESCE($9::jsonb, '[]'::jsonb), $10, $11, $11) RETURNING id",
		o.UserID, o.Kind, o.Name, o.Description, o.Credits, o.PriceCents, o.Currency, o.ValidDays, o.EventTypeIDs, o.Active, o.CreatedAt,
	).Scan(&o.ID)
	if err != nil {
		return TblOffer{}, translate(err)
	}

	o.UpdatedAt = o.CreatedAt

	return o, nil
}

func (r *Repo) UpdateOffer(ctx context.Context, o TblOffer) (TblOffer, error) {
	err := affectedOne(r.q.ExecContext(ctx,
		"UPDATE offers SET kind = $1, name = $2, description = $3, credits = $4, price_cents = $5, currency = $6, valid_days = $7,"+
			" event_type_ids = COALESCE($8::jsonb, '[]'::jsonb), active = $9, updated_at = $10 WHERE id = $11 AND user_id = $12",
		o.Kind, o.Name, o.Description, o.Credits, o.PriceCents, o.Currency, o.ValidDays, o.EventTypeIDs, o.Active, o.UpdatedAt, o.ID, o.UserID,
	))
	if err != nil {
		return TblOffer{}, translate(err)
	}

	return o, nil
}

func (r *Repo) DeleteOffer(ctx context.Context, userID, id int64) error {
	return affectedOne(r.q.ExecContext(ctx, "DELETE FROM offers WHERE id = $1 AND user_id = $2", id, userID))
}

const passColumns = "p.id, p.user_id, COALESCE(p.offer_id, 0), p.kind, p.offer_name, p.credits, p.price_cents, p.currency, p.event_type_ids, p.code, p.holder_name, p.holder_email," +
	" p.status, p.expires_at, p.period_start, p.period_end, p.cancel_at_period_end, p.stripe_account_id, p.checkout_session_id, p.checkout_url, p.stripe_subscription_id, p.created_at, p.updated_at," +
	" (SELECT count(*) FROM bookings b WHERE b.pass_id = p.id AND b.status <> 'canceled' AND (p.kind = 'package' OR p.period_start IS NULL OR b.created_at >= p.period_start))"

func scanPass(s scanner, v *PassView) error {
	return s.Scan(&v.ID, &v.UserID, &v.OfferID, &v.Kind, &v.OfferName, &v.Credits, &v.PriceCents, &v.Currency, &v.EventTypeIDs, &v.Code, &v.HolderName, &v.HolderEmail,
		&v.Status, &v.ExpiresAt, &v.PeriodStart, &v.PeriodEnd, &v.CancelAtPeriodEnd, &v.StripeAccountID, &v.CheckoutSessionID, &v.CheckoutURL, &v.StripeSubscriptionID, &v.CreatedAt, &v.UpdatedAt, &v.Used)
}

func (r *Repo) PassByCode(ctx context.Context, code string) (PassView, error) {
	return queryOne(ctx, r.q, scanPass, "SELECT "+passColumns+" FROM passes p WHERE p.code = $1", code)
}

func (r *Repo) PassBySession(ctx context.Context, sessionID string) (PassView, error) {
	return queryOne(ctx, r.q, scanPass, "SELECT "+passColumns+" FROM passes p WHERE p.checkout_session_id = $1", sessionID)
}

func (r *Repo) HostPasses(ctx context.Context, userID int64) ([]PassView, error) {
	return queryAll(ctx, r.q, scanPass,
		"SELECT "+passColumns+" FROM passes p WHERE p.user_id = $1 AND p.status IN ('active', 'canceled') ORDER BY p.created_at DESC, p.id DESC LIMIT 500", userID)
}

func (r *Repo) AddPass(ctx context.Context, p TblPass) (TblPass, error) {
	err := r.q.QueryRowContext(ctx,
		"INSERT INTO passes (user_id, offer_id, kind, offer_name, credits, price_cents, currency, event_type_ids, code, holder_name, holder_email, status,"+
			" stripe_account_id, checkout_session_id, checkout_url, created_at, updated_at)"+
			" VALUES ($1, NULLIF($2::bigint, 0), $3, $4, $5, $6, $7, COALESCE($8::jsonb, '[]'::jsonb), $9, $10, $11, $12, $13, $14, $15, $16, $16) RETURNING id",
		p.UserID, p.OfferID, p.Kind, p.OfferName, p.Credits, p.PriceCents, p.Currency, p.EventTypeIDs, p.Code, p.HolderName, p.HolderEmail, p.Status,
		p.StripeAccountID, p.CheckoutSessionID, p.CheckoutURL, p.CreatedAt,
	).Scan(&p.ID)
	if err != nil {
		return TblPass{}, translate(err)
	}

	p.UpdatedAt = p.CreatedAt

	return p, nil
}

func (r *Repo) PassBookings(ctx context.Context, passID int64) ([]TblBooking, error) {
	return queryAll(ctx, r.q, scanBooking,
		"SELECT "+bookingColumns+" FROM bookings b WHERE b.pass_id = $1 ORDER BY b.start_at DESC LIMIT 200", passID)
}

func (r *Repo) ActivatePass(ctx context.Context, id int64, a PassActivation) (bool, error) {
	done := false

	err := r.Transaction(ctx, func(tx *Repo) error {
		res, err := tx.q.ExecContext(ctx,
			"UPDATE passes SET status = 'active', expires_at = $1, period_start = $2, period_end = $3, stripe_subscription_id = $4, updated_at = $5"+
				" WHERE id = $6 AND status = 'pending'",
			a.ExpiresAt, a.PeriodStart, a.PeriodEnd, a.SubscriptionID, a.Now, id)
		if err != nil {
			return err
		}

		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return err
		}

		done = true

		return tx.addPassPayment(ctx, id, a.Payment)
	})
	if err != nil {
		return false, translate(err)
	}

	return done, nil
}

func (r *Repo) addPassPayment(ctx context.Context, passID int64, p TblPassPayment) error {
	_, err := r.q.ExecContext(ctx,
		"INSERT INTO pass_payments (pass_id, kind, invoice_id, payment_intent_id, amount_cents, currency, created_at)"+
			" VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING",
		passID, p.Kind, p.InvoiceID, p.PaymentIntentID, p.AmountCents, p.Currency, p.CreatedAt)

	return err
}

func (r *Repo) ExpirePass(ctx context.Context, id int64, now time.Time) error {
	_, err := r.q.ExecContext(ctx, "UPDATE passes SET status = 'expired', updated_at = $1 WHERE id = $2 AND status = 'pending'", now, id)

	return translate(err)
}

func (r *Repo) RenewPass(ctx context.Context, account, subscriptionID string, start, end time.Time, pay TblPassPayment) (bool, error) {
	found := false

	err := r.Transaction(ctx, func(tx *Repo) error {
		var id int64

		err := tx.q.QueryRowContext(ctx,
			"SELECT id FROM passes WHERE stripe_subscription_id = $1 AND kind = 'membership' AND ($2 = '' OR stripe_account_id = $2) FOR UPDATE", subscriptionID, account).Scan(&id)
		if errors.Is(translate(err), ErrNotFound) {
			return nil
		}

		if err != nil {
			return err
		}

		found = true

		if _, err := tx.q.ExecContext(ctx,
			"UPDATE passes SET period_start = $1, period_end = $2, status = 'active', updated_at = $3"+
				" WHERE id = $4 AND status IN ('active', 'canceled') AND (period_end IS NULL OR period_end < $2)",
			start, end, pay.CreatedAt, id); err != nil {
			return err
		}

		return tx.addPassPayment(ctx, id, pay)
	})
	if err != nil {
		return false, translate(err)
	}

	return found, nil
}

func (r *Repo) EndPass(ctx context.Context, account, subscriptionID string, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		"UPDATE passes SET status = 'canceled', cancel_at_period_end = true, updated_at = $1 WHERE stripe_subscription_id = $2 AND status = 'active' AND ($3 = '' OR stripe_account_id = $3)", now, subscriptionID, account)

	return translate(err)
}

func (r *Repo) MarkPassCancel(ctx context.Context, id int64, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE passes SET cancel_at_period_end = true, updated_at = $1 WHERE id = $2 AND status = 'active'", now, id))
}

func (r *Repo) passHasCredit(ctx context.Context, id int64, now time.Time) error {
	p, err := queryOne(ctx, r.q, scanPass, "SELECT "+passColumns+" FROM passes p WHERE p.id = $1", id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrPassExhausted
		}

		return err
	}

	if !p.Usable(now) || p.Left() == 0 {
		return ErrPassExhausted
	}

	return nil
}

func ParseOfferLinks(raw []byte) []int64 {
	out := []int64{}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return []int64{}
	}

	return out
}

func EncodeLinkIDs(ids []int64) []byte {
	if ids == nil {
		ids = []int64{}
	}

	b, err := json.Marshal(ids)
	if err != nil {
		return []byte("[]")
	}

	return b
}
