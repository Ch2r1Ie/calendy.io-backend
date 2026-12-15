package pass

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
	"backend/http/stripe"
)

type Store interface {
	repo.OfferRepository
	repo.PassStore
	repo.EventTypeRepository
	repo.UserRepository
}

type accounts interface {
	PaymentAccount(ctx context.Context, userID int64) (string, error)
}

type notifier interface {
	PassPurchased(ctx context.Context, to, holder, offer, host, code, link string)
}

type Payments struct {
	Accounts    accounts
	Gateway     stripe.Client
	FrontendURL string
}

type Service struct {
	repo     Store
	pay      Payments
	notifier notifier
	now      func() time.Time
}

func NewService(r Store, pay Payments, n notifier, now func() time.Time) *Service {
	return &Service{repo: r, pay: pay, notifier: n, now: now}
}

func (s *Service) Offers(ctx context.Context, userID int64) (OffersResponse, error) {
	rows, err := s.repo.Offers(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's pass offers", app.ErrAttr(err), slog.Int64("user_id", userID))

		return OffersResponse{}, err
	}

	out := OffersResponse{Offers: make([]Offer, 0, len(rows))}
	for _, r := range rows {
		out.Offers = append(out.Offers, toOffer(r))
	}

	return out, nil
}

func (s *Service) CreateOffer(ctx context.Context, userID int64, req OfferRequest) (Offer, error) {
	o, err := s.build(ctx, userID, req)
	if err != nil {
		return Offer{}, err
	}

	existing, err := s.repo.Offers(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's existing offers before creating one", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Offer{}, err
	}

	if len(existing) >= maxOffers {
		return Offer{}, &app.Err_Conflict
	}

	o.CreatedAt = s.now().UTC()

	row, err := s.repo.AddOffer(ctx, o)
	if err != nil {
		slog.ErrorContext(ctx, "failed to create the pass offer", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Offer{}, err
	}

	return toOffer(row), nil
}

func (s *Service) UpdateOffer(ctx context.Context, userID, id int64, req OfferRequest) (Offer, error) {
	if _, err := s.repo.Offer(ctx, userID, id); errors.Is(err, repo.ErrNotFound) {
		return Offer{}, &app.Err_NotFound
	} else if err != nil {
		slog.ErrorContext(ctx, "failed to load the pass offer to update", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Offer{}, err
	}

	o, err := s.build(ctx, userID, req)
	if err != nil {
		return Offer{}, err
	}

	o.ID, o.UpdatedAt = id, s.now().UTC()

	row, err := s.repo.UpdateOffer(ctx, o)
	if errors.Is(err, repo.ErrNotFound) {
		return Offer{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to save the pass offer changes", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))

		return Offer{}, err
	}

	cur, err := s.repo.Offer(ctx, userID, id)
	if err != nil {
		return toOffer(row), nil
	}

	return toOffer(cur), nil
}

func (s *Service) DeleteOffer(ctx context.Context, userID, id int64) error {
	err := s.repo.DeleteOffer(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to delete the pass offer", app.ErrAttr(err), slog.Int64("user_id", userID), slog.Int64("id", id))
	}

	return err
}

func (s *Service) HostPasses(ctx context.Context, userID int64) (HostPassesResponse, error) {
	rows, err := s.repo.HostPasses(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's sold passes", app.ErrAttr(err), slog.Int64("user_id", userID))

		return HostPassesResponse{}, err
	}

	out := HostPassesResponse{Passes: make([]HostPass, 0, len(rows))}

	for _, p := range rows {
		out.Passes = append(out.Passes, HostPass{
			ID: strconv.FormatInt(p.ID, 10), OfferName: p.OfferName, Kind: p.Kind, HolderName: p.HolderName, HolderEmail: p.HolderEmail,
			Status: p.Status, Credits: p.Credits, Used: p.Used, PriceCents: p.PriceCents, Currency: p.Currency, ExpiresAt: p.ExpiresAt,
			PeriodEnd: p.PeriodEnd, CancelsAtPeriodEnd: p.CancelAtPeriodEnd, CreatedAt: p.CreatedAt,
		})
	}

	return out, nil
}

func (s *Service) build(ctx context.Context, userID int64, req OfferRequest) (repo.TblOffer, error) {
	name := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)
	currency := strings.ToLower(strings.TrimSpace(req.Currency))
	minimum, known := app.MinPriceCents[currency]

	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes || utf8.RuneCountInString(desc) > maxDescRunes || !known {
		return repo.TblOffer{}, &app.Err_InvalidRequest
	}

	if req.Kind != repo.OfferPackage && req.Kind != repo.OfferMembership {
		return repo.TblOffer{}, &app.Err_InvalidRequest
	}

	if req.Credits < 1 || req.Credits > maxCredits || req.PriceCents < minimum || req.PriceCents > maxPriceCents {
		return repo.TblOffer{}, &app.Err_InvalidRequest
	}

	if req.ValidDays < 0 || req.ValidDays > maxValidDays || (req.Kind == repo.OfferMembership && req.ValidDays != 0) {
		return repo.TblOffer{}, &app.Err_InvalidRequest
	}

	links, err := s.checkLinks(ctx, userID, req.LinkIDs)
	if err != nil {
		return repo.TblOffer{}, err
	}

	return repo.TblOffer{
		UserID: userID, Kind: req.Kind, Name: name, Description: desc, Credits: req.Credits, PriceCents: req.PriceCents,
		Currency: currency, ValidDays: req.ValidDays, EventTypeIDs: repo.EncodeLinkIDs(links), Active: req.Active == nil || *req.Active,
	}, nil
}

func (s *Service) checkLinks(ctx context.Context, userID int64, raw []string) ([]int64, error) {
	if len(raw) > maxLinks {
		return nil, &app.Err_InvalidRequest
	}

	out := []int64{}
	if len(raw) == 0 {
		return out, nil
	}

	owned, err := s.repo.EventTypes(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's event types to validate offer links", app.ErrAttr(err), slog.Int64("user_id", userID))

		return nil, err
	}

	mine := make(map[int64]bool, len(owned))
	for _, e := range owned {
		mine[e.ID] = true
	}

	seen := map[int64]bool{}

	for _, r := range raw {
		id, err := strconv.ParseInt(r, 10, 64)
		if err != nil || !mine[id] {
			return nil, &app.Err_InvalidRequest
		}

		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}

	return out, nil
}

func (s *Service) host(ctx context.Context, handle string) (repo.TblUser, error) {
	if handle == "" || utf8.RuneCountInString(handle) > 64 {
		return repo.TblUser{}, &app.Err_NotFound
	}

	u, err := s.repo.UserByHandle(ctx, handle)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblUser{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host by handle for passes", app.ErrAttr(err), slog.String("handle", handle))
	}

	return u, err
}

func (s *Service) LinkOffers(ctx context.Context, handle, slug string) (PublicOffersResponse, error) {
	out := PublicOffersResponse{Offers: []PublicOffer{}}

	u, err := s.host(ctx, handle)
	if err != nil {
		return out, err
	}

	e, err := s.repo.EventTypeBySlug(ctx, u.ID, slug)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && e.Hidden) {
		return out, &app.Err_NotFound
	}

	if err != nil {
		return out, err
	}

	if s.pay.Gateway == nil {
		return out, nil
	}

	account, err := s.pay.Accounts.PaymentAccount(ctx, u.ID)
	if err != nil || account == "" {
		slog.ErrorContext(ctx, "failed to find the host's payment account for link offers", app.ErrAttr(err), slog.String("handle", handle), slog.String("slug", slug))

		return out, err
	}

	rows, err := s.repo.ActiveOffers(ctx, u.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's active offers for the link", app.ErrAttr(err), slog.String("handle", handle), slog.String("slug", slug))

		return out, err
	}

	for _, o := range rows {
		if o.AppliesTo(e.ID) {
			out.Offers = append(out.Offers, PublicOffer{
				ID: strconv.FormatInt(o.ID, 10), Kind: o.Kind, Name: o.Name, Description: o.Description, Credits: o.Credits,
				PriceCents: o.PriceCents, Currency: o.Currency, ValidDays: o.ValidDays,
			})
		}
	}

	return out, nil
}

func (s *Service) Buy(ctx context.Context, handle string, offerID int64, req BuyRequest) (BuyResponse, error) {
	u, err := s.host(ctx, handle)
	if err != nil {
		return BuyResponse{}, err
	}

	name := strings.TrimSpace(req.Name)
	addr, err := mail.ParseAddress(strings.TrimSpace(req.Email))

	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes || err != nil || addr.Name != "" || utf8.RuneCountInString(addr.Address) > maxEmailRunes {
		return BuyResponse{}, &app.Err_InvalidRequest
	}

	o, err := s.repo.OfferByID(ctx, offerID)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && (o.UserID != u.ID || !o.Active)) {
		return BuyResponse{}, &app.Err_NotFound
	}

	if err != nil {
		return BuyResponse{}, err
	}

	if s.pay.Gateway == nil {
		return BuyResponse{}, &app.Err_PaymentFailed
	}

	account, err := s.pay.Accounts.PaymentAccount(ctx, u.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to find the host's payment account to sell a pass", app.ErrAttr(err), slog.String("handle", handle), slog.Int64("offer_id", offerID))

		return BuyResponse{}, err
	}

	if account == "" {
		return BuyResponse{}, &app.Err_PaymentFailed
	}

	code, err := newCode()
	if err != nil {
		return BuyResponse{}, err
	}

	now := s.now().UTC()
	label := o.Name + " with " + u.Name
	page := s.pay.FrontendURL + "/pass?" + url.Values{"code": {code}}.Encode()

	checkout, err := s.pay.Gateway.CreateCheckout(ctx, account, stripe.CheckoutInput{
		Description: app.LimitRunes(label, 120),
		Email:       addr.Address,
		AmountCents: o.PriceCents,
		Currency:    o.Currency,
		SuccessURL:  page + "&payment=done",
		CancelURL:   page + "&payment=canceled",
		ExpiresAt:   now.Add(checkoutTTL),
		Monthly:     o.Kind == repo.OfferMembership,
		Methods:     []string{"card"},
	})
	if err != nil {
		slog.ErrorContext(ctx, "failed to start the pass checkout session", app.ErrAttr(err), slog.Int64("host_id", u.ID), slog.Int64("offer_id", o.ID), slog.String("kind", o.Kind), slog.Int("amount_cents", o.PriceCents))
		return BuyResponse{}, &app.Err_PaymentFailed
	}

	_, err = s.repo.AddPass(ctx, repo.TblPass{
		UserID: u.ID, OfferID: o.ID, Kind: o.Kind, OfferName: o.Name, Credits: o.Credits, PriceCents: o.PriceCents, Currency: o.Currency,
		EventTypeIDs: o.EventTypeIDs, Code: code, HolderName: name, HolderEmail: addr.Address, Status: repo.PassPending,
		StripeAccountID: account, CheckoutSessionID: checkout.SessionID, CheckoutURL: checkout.URL, CreatedAt: now,
	})
	if err != nil {
		if expireErr := s.pay.Gateway.ExpireCheckout(ctx, account, checkout.SessionID); expireErr != nil {
			slog.ErrorContext(ctx, "failed to expire the checkout session after the pass could not be saved", app.ErrAttr(expireErr), slog.Int64("host_id", u.ID), slog.Int64("offer_id", o.ID))
		}

		return BuyResponse{}, err
	}

	slog.InfoContext(ctx, "pass.checkout_started", slog.Int64("host_id", u.ID), slog.Int64("offer_id", o.ID), slog.String("kind", o.Kind), slog.Int("amount_cents", o.PriceCents))

	return BuyResponse{Code: code, CheckoutURL: checkout.URL}, nil
}

func newCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}

	return string(b), nil
}

func (s *Service) Info(ctx context.Context, code string) (PassInfo, error) {
	p, err := s.byCode(ctx, code)
	if err != nil {
		return PassInfo{}, err
	}

	if p.Status == repo.PassPending {
		p, err = s.settle(ctx, p)
		if err != nil {
			return PassInfo{}, err
		}
	}

	host, err := s.repo.User(ctx, p.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the pass host for the pass info", app.ErrAttr(err))

		return PassInfo{}, err
	}

	out := PassInfo{
		Code:              p.Code,
		Kind:              p.Kind,
		Name:              p.OfferName,
		HostName:          host.Name,
		HostHandle:        host.Handle,
		HolderName:        p.HolderName,
		Status:            p.Status,
		Credits:           p.Credits,
		Used:              p.Used,
		Left:              p.Left(),
		PriceCents:        p.PriceCents,
		Currency:          p.Currency,
		ExpiresAt:         p.ExpiresAt,
		PeriodEnd:         p.PeriodEnd,
		CancelAtPeriodEnd: p.CancelAtPeriodEnd,
		Links:             []PassLink{},
		Sessions:          []PassSession{},
	}

	if p.Status == repo.PassPending {
		out.CheckoutURL = p.CheckoutURL
		return out, nil
	}

	if !p.Usable(s.now().UTC()) {
		out.Left = 0
	}

	links, err := s.repo.EventTypes(ctx, p.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the host's event types for the pass info", app.ErrAttr(err))

		return PassInfo{}, err
	}

	for _, e := range links {
		if !e.Hidden && e.Kind == "personal" && p.AppliesTo(e.ID) {
			out.Links = append(out.Links, PassLink{Slug: e.Slug, Title: e.Title})
		}
	}

	bookings, err := s.repo.PassBookings(ctx, p.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the bookings made with the pass", app.ErrAttr(err))

		return PassInfo{}, err
	}

	for _, b := range bookings {
		out.Sessions = append(out.Sessions, PassSession{UID: b.UID, Title: b.Title, Start: b.StartAt.UTC(), Status: b.Status})
	}

	return out, nil
}

func (s *Service) byCode(ctx context.Context, raw string) (repo.PassView, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if len(code) != codeLength {
		return repo.PassView{}, &app.Err_NotFound
	}

	p, err := s.repo.PassByCode(ctx, code)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.PassView{}, &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to load the pass by its code", app.ErrAttr(err))
	}

	return p, err
}

func (s *Service) Cancel(ctx context.Context, code string) (PassInfo, error) {
	p, err := s.byCode(ctx, code)
	if err != nil {
		return PassInfo{}, err
	}

	if p.Kind != repo.OfferMembership || p.Status != repo.PassActive || p.StripeSubscriptionID == "" || s.pay.Gateway == nil {
		return PassInfo{}, &app.Err_InvalidRequest
	}

	if !p.CancelAtPeriodEnd {
		if err := s.pay.Gateway.CancelSubscriptionAtPeriodEnd(ctx, p.StripeAccountID, p.StripeSubscriptionID); err != nil {
			slog.ErrorContext(ctx, "failed to cancel the membership subscription at period end", app.ErrAttr(err), slog.Int64("pass_id", p.ID), slog.Int64("host_id", p.UserID))
			return PassInfo{}, &app.Err_PaymentFailed
		}

		if err := s.repo.MarkPassCancel(ctx, p.ID, s.now().UTC()); err != nil && !errors.Is(err, repo.ErrNotFound) {
			slog.ErrorContext(ctx, "failed to mark the pass as cancelling", app.ErrAttr(err))

			return PassInfo{}, err
		}
	}

	return s.Info(ctx, p.Code)
}

func (s *Service) settle(ctx context.Context, p repo.PassView) (repo.PassView, error) {
	if s.pay.Gateway == nil || p.Status != repo.PassPending {
		return p, nil
	}

	state, err := s.pay.Gateway.Checkout(ctx, p.StripeAccountID, p.CheckoutSessionID)
	if err != nil {
		return p, &app.Err_PaymentFailed
	}

	now := s.now().UTC()

	switch {
	case state.Status == stripe.SessionComplete && state.PaymentStatus == stripe.PaymentPaid:
		if err := s.activate(ctx, p, state, now); err != nil {
			return p, err
		}
	case state.Status == stripe.SessionExpired:
		if err := s.repo.ExpirePass(ctx, p.ID, now); err != nil {
			slog.ErrorContext(ctx, "failed to expire the unpaid pass", app.ErrAttr(err), slog.Int64("pass_id", p.ID))

			return p, err
		}
	default:
		return p, nil
	}

	return s.repo.PassByCode(ctx, p.Code)
}

func (s *Service) activate(ctx context.Context, p repo.PassView, state stripe.CheckoutState, now time.Time) error {
	a := repo.PassActivation{Now: now, SubscriptionID: state.SubscriptionID}

	if p.Kind == repo.OfferMembership {
		if state.SubscriptionID == "" {
			slog.ErrorContext(ctx, "checkout completed without a subscription for the membership pass", slog.String("error", "missing subscription"), slog.Int64("pass_id", p.ID), slog.Int64("host_id", p.UserID))

			return &app.Err_PaymentFailed
		}

		sub, err := s.pay.Gateway.Subscription(ctx, p.StripeAccountID, state.SubscriptionID)
		if err != nil || sub.PeriodEnd.IsZero() {
			slog.ErrorContext(ctx, "failed to read the membership subscription for the pass", app.ErrAttr(err), slog.Int64("pass_id", p.ID), slog.Int64("host_id", p.UserID))

			return &app.Err_PaymentFailed
		}

		a.PeriodStart, a.PeriodEnd = &sub.PeriodStart, &sub.PeriodEnd
	} else if p.Credits > 0 {
		if offer, err := s.repo.OfferByID(ctx, p.OfferID); err == nil && offer.ValidDays > 0 {
			t := now.AddDate(0, 0, offer.ValidDays)
			a.ExpiresAt = &t
		}
	}

	amount, currency := state.AmountCents, strings.ToLower(state.Currency)
	if currency == "" {
		currency = p.Currency
	}

	a.Payment = repo.TblPassPayment{Kind: repo.PassPurchase, InvoiceID: state.InvoiceID, PaymentIntentID: state.PaymentIntentID, AmountCents: amount, Currency: currency, CreatedAt: now}

	first, err := s.repo.ActivatePass(ctx, p.ID, a)
	if err != nil {
		slog.ErrorContext(ctx, "failed to activate the paid pass", app.ErrAttr(err))

		return err
	}

	if first {
		slog.InfoContext(ctx, "pass.activated", slog.Int64("pass_id", p.ID), slog.Int64("host_id", p.UserID), slog.String("kind", p.Kind), slog.Int("amount_cents", a.Payment.AmountCents), slog.String("currency", a.Payment.Currency))
	}

	if first && s.notifier != nil {
		host, err := s.repo.User(ctx, p.UserID)
		if err == nil {
			s.notifier.PassPurchased(ctx, p.HolderEmail, p.HolderName, p.OfferName, host.Name, p.Code, s.pay.FrontendURL+"/pass?"+url.Values{"code": {p.Code}}.Encode())
		}
	}

	return nil
}

func (s *Service) Webhook(ctx context.Context, ev stripe.Event) error {
	switch ev.Type {
	case stripe.EventCheckoutCompleted, stripe.EventCheckoutExpired, stripe.EventAsyncPaymentPaid:
		p, err := s.repo.PassBySession(ctx, ev.ObjectID)
		if errors.Is(err, repo.ErrNotFound) {
			return nil
		}

		if err != nil {
			slog.ErrorContext(ctx, "failed to load the pass for the completed checkout webhook", app.ErrAttr(err))

			return err
		}

		if ev.Account != "" && ev.Account != p.StripeAccountID {
			return nil
		}

		_, err = s.settle(ctx, p)

		return err
	case stripe.EventInvoicePaid:
		if ev.SubscriptionID == "" || ev.BillingReason == "subscription_create" || ev.PeriodEnd.IsZero() {
			return nil
		}

		payment := repo.TblPassPayment{
			Kind: repo.PassRenewal, InvoiceID: ev.InvoiceID, PaymentIntentID: ev.PaymentIntentID, AmountCents: ev.AmountPaidCents,
			Currency: strings.ToLower(ev.Currency), CreatedAt: s.now().UTC(),
		}

		found, err := s.repo.RenewPass(ctx, ev.Account, ev.SubscriptionID, ev.PeriodStart, ev.PeriodEnd, payment)
		if err != nil {
			slog.ErrorContext(ctx, "failed to record the membership renewal from the webhook", app.ErrAttr(err), slog.String("event_id", ev.ID), slog.String("invoice_id", ev.InvoiceID))

			return err
		}

		if !found {
			slog.ErrorContext(ctx, "membership renewal for an unknown subscription", slog.String("event_id", ev.ID), slog.String("invoice_id", ev.InvoiceID), slog.String("subscription_id", ev.SubscriptionID))
			return nil
		}

		slog.InfoContext(ctx, "pass.renewed", slog.String("invoice_id", ev.InvoiceID), slog.Int("amount_cents", ev.AmountPaidCents), slog.String("currency", payment.Currency))

		return nil
	case stripe.EventSubDeleted:
		if err := s.repo.EndPass(ctx, ev.Account, ev.ObjectID, s.now().UTC()); err != nil {
			slog.ErrorContext(ctx, "failed to end the pass after the subscription was deleted", app.ErrAttr(err), slog.String("event_id", ev.ID), slog.String("subscription_id", ev.ObjectID))

			return err
		}

		slog.InfoContext(ctx, "pass.ended", slog.String("subscription_id", ev.ObjectID))

		return nil
	}

	return nil
}

func toOffer(o repo.TblOffer) Offer {
	ids := repo.ParseOfferLinks(o.EventTypeIDs)
	links := make([]string, len(ids))

	for i, id := range ids {
		links[i] = strconv.FormatInt(id, 10)
	}

	return Offer{
		ID: strconv.FormatInt(o.ID, 10), Kind: o.Kind, Name: o.Name, Description: o.Description, Credits: o.Credits, PriceCents: o.PriceCents,
		Currency: o.Currency, ValidDays: o.ValidDays, LinkIDs: links, Active: o.Active, CreatedAt: o.CreatedAt,
	}
}
