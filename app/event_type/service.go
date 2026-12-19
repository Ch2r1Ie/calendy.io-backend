package event_type

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

var addonID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

type Service struct {
	repo     repo.EventTypeRepository
	now      func() time.Time
	video    videoAvailability
	payments paymentAvailability
	images   imageStorage
}

type paymentAvailability interface {
	PaymentAccount(context.Context, int64) (string, error)
}

type imageStorage interface {
	Upload(context.Context, string, []byte, string) (string, error)
	PublicURL(string) string
}

type videoAvailability interface {
	VideoReady(context.Context, int64, string) (bool, error)
}

func NewService(r repo.EventTypeRepository, now func() time.Time, video videoAvailability, payments paymentAvailability, images imageStorage) *Service {
	return &Service{repo: r, now: now, video: video, payments: payments, images: images}
}

func (s *Service) List(ctx context.Context, userID int64) (EventTypesResponse, error) {
	rows, err := s.repo.EventTypes(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's event types", app.ErrAttr(err), slog.Int64("user_id", userID))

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
		slog.ErrorContext(ctx, "failed to create the event type", app.ErrAttr(err), slog.Int64("user_id", userID))

		return EventType{}, err
	}

	slog.InfoContext(ctx, "event_type.created", slog.Int64("user_id", userID), slog.Int64("id", row.ID), slog.Bool("paid", row.PriceCents > 0))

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
		slog.ErrorContext(ctx, "failed to save the event type changes", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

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
		slog.ErrorContext(ctx, "failed to encode the event type's booking questions", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	durations, ok := normalizeDurations(req.DurationMinutes, req.DurationOptions)
	if !ok || (len(durations) > 0 && req.Seats != nil) {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	payment, seats, err := s.checkPaymentAndSeats(ctx, userID, req.Payment, req.Seats, req.DurationMinutes, durations)
	if err != nil {
		return repo.TblEventType{}, err
	}

	notice := defaultMinNoticeMinutes
	if req.MinNoticeMinutes != nil {
		notice = *req.MinNoticeMinutes
	}

	if notice < 0 || notice > maxMinNoticeMinutes {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	bufferBefore, ok := checkBuffer(req.BufferBeforeMinutes)
	if !ok {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	bufferAfter, ok := checkBuffer(req.BufferAfterMinutes)
	if !ok {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	addons, ok := checkAddons(req.Addons, payment.PriceCents > 0, payment.Currency)
	if !ok {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	encodedAddons, err := json.Marshal(addons)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the event type's add-ons", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	confirmation := strings.TrimSpace(req.ConfirmationMessage)
	confirmationTitle := strings.TrimSpace(req.ConfirmationTitle)
	if utf8.RuneCountInString(confirmation) > maxConfirmationRunes || utf8.RuneCountInString(confirmationTitle) > maxCheckoutTitleRunes {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	dates, ok := checkDates(req.Dates)
	if !ok {
		return repo.TblEventType{}, &app.Err_InvalidRequest
	}

	encodedDates, err := json.Marshal(dates)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the event type's date range", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	encodedDurations, err := json.Marshal(durations)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the event type's durations", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	prices := payment.DurationPrices
	if prices == nil {
		prices = map[int]int{}
	}

	encodedPrices, err := json.Marshal(prices)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the event type's prices", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	encodedMethods, err := json.Marshal(payment.Checkout.Methods)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the event type's payment methods", app.ErrAttr(err), slog.Int64("user_id", userID))

		return repo.TblEventType{}, err
	}

	scheduleID, err := s.checkSchedule(ctx, userID, req.ScheduleID)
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
		MinNoticeMinutes:      notice,
		BufferBeforeMinutes:   bufferBefore,
		BufferAfterMinutes:    bufferAfter,
		Addons:                encodedAddons,
		DurationPrices:        encodedPrices,
		CheckoutMethods:       encodedMethods,
		CheckoutTitle:         payment.Checkout.Title,
		CheckoutMessage:       payment.Checkout.Message,
		CheckoutImageURL:      payment.Checkout.ImageURL,
		DateRules:             encodedDates,
		ConfirmationMessage:   confirmation,
		ConfirmationTitle:     confirmationTitle,
		ScheduleID:            scheduleID,
	}

	return eventType, nil
}

// checkSchedule resolves the schedule a link should use. Empty means the owner's default.
// A schedule that is not the owner's is rejected.
func (s *Service) checkSchedule(ctx context.Context, userID int64, raw string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, &app.Err_InvalidRequest
	}

	if _, err := s.repo.Schedule(ctx, userID, id); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, &app.Err_InvalidRequest
		}

		slog.ErrorContext(ctx, "failed to check the link's schedule", app.ErrAttr(err), slog.Int64("user_id", userID))

		return nil, err
	}

	return &id, nil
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
		slog.ErrorContext(ctx, "failed to show or hide the event type", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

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
		slog.ErrorContext(ctx, "failed to load the event type to duplicate", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return EventType{}, err
	}

	slugs, err := s.repo.EventTypeSlugs(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's event type slugs for the duplicate", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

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
		slog.ErrorContext(ctx, "failed to save the duplicated event type", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	err := s.repo.DeleteEventType(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if errors.Is(err, repo.ErrInUse) {
		return &app.Err_Conflict
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to delete the event type", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return err
	}

	slog.InfoContext(ctx, "event_type.deleted", slog.Int64("user_id", userID), slog.Int64("id", id))

	return nil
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
		ID:                  strconv.FormatInt(row.ID, 10),
		Title:               row.Title,
		Slug:                row.Slug,
		Description:         row.Description,
		DurationMinutes:     row.DurationMinutes,
		DurationOptions:     repo.ParseDurationOptions(row.DurationOptions),
		Hidden:              row.Hidden,
		Kind:                row.Kind,
		TimeZone:            row.TimeZone,
		Location:            row.Location,
		LocationURL:         row.LocationURL,
		LocationAddress:     row.LocationAddress,
		LocationOptions:     options,
		Payment:             toPayment(row),
		Seats:               toSeats(row),
		Questions:           repo.ParseQuestions(row.Questions),
		MinNoticeMinutes:    row.MinNoticeMinutes,
		BufferBeforeMinutes: row.BufferBeforeMinutes,
		BufferAfterMinutes:  row.BufferAfterMinutes,
		Addons:              repo.ParseAddons(row.Addons),
		Dates:               repo.ParseDateRules(row.DateRules),
		ConfirmationMessage: row.ConfirmationMessage,
		ConfirmationTitle:   row.ConfirmationTitle,
		ScheduleID:          scheduleIDString(row.ScheduleID),
	}
}

func scheduleIDString(id *int64) string {
	if id == nil {
		return ""
	}

	return strconv.FormatInt(*id, 10)
}

func toPayment(row repo.TblEventType) *Payment {
	if row.PriceCents == 0 {
		return nil
	}

	checkout := Checkout{Methods: repo.ParseCheckoutMethods(row.CheckoutMethods), Title: row.CheckoutTitle, Message: row.CheckoutMessage, ImageURL: row.CheckoutImageURL}
	return &Payment{PriceCents: row.PriceCents, Currency: row.Currency, DurationPrices: nonEmptyPrices(repo.ParseDurationPrices(row.DurationPrices)), Checkout: &checkout}
}

func toSeats(row repo.TblEventType) *Seats {
	if row.SeatsPerSlot == 0 {
		return nil
	}

	return &Seats{PerSlot: row.SeatsPerSlot, ShowAttendees: row.SeatsShowAttendees, ShowAvailability: row.SeatsShowAvailability}
}

func nonEmptyPrices(in map[int]int) map[int]int {
	if len(in) == 0 {
		return nil
	}

	return in
}

func defaultCheckout() Checkout {
	return Checkout{Methods: []string{methodCard}}
}

func (s *Service) checkPaymentAndSeats(ctx context.Context, userID int64, payment *Payment, seats *Seats, def int, durations []int) (Payment, Seats, error) {
	outPayment := Payment{Checkout: &Checkout{Methods: []string{methodCard}}}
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
	minimum, known := app.MinPriceCents[currency]
	if !known {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	price, prices, ok := checkPrices(payment, def, durations, minimum)
	if !ok {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	checkout, ok := checkCheckout(payment.Checkout, currency, s.checkoutImagePrefix(userID))
	if !ok {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	outPayment = Payment{PriceCents: price, Currency: currency, DurationPrices: prices, Checkout: &checkout}

	if s.payments == nil {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	account, err := s.payments.PaymentAccount(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to look up the user's payment account for the event type", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Payment{}, Seats{}, err
	}

	if account == "" {
		return Payment{}, Seats{}, &app.Err_InvalidRequest
	}

	return outPayment, outSeats, nil
}

func checkPrices(payment *Payment, def int, durations []int, minimum int) (int, map[int]int, bool) {
	valid := func(cents int) bool { return cents >= minimum && cents <= maxPriceCents }

	if len(durations) == 0 {
		return payment.PriceCents, nil, len(payment.DurationPrices) == 0 && valid(payment.PriceCents)
	}

	if len(payment.DurationPrices) != len(durations) {
		return 0, nil, false
	}

	prices := make(map[int]int, len(durations))

	for _, d := range durations {
		cents, found := payment.DurationPrices[d]
		if !found || !valid(cents) {
			return 0, nil, false
		}

		prices[d] = cents
	}

	return prices[def], prices, true
}

func checkCheckout(in *Checkout, currency, imagePrefix string) (Checkout, bool) {
	if in == nil {
		return defaultCheckout(), true
	}

	methods := in.Methods
	if len(methods) == 0 {
		methods = []string{methodCard}
	}

	seen := make(map[string]bool, len(methods))

	for _, m := range methods {
		if !checkoutMethods[m] || seen[m] || (m == methodPromptPay && currency != currencyTHB) {
			return Checkout{}, false
		}

		seen[m] = true
	}

	title := strings.TrimSpace(in.Title)
	message := strings.TrimSpace(in.Message)
	image := strings.TrimSpace(in.ImageURL)

	if utf8.RuneCountInString(title) > maxCheckoutTitleRunes || utf8.RuneCountInString(message) > maxCheckoutMessageRunes || !validCheckoutImage(image, imagePrefix) {
		return Checkout{}, false
	}

	return Checkout{Methods: methods, Title: title, Message: message, ImageURL: image}, true
}

func validCheckoutImage(raw, prefix string) bool {
	if raw == "" {
		return true
	}

	if prefix == "" || utf8.RuneCountInString(raw) > maxCheckoutImageRunes || !strings.HasPrefix(raw, prefix) {
		return false
	}

	name := strings.TrimPrefix(raw, prefix)
	return name != "" && !strings.ContainsAny(name, "/?#\\ ")
}

func (s *Service) checkoutImagePrefix(userID int64) string {
	if s.images == nil {
		return ""
	}

	return s.images.PublicURL(strconv.FormatInt(userID, 10) + "/checkout/")
}

func (s *Service) validateVideo(ctx context.Context, userID int64, options []repo.MeetingLocation, primary repo.MeetingLocation) error {
	if len(options) == 0 {
		options = []repo.MeetingLocation{primary}
	}

	for _, option := range options {
		if (option.Type != locationZoom && option.Type != locationTeams && option.Type != locationLiveKit) || strings.TrimSpace(option.URL) != "" {
			continue
		}

		if s.video == nil {
			return &app.Err_InvalidRequest
		}

		ready, err := s.video.VideoReady(ctx, userID, option.Type)
		if err != nil {
			slog.ErrorContext(ctx, "failed to check the video provider is ready for the event type", app.ErrAttr(err), slog.Int64("user_id", userID))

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

func (s *Service) SaveCheckoutImage(ctx context.Context, userID int64, data []byte) (CheckoutImage, error) {
	if s.images == nil {
		return CheckoutImage{}, &app.Err_InvalidRequest
	}

	encoded, ext, contentType, err := app.ReencodeImage(data)
	if err != nil {
		slog.ErrorContext(ctx, "failed to process the checkout image", app.ErrAttr(err), slog.Int64("user_id", userID))

		return CheckoutImage{}, err
	}

	path := strconv.FormatInt(userID, 10) + "/checkout/" + app.RandomToken(18) + "." + ext
	url, err := s.images.Upload(ctx, path, encoded, contentType)
	if err != nil {
		slog.ErrorContext(ctx, "failed to upload the checkout image", app.ErrAttr(err), slog.Int64("user_id", userID))

		return CheckoutImage{}, err
	}

	return CheckoutImage{URL: url}, nil
}

func checkDates(in *repo.DateRules) (repo.DateRules, bool) {
	if in == nil {
		return repo.DateRules{}, true
	}

	valid := func(d string) bool {
		_, err := time.Parse(dateLayout, d)
		return err == nil
	}

	out := repo.DateRules{From: strings.TrimSpace(in.From), To: strings.TrimSpace(in.To)}
	if (out.From != "" && !valid(out.From)) || (out.To != "" && !valid(out.To)) || (out.From != "" && out.To != "" && out.To < out.From) {
		return repo.DateRules{}, false
	}

	out.TimeFrom, out.TimeTo = strings.TrimSpace(in.TimeFrom), strings.TrimSpace(in.TimeTo)
	if (out.TimeFrom == "") != (out.TimeTo == "") {
		return repo.DateRules{}, false
	}

	if out.TimeFrom != "" {
		from, errFrom := time.Parse("15:04", out.TimeFrom)
		to, errTo := time.Parse("15:04", out.TimeTo)
		if errFrom != nil || errTo != nil || !to.After(from) {
			return repo.DateRules{}, false
		}

		out.TimeFrom, out.TimeTo = from.Format("15:04"), to.Format("15:04")
	}

	if len(in.Only) > maxOnlyDates {
		return repo.DateRules{}, false
	}

	seen := map[string]bool{}

	for _, d := range in.Only {
		if !valid(d) || seen[d] {
			return repo.DateRules{}, false
		}

		seen[d] = true
		out.Only = append(out.Only, d)
	}

	sort.Strings(out.Only)
	return out, true
}

func checkBuffer(v *int) (int, bool) {
	if v == nil {
		return 0, true
	}

	return *v, *v >= 0 && *v <= maxBufferMinutes
}

func checkAddons(in []repo.Addon, paid bool, currency string) ([]repo.Addon, bool) {
	out := make([]repo.Addon, 0, len(in))
	if len(in) == 0 {
		return out, true
	}

	if !paid || len(in) > maxAddons {
		return nil, false
	}

	minimum := app.MinPriceCents[strings.ToLower(currency)]
	seen := map[string]bool{}

	for _, a := range in {
		name := strings.TrimSpace(a.Name)
		n := utf8.RuneCountInString(name)

		if !addonID.MatchString(a.ID) || seen[a.ID] || n < 1 || n > maxAddonNameRunes || a.PriceCents < minimum || a.PriceCents > maxPriceCents {
			return nil, false
		}

		seen[a.ID] = true
		out = append(out, repo.Addon{ID: a.ID, Name: name, PriceCents: a.PriceCents})
	}

	return out, true
}
