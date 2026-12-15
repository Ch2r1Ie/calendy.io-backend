package repo

import (
	"context"
	"errors"
	"strconv"
	"time"
)

type BookingLookup interface {
	BookingByUID(ctx context.Context, uid string) (BookingView, error)
	BookingHosts(ctx context.Context, bookingIDs []int64) ([]BookingHost, error)
}

type BookingRepository interface {
	BookingLookup
	HostBookings(ctx context.Context, userID int64, q BookingQuery) ([]BookingView, error)
	HostBooking(ctx context.Context, userID, id int64) (BookingView, error)
	SetBookingStatus(ctx context.Context, userID, id int64, from string, to string, reason string, now time.Time) error
	HostBusy(ctx context.Context, userIDs []int64, from, to time.Time) ([]Busy, error)
	AddBooking(ctx context.Context, b TblBooking, hostID int64, buffer Buffer, guard BookingGuard) (TblBooking, error)
	AddBookingSeries(ctx context.Context, bs []TblBooking, hostID int64, buffer Buffer, guard SeriesGuard) ([]TblBooking, error)
	CancelSeries(ctx context.Context, seriesUID, reason string, now time.Time) ([]TblBooking, error)
	CancelBookingByUID(ctx context.Context, uid, reason string, now time.Time) error
	SetBookingMeetingURL(ctx context.Context, id int64, url string, now time.Time) error
}

var _ BookingRepository = (*Repo)(nil)

const bookingColumns = "b.id, b.uid, b.title, b.event_type_id, b.start_at, b.end_at, b.status," +
	" b.attendee_name, b.attendee_email, b.attendee_time_zone, b.attendee_phone, b.notes, b.answers, b.guest_emails, b.meeting_url, b.location_option, b.cancel_reason, b.series_uid, b.series_index, b.series_total, b.addons, b.addons_cents, COALESCE(b.pass_id, 0), b.created_at, b.updated_at"

const activeHostBookings = " FROM bookings b JOIN event_types h ON h.id = b.event_type_id WHERE h.user_id = ANY($1) AND b.status <> 'canceled'"

const bookingViewJoins = " JOIN event_types e ON e.id = b.event_type_id JOIN users eu ON eu.id = e.user_id"

const bookingViewFrom = " FROM bookings b" + bookingViewJoins

const bookingViewColumns = bookingColumns + ", e.slug," +
	" COALESCE(NULLIF(b.location_option->>'type', ''), e.location)," +
	" CASE WHEN b.location_option ? 'type' THEN COALESCE(b.location_option->>'address', '') ELSE e.location_address END," +
	" CASE WHEN b.location_option ? 'type' THEN COALESCE(b.location_option->>'url', '') ELSE e.location_url END, eu.handle, e.confirmation_title, e.confirmation_message"

func (r *Repo) HostBookings(ctx context.Context, userID int64, q BookingQuery) ([]BookingView, error) {
	where := " WHERE e.user_id = $1"
	args := []any{userID}

	switch q.Tab {
	case BookingTabUpcoming:
		where += " AND b.status <> 'canceled' AND b.end_at >= $2"
		args = append(args, q.Now)
	case BookingTabUnconfirmed:
		where += " AND b.status = 'unconfirmed' AND b.end_at >= $2"
		args = append(args, q.Now)
	case BookingTabPast:
		where += " AND b.status <> 'canceled' AND b.end_at < $2"
		args = append(args, q.Now)
	case BookingTabCanceled:
		where += " AND b.status = 'canceled'"
	case BookingTabRange:
		where += " AND b.status <> 'canceled' AND b.start_at < $2 AND b.end_at > $3"
		args = append(args, q.To, q.From)
	default:
		return nil, errors.New("repo: unknown booking tab")
	}

	order := " ORDER BY b.start_at, b.id"

	if q.Descending {
		order = " ORDER BY b.start_at DESC, b.id DESC"
	}

	if q.AfterStart != nil {
		op := ">"

		if q.Descending {
			op = "<"
		}

		where += " AND (b.start_at, b.id) " + op + " ($" + strconv.Itoa(len(args)+1) + ", $" + strconv.Itoa(len(args)+2) + ")"
		args = append(args, *q.AfterStart, q.AfterID)
	}

	args = append(args, q.Limit)

	return queryAll(ctx, r.q, scanBookingView,
		"SELECT "+bookingViewColumns+bookingViewFrom+where+order+" LIMIT $"+strconv.Itoa(len(args)),
		args...,
	)
}

func (r *Repo) HostBooking(ctx context.Context, userID, id int64) (BookingView, error) {
	return queryOne(ctx, r.q, scanBookingView,
		"SELECT "+bookingViewColumns+bookingViewFrom+" WHERE e.user_id = $1 AND b.id = $2",
		userID, id,
	)
}

func (r *Repo) BookingHosts(ctx context.Context, bookingIDs []int64) ([]BookingHost, error) {
	if len(bookingIDs) == 0 {
		return nil, nil
	}

	return queryAll(ctx, r.q, scanBookingHost,
		"SELECT b.id, u.id, u.name, u.email, u.time_zone FROM bookings b JOIN event_types e ON e.id = b.event_type_id JOIN users u ON u.id = e.user_id"+
			" WHERE b.id = ANY($1) ORDER BY b.id",
		bookingIDs,
	)
}

func (r *Repo) SetBookingStatus(ctx context.Context, userID, id int64, from string, to string, reason string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE bookings b SET status = $1, cancel_reason = $2, updated_at = $3"+
			" WHERE b.id = $4 AND b.status = $5 AND b.end_at > $3"+
			" AND EXISTS (SELECT 1 FROM event_types e WHERE e.id = b.event_type_id AND e.user_id = $6)",
		to, reason, now, id, from, userID,
	))
}

func (r *Repo) HostBusy(ctx context.Context, userIDs []int64, from, to time.Time) ([]Busy, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	return queryAll(ctx, r.q, scanBusy,
		"SELECT h.user_id, b.start_at, b.end_at, b.event_type_id"+activeHostBookings+" AND b.start_at < $3 AND b.end_at > $2",
		userIDs, from, to,
	)
}

func (r *Repo) AddBooking(ctx context.Context, b TblBooking, hostID int64, buffer Buffer, guard BookingGuard) (TblBooking, error) {
	err := r.Transaction(ctx, func(tx *Repo) error {
		if _, err := tx.q.ExecContext(ctx,
			"SELECT id FROM users WHERE id = $1 FOR UPDATE", hostID,
		); err != nil {
			return err
		}

		_, err := tx.sameBooking(ctx, b)
		if err == nil {
			return ErrSlotTaken
		}

		if !errors.Is(err, ErrNotFound) {
			return err
		}

		if b.PassID != 0 {
			if err := tx.passHasCredit(ctx, b.PassID, b.CreatedAt); err != nil {
				return err
			}
		}

		busy, err := tx.HostBusy(ctx, []int64{hostID}, b.StartAt.Add(-buffer.Before), b.EndAt.Add(buffer.After))
		if err != nil {
			return err
		}

		if err := guard(busy); err != nil {
			return err
		}

		return tx.insertBooking(ctx, &b)
	})

	if err != nil {
		return TblBooking{}, translate(err)
	}

	return b, nil
}

func (r *Repo) insertBooking(ctx context.Context, b *TblBooking) error {
	if err := r.q.QueryRowContext(ctx,
		"INSERT INTO bookings (uid, title, event_type_id, start_at, end_at, status, attendee_name, attendee_email,"+
			" attendee_time_zone, notes, created_at, updated_at, location_option, attendee_phone, answers, guest_emails, series_uid, series_index, series_total, addons, addons_cents, pass_id)"+
			" VALUES ($1, $2, $11, $3, $4, $5, $6, $7, $8, $9, $10, $10, COALESCE($12::jsonb, '{}'::jsonb), $13, COALESCE($14::jsonb, '[]'::jsonb), COALESCE($15::jsonb, '[]'::jsonb), $16, $17, $18, COALESCE($19::jsonb, '[]'::jsonb), $20, NULLIF($21::bigint, 0)) RETURNING id",
		b.UID, b.Title, b.StartAt, b.EndAt, b.Status, b.AttendeeName, b.AttendeeEmail,
		b.AttendeeTimeZone, b.Notes, b.CreatedAt, b.EventTypeID, b.LocationOption, b.AttendeePhone, b.Answers, b.GuestEmails,
		b.SeriesUID, b.SeriesIndex, b.SeriesTotal, b.Addons, b.AddonsCents, b.PassID,
	).Scan(&b.ID); err != nil {
		return err
	}

	b.UpdatedAt = b.CreatedAt
	return nil
}

func (r *Repo) AddBookingSeries(ctx context.Context, bs []TblBooking, hostID int64, buffer Buffer, guard SeriesGuard) ([]TblBooking, error) {
	out := make([]TblBooking, len(bs))
	copy(out, bs)

	err := r.Transaction(ctx, func(tx *Repo) error {
		if _, err := tx.q.ExecContext(ctx,
			"SELECT id FROM users WHERE id = $1 FOR UPDATE", hostID,
		); err != nil {
			return err
		}

		if len(out) > 0 {
			if _, err := tx.sameBooking(ctx, out[0]); err == nil {
				return ErrSlotTaken
			} else if !errors.Is(err, ErrNotFound) {
				return err
			}
		}

		for i := range out {
			busy, err := tx.HostBusy(ctx, []int64{hostID}, out[i].StartAt.Add(-buffer.Before), out[i].EndAt.Add(buffer.After))
			if err != nil {
				return err
			}

			if err := guard(i, busy); err != nil {
				return err
			}

			if err := tx.insertBooking(ctx, &out[i]); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return nil, translate(err)
	}

	return out, nil
}

func (r *Repo) CancelSeries(ctx context.Context, seriesUID, reason string, now time.Time) ([]TblBooking, error) {
	if seriesUID == "" {
		return nil, nil
	}

	return queryAll(ctx, r.q, scanBooking,
		"UPDATE bookings b SET status = $1, cancel_reason = $2, updated_at = $3"+
			" WHERE b.series_uid = $4 AND b.status <> $1 AND b.end_at > $3 RETURNING "+bookingColumns,
		BookingCanceled, reason, now, seriesUID,
	)
}

func (r *Repo) BookingByUID(ctx context.Context, uid string) (BookingView, error) {
	return queryOne(ctx, r.q, scanBookingView,
		"SELECT "+bookingViewColumns+" FROM bookings b"+bookingViewJoins+" WHERE b.uid = $1",
		uid,
	)
}

func (r *Repo) CancelBookingByUID(ctx context.Context, uid, reason string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE bookings SET status = $1, cancel_reason = $2, updated_at = $3"+
			" WHERE uid = $4 AND status <> $1 AND end_at > $3",
		BookingCanceled, reason, now, uid,
	))
}

func (r *Repo) SetBookingMeetingURL(ctx context.Context, id int64, url string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx, "UPDATE bookings SET meeting_url = $2, updated_at = $3 WHERE id = $1", id, url, now))
}

func (r *Repo) sameBooking(ctx context.Context, b TblBooking) (TblBooking, error) {
	return queryOne(ctx, r.q, scanBooking,
		"SELECT "+bookingColumns+" FROM bookings b WHERE b.event_type_id = $3 AND b.start_at = $1 AND b.end_at = $4"+
			" AND lower(b.attendee_email) = lower($2) AND b.status <> 'canceled' LIMIT 1",
		b.StartAt, b.AttendeeEmail, b.EventTypeID, b.EndAt,
	)
}

func scanBusy(s scanner, b *Busy) error {
	return s.Scan(&b.UserID, &b.StartAt, &b.EndAt, &b.EventTypeID)
}

func scanBookingHost(s scanner, h *BookingHost) error {
	return s.Scan(&h.BookingID, &h.UserID, &h.Name, &h.Email, &h.TimeZone)
}

func scanBooking(s scanner, b *TblBooking) error {
	return s.Scan(&b.ID, &b.UID, &b.Title, &b.EventTypeID, &b.StartAt, &b.EndAt, &b.Status,
		&b.AttendeeName, &b.AttendeeEmail, &b.AttendeeTimeZone, &b.AttendeePhone, &b.Notes, &b.Answers, &b.GuestEmails, &b.MeetingURL, &b.LocationOption, &b.CancelReason, &b.SeriesUID, &b.SeriesIndex, &b.SeriesTotal, &b.Addons, &b.AddonsCents, &b.PassID, &b.CreatedAt, &b.UpdatedAt)
}

func scanBookingView(s scanner, v *BookingView) error {
	b := &v.Booking
	return s.Scan(&b.ID, &b.UID, &b.Title, &b.EventTypeID, &b.StartAt, &b.EndAt, &b.Status,
		&b.AttendeeName, &b.AttendeeEmail, &b.AttendeeTimeZone, &b.AttendeePhone, &b.Notes, &b.Answers, &b.GuestEmails, &b.MeetingURL, &b.LocationOption, &b.CancelReason, &b.SeriesUID, &b.SeriesIndex, &b.SeriesTotal, &b.Addons, &b.AddonsCents, &b.PassID, &b.CreatedAt, &b.UpdatedAt,
		&v.LinkSlug, &v.Location, &v.LocationAddress, &v.LocationURL, &v.HostHandle, &v.ConfirmationTitle, &v.ConfirmationMessage)
}
