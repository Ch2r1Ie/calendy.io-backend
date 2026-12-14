package event_type

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	repo     repo.EventTypeRepository
	now      func() time.Time
	video    videoAvailability
	payments paymentAvailability
}

type paymentAvailability interface {
	PaymentAccount(context.Context, int64) (string, error)
}

type videoAvailability interface {
	VideoReady(context.Context, int64, string) (bool, error)
}

func NewService(r repo.EventTypeRepository, now func() time.Time, video videoAvailability, payments paymentAvailability) *Service {
	return &Service{repo: r, now: now, video: video, payments: payments}
}

func (s *Service) List(ctx context.Context, userID int64) (EventTypesResponse, error) {
	rows, err := s.repo.EventTypes(ctx, userID)
	if err != nil {
		return EventTypesResponse{}, err
	}

	eventTypes := make([]EventType, 0, len(rows))

	for _, row := range rows {
		eventTypes = append(eventTypes, toEventType(row))
	}

	return EventTypesResponse{EventTypes: eventTypes}, nil
}

func (s *Service) Create(ctx context.Context, userID int64, req CreateRequest) (EventType, error) {
	eventType, err := s.buildEventType(ctx, userID, req)
	if err != nil {
		return EventType{}, err
	}

	now := s.now().UTC()
	eventType.CreatedAt = now
	eventType.UpdatedAt = now
	row, err := s.repo.AddEventType(ctx, eventType)
	if errors.Is(err, repo.ErrDuplicate) {
		return EventType{}, &app.Err_Conflict
	}

	if err != nil {
		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) Update(ctx context.Context, userID, id int64, req UpdateRequest) (EventType, error) {
	eventType, err := s.buildEventType(ctx, userID, CreateRequest(req))
	if err != nil {
		return EventType{}, err
	}

	eventType.ID = id
	eventType.UpdatedAt = s.now().UTC()
	row, err := s.repo.UpdateEventType(ctx, eventType)
	if errors.Is(err, repo.ErrNotFound) {
		return EventType{}, &app.Err_NotFound
	}

	if errors.Is(err, repo.ErrDuplicate) {
		return EventType{}, &app.Err_Conflict
	}

	if err != nil {
		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) buildEventType(ctx context.Context, userID int64, req CreateRequest) (repo.TblEventType, error) {
	title := strings.TrimSpace(req.Title)
	slug := strings.TrimSpace(req.Slug)
	description := strings.TrimSpace(req.Description)
	timeZone := strings.TrimSpace(req.TimeZone)
	locationURL := strings.TrimSpace(req.LocationURL)
	locationAddress := strings.TrimSpace(req.LocationAddress)

	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes ||
		!validSlug(slug) ||
		utf8.RuneCountInString(description) > maxDescRunes ||
		req.DurationMinutes < minDuration || req.DurationMinutes > maxDuration ||
		!kinds[req.Kind] ||
		!app.ValidTimeZone(timeZone) ||
		!locations[req.Location] {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	switch req.Location {
	case locationCustom:
		if !validHTTPURL(locationURL) {
			return repo.TblEventType{}, &app.Err_InvalidRequest
		}

		locationAddress = ""
	case locationInPerson:
		if locationAddress == "" || utf8.RuneCountInString(locationAddress) > maxAddressRunes {
			return repo.TblEventType{}, &app.Err_InvalidRequest
		}

		locationURL = ""
	default:
		locationURL = ""
		locationAddress = ""
	}

	primary := repo.MeetingLocation{Type: req.Location, URL: locationURL, Address: locationAddress}
	encodedOptions, err := s.locationOptions(ctx, userID, req.LocationOptions, primary)
	if err != nil {
		return repo.TblEventType{}, err
	}

	questions, ok := repo.NormalizeQuestions(req.Questions)
	if !ok {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	encodedQuestions, err := json.Marshal(questions)
	if err != nil {
		return repo.TblEventType{}, err
	}

	payment, seats, err := s.checkPaymentAndSeats(ctx, userID, req.Payment, req.Seats)
	if err != nil {
		return repo.TblEventType{}, err
	}

	durations, ok := normalizeDurations(req.DurationMinutes, req.DurationOptions)
	if !ok || (len(durations) > 0 && (req.Payment != nil || req.Seats != nil)) {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	encodedDurations, err := json.Marshal(durations)
	if err != nil {
		return repo.TblEventType{}, err
	}

	eventType := repo.TblEventType{
		UserID:                userID,
		Title:                 title,
		Slug:                  slug,
		Description:           description,
		DurationMinutes:       req.DurationMinutes,
		Kind:                  req.Kind,
		TimeZone:              timeZone,
		Location:              req.Location,
		LocationURL:           locationURL,
		LocationAddress:       locationAddress,
		LocationOptions:       encodedOptions,
		PriceCents:            payment.PriceCents,
		Currency:              payment.Currency,
		SeatsPerSlot:          seats.PerSlot,
		SeatsShowAttendees:    seats.ShowAttendees,
		SeatsShowAvailability: seats.ShowAvailability,
		Questions:             encodedQuestions,
		DurationOptions:       encodedDurations,
	}

	return eventType, nil
}

func (s *Service) locationOptions(ctx context.Context, userID int64, options []repo.MeetingLocation, primary repo.MeetingLocation) ([]byte, error) {
	if err := s.validateVideo(ctx, userID, options, primary); err != nil {
		return nil, err
	}

	return encodeLocationOptions(options, primary)
}

func encodeLocationOptions(options []repo.MeetingLocation, primary repo.MeetingLocation) ([]byte, error) {
	if len(options) == 0 {
		onlyPrimary := []repo.MeetingLocation{primary}
		return json.Marshal(onlyPrimary)
	}

	if len(options) > len(locations) {
		return nil, &app.Err_InvalidRequest
	}

	seen := make(map[string]bool, len(options))

	for i := range options {
		option := &options[i]
		option.URL = strings.TrimSpace(option.URL)
		option.Address = strings.TrimSpace(option.Address)
		if !locations[option.Type] || seen[option.Type] {
			return nil, &app.Err_InvalidRequest
		}

		seen[option.Type] = true
		switch option.Type {
		case locationZoom, locationTeams:
			if option.URL != "" && !validHTTPURL(option.URL) {
				return nil, &app.Err_InvalidRequest
			}

			option.Address = ""
		case locationCustom:
			if !validHTTPURL(option.URL) {
				return nil, &app.Err_InvalidRequest
			}

			option.Address = ""
		case locationInPerson:
			if option.Address == "" || utf8.RuneCountInString(option.Address) > maxAddressRunes {
				return nil, &app.Err_InvalidRequest
			}

			option.URL = ""
		default:
			option.URL, option.Address = "", ""
		}
	}

	if !seen[primary.Type] {
		return nil, &app.Err_InvalidRequest
	}

	return json.Marshal(options)
}

func (s *Service) SetHidden(ctx context.Context, userID, id int64, req HiddenRequest) (EventType, error) {
	if req.Hidden == nil {
		return EventType{}, &app.Err_InvalidRequest
	}

	row, err := s.repo.SetEventTypeHidden(ctx, userID, id, *req.Hidden, s.now().UTC())
	if errors.Is(err, repo.ErrNotFound) {
		return EventType{}, &app.Err_NotFound
	}

	if err != nil {
		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) Duplicate(ctx context.Context, userID, id int64) (EventType, error) {
	src, err := s.repo.EventType(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return EventType{}, &app.Err_NotFound
	}

	if err != nil {
		return EventType{}, err
	}

	slugs, err := s.repo.EventTypeSlugs(ctx, userID)
	if err != nil {
		return EventType{}, err
	}

	slug, ok := copySlug(src.Slug, slugs)
	if !ok {
		return EventType{}, &app.Err_Conflict
	}

	now := s.now().UTC()
	src.ID = 0
	src.Title = app.CopyName(src.Title, copyTitleSuffix, maxTitleRunes)
	src.Slug = slug
	src.CreatedAt = now
	src.UpdatedAt = now

	row, err := s.repo.AddEventType(ctx, src)
	if errors.Is(err, repo.ErrDuplicate) {
		return EventType{}, &app.Err_Conflict
	}

	if err != nil {
		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	err := s.repo.DeleteEventType(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	return err
}

func validSlug(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > maxSlugRunes {
		return false
	}

	if strings.Trim(s, "-") == "" {
		return false
	}

	return strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

func validHTTPURL(raw string) bool {
	if raw == "" || utf8.RuneCountInString(raw) > maxURLRunes {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}

	return u.Scheme == "https" || u.Scheme == "http"
}

func copySlug(slug string, taken []string) (string, bool) {
	used := make(map[string]bool, len(taken))

	for _, t := range taken {
		used[t] = true
	}

	for n := 1; n <= maxCopyAttempts; n++ {
		suffix := copySlugSuffix

		if n > 1 {
			suffix += "-" + strconv.Itoa(n)
		}

		base := slug
		if len(base)+len(suffix) > maxSlugRunes {
			base = strings.TrimRight(base[:maxSlugRunes-len(suffix)], "-")
		}

		candidate := base + suffix
		if !used[candidate] {
			return candidate, true
		}
	}

	return "", false
}

func toEventType(row repo.TblEventType) EventType {
	options := []repo.MeetingLocation{}
	if json.Unmarshal(row.LocationOptions, &options) != nil || len(options) == 0 {
		options = []repo.MeetingLocation{{Type: row.Location, URL: row.LocationURL, Address: row.LocationAddress}}
	}

	return EventType{
		ID:              strconv.FormatInt(row.ID, 10),
		Title:           row.Title,
		Slug:            row.Slug,
		Description:     row.Description,
		DurationMinutes: row.DurationMinutes,
		DurationOptions: repo.ParseDurationOptions(row.DurationOptions),
		Hidden:          row.Hidden,
		Kind:            row.Kind,
		TimeZone:        row.TimeZone,
		Location:        row.Location,
		LocationURL:     row.LocationURL,
		LocationAddress: row.LocationAddress,
		LocationOptions: options,
		Payment:         toPayment(row),
		Seats:           toSeats(row),
		Questions:       repo.ParseQuestions(row.Questions),
	}
}

func toPayment(row repo.TblEventType) *Payment {
	if row.PriceCents == 0 {
		return nil
	}

	return &Payment{PriceCents: row.PriceCents, Currency: row.Currency}
}

func toSeats(row repo.TblEventType) *Seats {
	if row.SeatsPerSlot == 0 {
		return nil
	}

	return &Seats{PerSlot: row.SeatsPerSlot, ShowAttendees: row.SeatsShowAttendees, ShowAvailability: row.SeatsShowAvailability}
}

func (s *Service) checkPaymentAndSeats(ctx context.Context, userID int64, payment *Payment, seats *Seats) (Payment, Seats, error) {
	var outPayment Payment
	outSeats := Seats{ShowAvailability: true}

	if seats != nil {
		if seats.PerSlot < minSeats || seats.PerSlot > maxSeats {
			return Payment{}, Seats{}, &app.Err_InvalidRequest
		}

		outSeats = *seats
	}

	if payment == nil {
		return outPayment, outSeats, nil
	}

	currency := strings.ToLower(strings.TrimSpace(payment.Currency))
	minimum, known := minPriceCents[currency]
	if !known || payment.PriceCents < minimum || payment.PriceCents > maxPriceCents {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	outPayment = Payment{PriceCents: payment.PriceCents, Currency: currency}

	if s.payments == nil {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	account, err := s.payments.PaymentAccount(ctx, userID)
	if err != nil {
		return Payment{}, Seats{}, err
	}

	if account == "" {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	return outPayment, outSeats, nil
}

func (s *Service) validateVideo(ctx context.Context, userID int64, options []repo.MeetingLocation, primary repo.MeetingLocation) error {
	if len(options) == 0 {
		options = []repo.MeetingLocation{primary}
	}

	for _, option := range options {
		if (option.Type != locationZoom && option.Type != locationTeams) || strings.TrimSpace(option.URL) != "" {
			continue
		}

		if s.video == nil {
			return &app.Err_InvalidRequest
		}

		ready, err := s.video.VideoReady(ctx, userID, option.Type)
		if err != nil {
			return err
		}

		if !ready {
			return &app.Err_InvalidRequest
		}
	}

	return nil
}

func normalizeDurations(def int, in []int) ([]int, bool) {
	if len(in) == 0 {
		return []int{}, true
	}

	if len(in) > maxDurations {
		return nil, false
	}

	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))

	for _, d := range in {
		if d < minDuration || d > maxDuration || seen[d] {
			return nil, false
		}

		seen[d] = true
		out = append(out, d)
	}

	if !seen[def] {
		return nil, false
	}

	sort.Ints(out)
	return out, true
}
