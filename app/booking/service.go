package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type Store interface {
	repo.BookingRepository
	repo.PaymentRepository
	repo.PassLookup
}

type Payments struct {
	Accounts    paymentAccounts
	Gateway     stripe.Client
	FrontendURL string
	Passes      passEvents
}

type passEvents interface {
	Webhook(ctx context.Context, ev stripe.Event) error
}

type Service struct {
	schedules repo.ScheduleRepository
	bookings  Store
	people    repo.PublicProfileRepository
	notifier  notifier
	calendar  calendarSync
	video     meetings
	pay       Payments
	blockers  []BusyFunc
	now       func() time.Time
}

type BusyFunc func(ctx context.Context, userIDs []int64, from, to time.Time) ([]repo.Busy, error)

type notifier interface {
	BookingConfirmed(ctx context.Context, uid, meetingURL string)
	BookingCanceledByHost(ctx context.Context, uid string)
	BookingCanceledByGuest(ctx context.Context, uid string)
	SeriesConfirmed(ctx context.Context, uids []string)
	SeriesCanceled(ctx context.Context, uids []string, byHost bool)
}

func NewService(schedules repo.ScheduleRepository, bookings Store, people repo.PublicProfileRepository,
	n notifier, cal calendarSync, video meetings, pay Payments, blockers []BusyFunc, now func() time.Time) *Service {
	return &Service{schedules: schedules, bookings: bookings, people: people, notifier: n, calendar: cal,
		video: video, pay: pay, blockers: blockers, now: now}
}

func (s *Service) List(ctx context.Context, userID int64, req ListRequest) (ListResponse, error) {
	if !listTabs[req.Tab] {
		return ListResponse{}, &app.Err_InvalidRequest
	}

	s.expireUnpaid(ctx)
	q := repo.BookingQuery{
		Tab:        req.Tab,
		Now:        s.now().UTC(),
		Limit:      listPageSize + 1,
		Descending: req.Tab == repo.BookingTabPast || req.Tab == repo.BookingTabCanceled,
	}

	if req.Cursor != "" {
		start, id, ok := parseCursor(req.Cursor)
		if !ok {
			return ListResponse{}, &app.Err_InvalidRequest
		}

		q.AfterStart, q.AfterID = &start, id
	}

	rows, err := s.bookings.HostBookings(ctx, userID, q)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's bookings", app.ErrAttr(err), slog.Int64("user_id", userID))

		return ListResponse{}, err
	}

	next := ""

	if len(rows) > listPageSize {
		rows = rows[:listPageSize]
		last := rows[len(rows)-1].Booking
		next = strconv.FormatInt(last.StartAt.UnixNano(), 10) + "." + strconv.FormatInt(last.ID, 10)
	}

	return s.toList(ctx, userID, rows, next)
}

func (s *Service) Range(ctx context.Context, userID int64, req RangeRequest) (ListResponse, error) {
	from, to, err := parseSpan(req.From, req.To)
	if err != nil {
		return ListResponse{}, err
	}

	query := repo.BookingQuery{
		Tab:   repo.BookingTabRange,
		From:  from,
		To:    to,
		Limit: rangeLimit,
	}

	rows, err := s.bookings.HostBookings(ctx, userID, query)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's bookings for the date range", app.ErrAttr(err), slog.Int64("user_id", userID))

		return ListResponse{}, err
	}

	return s.toList(ctx, userID, rows, "")
}

func (s *Service) Cancel(ctx context.Context, userID, id int64, req ReasonRequest) (Booking, error) {
	if req.All {
		return s.cancelHostSeries(ctx, userID, id, req.Reason)
	}

	return s.changeStatus(ctx, userID, id, req.Reason, "", repo.BookingCanceled)
}

func (s *Service) cancelHostSeries(ctx context.Context, userID, id int64, reason string) (Booking, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		return Booking{}, &app.Err_InvalidRequest
	}

	current, err := s.bookings.HostBooking(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return Booking{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking to cancel its series", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Booking{}, err
	}

	if current.Booking.SeriesUID == "" {
		return s.changeStatus(ctx, userID, id, reason, "", repo.BookingCanceled)
	}

	if err := s.cancelSeries(ctx, current.Booking, reason, true); err != nil {
		return Booking{}, err
	}

	updated, err := s.bookings.HostBooking(ctx, userID, id)
	if err != nil {
		slog.ErrorContext(ctx, "failed to reload the booking after canceling its series", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Booking{}, err
	}

	return s.one(ctx, userID, updated)
}

func (s *Service) Confirm(ctx context.Context, userID, id int64) (Booking, error) {
	return s.changeStatus(ctx, userID, id, "", repo.BookingUnconfirmed, repo.BookingAccepted)
}

func (s *Service) Decline(ctx context.Context, userID, id int64, req ReasonRequest) (Booking, error) {
	return s.changeStatus(ctx, userID, id, req.Reason, repo.BookingUnconfirmed, repo.BookingCanceled)
}

func (s *Service) changeStatus(ctx context.Context, userID, id int64, reason, need, to string) (Booking, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		return Booking{}, &app.Err_InvalidRequest
	}

	current, err := s.bookings.HostBooking(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return Booking{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking to change its status", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Booking{}, err
	}

	now := s.now().UTC()
	b := current.Booking
	if b.Status == repo.BookingCanceled || !b.EndAt.After(now) || (need != "" && b.Status != need) {
		return Booking{}, &app.Err_Conflict
	}

	err = s.bookings.SetBookingStatus(ctx, userID, id, b.Status, to, reason, now)
	if errors.Is(err, repo.ErrNotFound) {
		return Booking{}, &app.Err_Conflict
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to change the booking status", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Booking{}, err
	}

	if to == repo.BookingCanceled {
		if b.Status != repo.BookingAwaitingPay {
			s.notifier.BookingCanceledByHost(ctx, b.UID)
		}

		s.releaseOnCancel(ctx, b)
		s.releaseBooking(ctx, b)
	}

	slog.InfoContext(ctx, "booking.status_changed", slog.Int64("booking_id", id), slog.Int64("host_id", userID), slog.String("from", b.Status), slog.String("to", to))

	updated, err := s.bookings.HostBooking(ctx, userID, id)
	if err != nil {
		slog.ErrorContext(ctx, "failed to reload the booking after the status change", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Booking{}, err
	}

	return s.one(ctx, userID, updated)
}

func (s *Service) toList(ctx context.Context, userID int64, rows []repo.BookingView, next string) (ListResponse, error) {
	ids := make([]int64, 0, len(rows))

	for _, r := range rows {
		ids = append(ids, r.Booking.ID)
	}

	names, err := s.bookings.BookingHosts(ctx, ids)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the hosts of the bookings", app.ErrAttr(err), slog.Int64("user_id", userID))

		return ListResponse{}, err
	}

	hosts := make(map[int64][]BookingHost, len(rows))

	for _, n := range names {
		hosts[n.BookingID] = append(hosts[n.BookingID], BookingHost{Name: app.DisplayName(n.Name, n.Email), IsMe: n.UserID == userID})
	}

	payments, err := s.bookings.PaymentsByBookings(ctx, ids)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the payments of the bookings", app.ErrAttr(err), slog.Int64("user_id", userID))

		return ListResponse{}, err
	}

	paid := make(map[int64]repo.TblPayment, len(payments))

	for _, p := range payments {
		paid[p.BookingID] = p
	}

	out := make([]Booking, 0, len(rows))

	for _, r := range rows {
		item := toBooking(r, hosts[r.Booking.ID])

		if p, ok := paid[r.Booking.ID]; ok {
			item.Payment = toPaymentInfo(p, false)
		}

		out = append(out, item)
	}

	return ListResponse{Bookings: out, NextCursor: next}, nil
}

func (s *Service) one(ctx context.Context, userID int64, v repo.BookingView) (Booking, error) {
	views := []repo.BookingView{v}
	list, err := s.toList(ctx, userID, views, "")
	if err != nil {
		return Booking{}, err
	}

	return list.Bookings[0], nil
}

func toBooking(v repo.BookingView, hosts []BookingHost) Booking {
	b := v.Booking
	out := Booking{
		ID:           strconv.FormatInt(b.ID, 10),
		Title:        b.Title,
		Start:        b.StartAt.UTC(),
		End:          b.EndAt.UTC(),
		Status:       b.Status,
		Attendee:     Attendee{Name: b.AttendeeName, Email: b.AttendeeEmail, Phone: b.AttendeePhone, TimeZone: b.AttendeeTimeZone},
		Notes:        b.Notes,
		Answers:      parseAnswers(b.Answers),
		Guests:       parseGuests(b.GuestEmails),
		CancelReason: b.CancelReason,
		Hosts:        hosts,
	}

	if out.Hosts == nil {
		out.Hosts = []BookingHost{}
	}

	if v.LinkSlug != "" {
		out.Link = &BookingLink{ID: strconv.FormatInt(b.EventTypeID, 10), Slug: v.LinkSlug}
	}

	if v.Location != "" {
		out.Location = &GuestLocation{Kind: v.Location, Address: v.LocationAddress, URL: v.JoinURL()}
	}

	out.Series = seriesInfo(b)
	out.Addons = repo.ParseAddons(b.Addons)

	return out
}

func seriesInfo(b repo.TblBooking) *SeriesInfo {
	if b.SeriesUID == "" {
		return nil
	}

	return &SeriesInfo{Index: b.SeriesIndex, Total: b.SeriesTotal}
}

func parseCursor(c string) (time.Time, int64, bool) {
	a, b, ok := strings.Cut(c, ".")
	if !ok {
		return time.Time{}, 0, false
	}

	nanos, err1 := strconv.ParseInt(a, 10, 64)
	id, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil || id <= 0 {
		return time.Time{}, 0, false
	}

	return time.Unix(0, nanos).UTC(), id, true
}

func parseAnswers(raw []byte) []repo.Answer {
	out := []repo.Answer{}

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}

	return out
}

func parseGuests(raw []byte) []string {
	out := []string{}

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}

	return out
}
