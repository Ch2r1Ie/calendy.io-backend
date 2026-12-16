package payment

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"backend/app"
	"backend/db/repo"
)

const pageSize = 50

var statuses = map[string]bool{
	"paid":       true,
	"pending":    true,
	"refunded":   true,
	"refund-due": true,
	"expired":    true,
}

type Service struct {
	repo repo.PaymentHistoryRepository
}

func NewService(r repo.PaymentHistoryRepository) *Service {
	return &Service{repo: r}
}

func (s *Service) History(ctx context.Context, userID int64, req HistoryRequest) (HistoryResponse, error) {
	status := strings.TrimSpace(req.Status)
	if status == "all" {
		status = ""
	}

	if status != "" && !statuses[status] {
		return HistoryResponse{}, &app.Err_InvalidRequest
	}

	filter := repo.PaymentFilter{Status: status, Limit: pageSize + 1}

	if req.Cursor != "" {
		at, id, ok := parseCursor(req.Cursor)
		if !ok {
			return HistoryResponse{}, &app.Err_InvalidRequest
		}

		filter.AfterTime, filter.AfterID = &at, id
	}

	rows, err := s.repo.HostPayments(ctx, userID, filter)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's payments", app.ErrAttr(err), slog.Int64("user_id", userID))

		return HistoryResponse{}, err
	}

	totals, err := s.repo.HostPaymentTotals(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's payment totals", app.ErrAttr(err), slog.Int64("user_id", userID))

		return HistoryResponse{}, err
	}

	out := HistoryResponse{Totals: make([]Totals, 0, len(totals))}

	for _, t := range totals {
		out.Totals = append(out.Totals, Totals(t))
	}

	if len(rows) > pageSize {
		rows = rows[:pageSize]
		last := rows[len(rows)-1]
		out.NextCursor = strconv.FormatInt(last.CreatedAt.UnixNano(), 10) + "." + strconv.FormatInt(last.PaymentID, 10)
	}

	out.Payments = make([]Item, 0, len(rows))

	for _, r := range rows {
		out.Payments = append(out.Payments, toItem(r))
	}

	return out, nil
}

func toItem(r repo.PaymentRow) Item {
	return Item{
		ID:            strconv.FormatInt(r.PaymentID, 10),
		BookingID:     strconv.FormatInt(r.BookingID, 10),
		Title:         r.Title,
		LinkSlug:      r.LinkSlug,
		Guest:         Guest{Name: r.AttendeeName, Email: r.AttendeeEmail},
		Start:         r.StartAt.UTC(),
		BookingStatus: r.BookingStatus,
		Status:        r.Status,
		Currency:      r.Currency,
		AmountCents:   r.AmountCents,
		CreatedAt:     r.CreatedAt.UTC(),
		UpdatedAt:     r.UpdatedAt.UTC(),
	}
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
