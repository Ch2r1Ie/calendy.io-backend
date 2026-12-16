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
)

func (s *Service) PublicUser(ctx context.Context, handle string) (PublicProfile, error) {
	u, err := s.host(ctx, handle)
	if err != nil {
		return PublicProfile{}, err
	}

	rows, err := s.people.EventTypes(ctx, u.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's event types for the public profile", app.ErrAttr(err), slog.String("handle", handle))

		return PublicProfile{}, err
	}

	out := PublicProfile{Host: publicHost(u), Links: []PublicEventType{}}

	for _, e := range rows {
		if !e.Hidden {
			options, err := s.availableLocations(ctx, u.ID, e)
			if err != nil {
				return PublicProfile{}, err
			}

			if len(options) > 0 {
				out.Links = append(out.Links, publicEventType(e, options))
			}
		}
	}

	return out, nil
}

func (s *Service) PublicUserLink(ctx context.Context, handle, slug string) (PublicUserLink, error) {
	u, e, err := s.userLink(ctx, handle, slug)
	if err != nil {
		return PublicUserLink{}, err
	}

	options, err := s.availableLocations(ctx, u.ID, e)
	if err != nil {
		return PublicUserLink{}, err
	}

	if len(options) == 0 {
		return PublicUserLink{}, &app.Err_NotFound
	}

	return PublicUserLink{Host: publicHost(u), Link: publicEventType(e, options)}, nil
}

func (s *Service) UserSlots(ctx context.Context, handle, slug string, req SlotsRequest) (SlotsResponse, error) {
	from, to, err := parseSpan(req.From, req.To)
	if err != nil {
		return SlotsResponse{}, err
	}

	u, e, err := s.userLink(ctx, handle, slug)
	if err != nil {
		return SlotsResponse{}, err
	}

	minutes, err := chooseDuration(e, req.Duration)
	if err != nil {
		return SlotsResponse{}, err
	}

	return s.slots(ctx, from, to, userOffer(u, e, minutes))
}

func (s *Service) BookUser(ctx context.Context, handle, slug string, req BookRequest) (BookResponse, error) {
	u, e, err := s.userLink(ctx, handle, slug)
	if err != nil {
		return BookResponse{}, err
	}

	g, err := parseGuest(req, repo.ParseQuestions(e.Questions))
	if err != nil {
		return BookResponse{}, err
	}

	selected, err := s.chooseLocation(ctx, u.ID, e, req.Location)
	if err != nil {
		return BookResponse{}, err
	}

	locationOption, err := json.Marshal(selected)
	if err != nil {
		slog.ErrorContext(ctx, "failed to encode the selected meeting location", app.ErrAttr(err), slog.String("handle", handle), slog.String("slug", slug))

		return BookResponse{}, err
	}

	minutes, err := chooseDuration(e, req.Duration)
	if err != nil {
		return BookResponse{}, err
	}

	o := userOffer(u, e, minutes)
	tpl := repo.TblBooking{
		Title:          e.Title,
		EventTypeID:    e.ID,
		Status:         repo.BookingAccepted,
		LocationOption: locationOption,
	}

	if req.Occurrences > 1 {
		if len(req.Addons) > 0 {
			return BookResponse{}, &app.Err_InvalidRequest
		}

		if strings.TrimSpace(req.PassCode) != "" {
			return BookResponse{}, &app.Err_PassInvalid
		}

		if _, err := s.paymentAccount(ctx, e); err != nil {
			return BookResponse{}, err
		}

		return s.bookUserSeries(ctx, u, e, o, g, tpl, selected, req.Occurrences)
	}

	now := s.now().UTC()

	paidWith, err := s.passFor(ctx, u.ID, e, g.email, req.PassCode, now)
	if err != nil {
		return BookResponse{}, err
	}

	total := priceFor(e, minutes)

	if paidWith != 0 {
		tpl.PassID = paidWith
		total = 0
	}

	extras, err := pickAddons(e, req.Addons)
	if err != nil {
		return BookResponse{}, err
	}

	if len(extras) > 0 {
		encoded, err := json.Marshal(extras)
		if err != nil {
			slog.ErrorContext(ctx, "failed to encode the guest's extra answers", app.ErrAttr(err), slog.String("handle", handle), slog.String("slug", slug))

			return BookResponse{}, err
		}

		tpl.Addons, tpl.AddonsCents = encoded, repo.AddonsTotal(extras)
	}

	account := ""

	if total+tpl.AddonsCents > 0 {
		account, err = s.paymentAccount(ctx, e)
		if err != nil {
			return BookResponse{}, err
		}
	}

	if account != "" {
		tpl.Status = repo.BookingAwaitingPay
	}

	b, _, err := s.book(ctx, o, g, tpl)
	if err != nil {
		return BookResponse{}, err
	}

	checkoutURL := ""

	switch {
	case account != "":
		checkoutURL, err = s.startCheckout(ctx, b, e, u.Name, account, total, extras, now)
		if err != nil {
			return BookResponse{}, err
		}
	default:
		shared := int64(0)

		if o.rule != nil {
			shared = e.ID
		}

		place := bookedPlace{location: selected.Type, address: selected.Address, url: selected.URL, sharedLink: shared}
		hostIDs := []int64{u.ID}
		s.booked(ctx, b, hostIDs, place)
	}

	locationURL := selected.URL

	if b.Status == repo.BookingAwaitingPay {
		locationURL = ""
	}

	slog.InfoContext(ctx, "booking.created", slog.Int64("booking_id", b.ID), slog.Int64("event_type_id", e.ID), slog.Int64("host_id", u.ID), slog.String("status", b.Status), slog.Int64("pass_id", b.PassID), slog.Int("addons_cents", b.AddonsCents))

	return BookResponse{UID: b.UID, Start: b.StartAt.UTC(), End: b.EndAt.UTC(), Hosts: []string{u.Name}, LocationURL: locationURL, Status: b.Status, CheckoutURL: checkoutURL}, nil
}

func userOffer(u repo.TblUser, e repo.TblEventType, minutes int) offer {
	return offer{
		userID:    u.ID,
		dur:       time.Duration(minutes) * time.Minute,
		rule:      linkSeatRule(e),
		showSeats: e.SeatsShowAvailability,
		notice:    time.Duration(e.MinNoticeMinutes) * time.Minute,
		before:    time.Duration(e.BufferBeforeMinutes) * time.Minute,
		after:     time.Duration(e.BufferAfterMinutes) * time.Minute,
		dates:     repo.ParseDateRules(e.DateRules),
		zone:      linkZone(e.TimeZone),
	}
}

func chooseDuration(e repo.TblEventType, requested int) (int, error) {
	if requested == 0 || requested == e.DurationMinutes {
		return e.DurationMinutes, nil
	}

	for _, d := range repo.ParseDurationOptions(e.DurationOptions) {
		if d == requested {
			return d, nil
		}
	}

	return 0, &app.Err_InvalidRequest
}

func (s *Service) chooseLocation(ctx context.Context, userID int64, e repo.TblEventType, requested string) (repo.MeetingLocation, error) {
	options, err := s.availableLocations(ctx, userID, e)
	if err != nil {
		return repo.MeetingLocation{}, err
	}

	if len(options) == 0 {
		return repo.MeetingLocation{}, &app.Err_NotFound
	}

	if requested == "" {
		return options[0], nil
	}

	for _, option := range options {
		if option.Type == requested {
			return option, nil
		}
	}

	return repo.MeetingLocation{}, &app.Err_InvalidRequest
}

func (s *Service) host(ctx context.Context, handle string) (repo.TblUser, error) {
	if handle == "" || utf8.RuneCountInString(handle) > maxHandleRunes {
		return repo.TblUser{}, &app.Err_NotFound
	}

	u, err := s.people.UserByHandle(ctx, handle)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblUser{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host by handle for booking", app.ErrAttr(err), slog.String("handle", handle))
	}

	return u, err
}

func (s *Service) userLink(ctx context.Context, handle, slug string) (repo.TblUser, repo.TblEventType, error) {
	u, err := s.host(ctx, handle)
	if err != nil {
		return repo.TblUser{}, repo.TblEventType{}, err
	}

	if slug == "" || utf8.RuneCountInString(slug) > maxSlugRunes {
		return repo.TblUser{}, repo.TblEventType{}, &app.Err_NotFound
	}

	e, err := s.people.EventTypeBySlug(ctx, u.ID, slug)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && e.Hidden) {
		return repo.TblUser{}, repo.TblEventType{}, &app.Err_NotFound
	}

	if err != nil {
		return repo.TblUser{}, repo.TblEventType{}, err
	}

	return u, e, nil
}

func publicHost(u repo.TblUser) PublicHost {
	socials := []PublicSocial{}

	if len(u.Socials) > 0 {
		var parsed []PublicSocial

		if json.Unmarshal(u.Socials, &parsed) == nil && parsed != nil {
			socials = parsed
		}
	}

	return PublicHost{
		Name:     u.Name,
		Handle:   u.Handle,
		Picture:  u.Picture,
		Headline: u.Headline,
		Bio:      u.Bio,
		Location: u.Location,
		Website:  u.Website,
		Socials:  socials,
		TimeZone: u.TimeZone,
	}
}

func publicEventType(e repo.TblEventType, options []repo.MeetingLocation) PublicEventType {
	types := make([]string, 0, len(options))

	for _, option := range options {
		types = append(types, option.Type)
	}

	return PublicEventType{
		ID:                strconv.FormatInt(e.ID, 10),
		Title:             e.Title,
		Slug:              e.Slug,
		Description:       e.Description,
		DurationMinutes:   e.DurationMinutes,
		DurationOptions:   repo.ParseDurationOptions(e.DurationOptions),
		Location:          options[0].Type,
		LocationAddress:   options[0].Address,
		LocationOptions:   types,
		Price:             publicPrice(e),
		Confirmation:      e.ConfirmationMessage,
		ConfirmationTitle: e.ConfirmationTitle,
		Seats:             publicSeats(e),
		Recurring:         publicRecurring(e),
		Addons:            repo.ParseAddons(e.Addons),
		Questions:         visibleQuestions(repo.ParseQuestions(e.Questions)),
	}
}

func publicPrice(e repo.TblEventType) *PublicPrice {
	if e.PriceCents == 0 {
		return nil
	}

	return &PublicPrice{AmountCents: e.PriceCents, Currency: e.Currency, DurationPrices: repo.ParseDurationPrices(e.DurationPrices)}
}

func visibleQuestions(in []repo.Question) []repo.Question {
	out := make([]repo.Question, 0, len(in))

	for _, q := range in {
		if !q.Hidden {
			out = append(out, q)
		}
	}

	return out
}

func publicSeats(e repo.TblEventType) *PublicSeats {
	if e.SeatsPerSlot == 0 {
		return nil
	}

	return &PublicSeats{PerSlot: e.SeatsPerSlot, ShowAvailability: e.SeatsShowAvailability}
}

func (s *Service) availableLocations(ctx context.Context, userID int64, e repo.TblEventType) ([]repo.MeetingLocation, error) {
	available := make([]repo.MeetingLocation, 0)

	for _, option := range eventLocationOptions(e) {
		if isVideo(option.Type) && option.URL == "" {
			if s.video == nil {
				continue
			}

			ready, err := s.video.VideoReady(ctx, userID, option.Type)
			if err != nil {
				slog.ErrorContext(ctx, "failed to check the video provider is ready for the meeting location", app.ErrAttr(err), slog.Int64("user_id", userID))

				return nil, err
			}

			if !ready {
				continue
			}
		}

		available = append(available, option)
	}

	return available, nil
}

func eventLocationOptions(e repo.TblEventType) []repo.MeetingLocation {
	var options []repo.MeetingLocation

	if json.Unmarshal(e.LocationOptions, &options) != nil || len(options) == 0 {
		return []repo.MeetingLocation{{Type: e.Location, URL: e.LocationURL, Address: e.LocationAddress}}
	}

	return options
}

func linkZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return zone
}

func publicRecurring(e repo.TblEventType) *PublicRecurring {
	if e.RecurringMax == 0 {
		return nil
	}

	return &PublicRecurring{IntervalWeeks: e.RecurringIntervalWeeks, MaxOccurrences: e.RecurringMax}
}

func (s *Service) bookUserSeries(ctx context.Context, u repo.TblUser, e repo.TblEventType, o offer, g guest, tpl repo.TblBooking, selected repo.MeetingLocation, count int) (BookResponse, error) {
	startsAt, err := seriesStarts(linkRecurrence(e), o, g.start, count)
	if err != nil {
		return BookResponse{}, err
	}

	bs, err := s.bookSeries(ctx, o, g, tpl, startsAt)
	if err != nil {
		return BookResponse{}, err
	}

	place := bookedPlace{location: selected.Type, address: selected.Address, url: selected.URL}
	s.bookedSeries(ctx, bs, []int64{u.ID}, place)

	first := bs[0]

	return BookResponse{
		UID:         first.UID,
		Start:       first.StartAt.UTC(),
		End:         first.EndAt.UTC(),
		Hosts:       []string{u.Name},
		LocationURL: selected.URL,
		Status:      first.Status,
		Sessions:    sessions(bs),
	}, nil
}
