package booking

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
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

	account, err := s.paymentAccount(ctx, e)
	if err != nil {
		return BookResponse{}, err
	}

	selected, err := s.chooseLocation(ctx, u.ID, e, req.Location)
	if err != nil {
		return BookResponse{}, err
	}

	locationOption, err := json.Marshal(selected)
	if err != nil {
		return BookResponse{}, err
	}

	minutes, err := chooseDuration(e, req.Duration)
	if err != nil {
		return BookResponse{}, err
	}

	o := userOffer(u, e, minutes)
	tpl := repo.TblBooking{
		Title:          e.Title,
		EventTypeID:    &e.ID,
		Status:         repo.BookingAccepted,
		LocationOption: locationOption,
	}

	now := s.now().UTC()

	if account != "" {
		deadline := now.Add(paymentTTL)
		tpl.Status, tpl.PaymentExpiresAt = repo.BookingAwaitingPay, &deadline
	}

	b, created, err := s.book(ctx, o, g, tpl)
	if err != nil {
		return BookResponse{}, err
	}

	checkoutURL := ""

	switch {
	case created && account != "":
		checkoutURL, err = s.startCheckout(ctx, b, e, u.Name, account, now)
		if err != nil {
			return BookResponse{}, err
		}
	case created:
		shared := int64(0)

		if o.rule != nil {
			shared = e.ID
		}

		place := bookedPlace{location: selected.Type, address: selected.Address, url: selected.URL, sharedLink: shared}
		hostIDs := []int64{u.ID}
		s.booked(ctx, b, hostIDs, place)
	default:
		if b.Status == repo.BookingAwaitingPay {
			if p, ok, err := s.paymentFor(ctx, b.ID); err == nil && ok && p.Status == paymentPending {
				checkoutURL = p.CheckoutURL
			}
		}

		selected = storedLocation(b, e)
	}

	locationURL := selected.URL

	if b.Status == repo.BookingAwaitingPay {
		locationURL = ""
	}

	return BookResponse{UID: b.UID, Start: b.StartAt.UTC(), End: b.EndAt.UTC(), Hosts: []string{u.Name}, LocationURL: locationURL, Status: b.Status, CheckoutURL: checkoutURL}, nil
}

func userOffer(u repo.TblUser, e repo.TblEventType, minutes int) offer {
	return offer{
		userID:    u.ID,
		dur:       time.Duration(minutes) * time.Minute,
		rule:      linkSeatRule(e),
		showSeats: e.SeatsShowAvailability,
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

func storedLocation(b repo.TblBooking, e repo.TblEventType) repo.MeetingLocation {
	var stored repo.MeetingLocation

	if json.Unmarshal(b.LocationOption, &stored) == nil && stored.Type != "" {
		return stored
	}

	return repo.MeetingLocation{Type: e.Location, URL: e.LocationURL, Address: e.LocationAddress}
}

func (s *Service) host(ctx context.Context, handle string) (repo.TblUser, error) {
	if handle == "" || utf8.RuneCountInString(handle) > maxHandleRunes {
		return repo.TblUser{}, &app.Err_NotFound
	}

	u, err := s.people.UserByHandle(ctx, handle)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblUser{}, &app.Err_NotFound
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
		ID:              strconv.FormatInt(e.ID, 10),
		Title:           e.Title,
		Slug:            e.Slug,
		Description:     e.Description,
		DurationMinutes: e.DurationMinutes,
		DurationOptions: repo.ParseDurationOptions(e.DurationOptions),
		Location:        options[0].Type,
		LocationAddress: options[0].Address,
		LocationOptions: types,
		Price:           publicPrice(e),
		Seats:           publicSeats(e),
		Questions:       visibleQuestions(repo.ParseQuestions(e.Questions)),
	}
}

func publicPrice(e repo.TblEventType) *PublicPrice {
	if e.PriceCents == 0 {
		return nil
	}

	return &PublicPrice{AmountCents: e.PriceCents, Currency: e.Currency}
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
