package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/awsses"
)

type Notifier struct {
	repo        repo.BookingLookup
	sender      awsses.Sender
	frontendURL string
	now         func() time.Time
	inflight    sync.WaitGroup
}

func New(
	r repo.BookingLookup,
	sender awsses.Sender,
	frontendURL string,
	now func() time.Time,
) *Notifier {
	return &Notifier{
		repo:        r,
		sender:      sender,
		frontendURL: strings.TrimRight(frontendURL, "/"),
		now:         now,
	}
}

func (n *Notifier) BookingConfirmed(ctx context.Context, uid, meetingURL string) {

	n.background(ctx, "booking confirmation emails not sent", func(nt notice, stamp time.Time) []awsses.Message {

		if strings.HasPrefix(meetingURL, "https://meet.google.com/") {
			nt.where = "Google Meet: " + meetingURL
		}

		ev := icsEvent{method: icsMethodRequest, sequence: sequenceBooked, stamp: stamp}
		out := make([]awsses.Message, 0, len(nt.hosts)+1)
		guestEv := ev
		guestEv.url = nt.manageURL
		out = append(out, guestConfirmed(nt, buildICS(nt, guestEv)))

		for _, g := range nt.guests {
			out = append(out, extraGuestConfirmed(nt, g, buildICS(nt, ev)))
		}

		hostICS := buildICS(nt, ev)

		for _, h := range nt.hosts {
			out = append(out, hostBooked(nt, h, hostICS))
		}

		return out
	}, uid)
}

func (n *Notifier) BookingCanceledByHost(ctx context.Context, uid string) {
	n.background(ctx, "booking cancellation emails not sent", func(nt notice, stamp time.Time) []awsses.Message {
		return cancellationMessages(nt, stamp, true)
	}, uid)
}

func (n *Notifier) BookingCanceledByGuest(ctx context.Context, uid string) {
	n.background(ctx, "booking cancellation emails not sent", func(nt notice, stamp time.Time) []awsses.Message {
		return cancellationMessages(nt, stamp, false)
	}, uid)
}

func (n *Notifier) SeriesConfirmed(ctx context.Context, uids []string) {
	n.backgroundSeries(ctx, "booking confirmation emails not sent", uids, func(nt notice, stamp time.Time) []awsses.Message {
		ev := icsEvent{method: icsMethodRequest, sequence: sequenceBooked, stamp: stamp}
		guestEv := ev
		guestEv.url = nt.manageURL
		out := []awsses.Message{guestConfirmed(nt, buildICS(nt, guestEv))}

		for _, g := range nt.guests {
			out = append(out, extraGuestConfirmed(nt, g, buildICS(nt, ev)))
		}

		hostICS := buildICS(nt, ev)

		for _, h := range nt.hosts {
			out = append(out, hostBooked(nt, h, hostICS))
		}

		return out
	})
}

func (n *Notifier) SeriesCanceled(ctx context.Context, uids []string, byHost bool) {
	n.backgroundSeries(ctx, "booking cancellation emails not sent", uids, func(nt notice, stamp time.Time) []awsses.Message {
		return cancellationMessages(nt, stamp, byHost)
	})
}

func (n *Notifier) backgroundSeries(ctx context.Context, failMsg string, uids []string, build func(notice, time.Time) []awsses.Message) {
	if len(uids) == 0 {
		return
	}

	if len(uids) == 1 {
		n.background(ctx, failMsg, build, uids[0])
		return
	}

	ctx = context.WithoutCancel(ctx)

	n.inflight.Add(1)

	go func() {
		defer n.inflight.Done()

		ctx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()

		all := make([]notice, 0, len(uids))

		for _, uid := range uids {
			nt, err := n.load(ctx, uid)
			if err != nil {
				slog.ErrorContext(ctx, failMsg, slog.String("stage", "load"), slog.Int("failed", 1), slog.Int("total", len(uids)))
				return
			}

			all = append(all, nt)
		}

		first := all[0]
		first.series = all
		msgs := build(first, n.now().UTC())
		n.deliver(ctx, failMsg, msgs)
	}()
}

func cancellationMessages(nt notice, stamp time.Time, byHost bool) []awsses.Message {
	event := icsEvent{method: icsMethodCancel, sequence: sequenceCanceled, stamp: stamp}
	attachment := buildICS(nt, event)
	out := make([]awsses.Message, 0, len(nt.guests)+len(nt.hosts)+1)
	if byHost {
		guestEvent := event
		guestEvent.url = nt.manageURL
		out = append(out, guestCanceled(nt, buildICS(nt, guestEvent)))
	} else {
		for _, h := range nt.hosts {
			out = append(out, hostCanceled(nt, h, attachment))
		}
	}
	for _, guest := range nt.guests {
		out = append(out, extraGuestCanceled(nt, guest, byHost, attachment))
	}
	return out
}

func (n *Notifier) background(ctx context.Context, failMsg string, build func(notice, time.Time) []awsses.Message, uid string) {
	ctx = context.WithoutCancel(ctx)

	n.inflight.Add(1)

	go func() {
		defer n.inflight.Done()

		ctx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()

		nt, err := n.load(ctx, uid)
		if err != nil {
			slog.ErrorContext(ctx, failMsg, slog.String("stage", "load"), slog.Int("failed", 1), slog.Int("total", 1))
			return
		}

		msgs := build(nt, n.now().UTC())
		n.deliver(ctx, failMsg, msgs)
	}()
}

// Wait blocks until every email already queued has been sent or ctx ends. Call it on shutdown.
func (n *Notifier) Wait(ctx context.Context) {
	done := make(chan struct{})

	go func() {
		n.inflight.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		slog.Error("emails still sending at shutdown")
	}
}

// deliver sends msgs with a few in flight at once, so one slow recipient cannot starve the rest.
func (n *Notifier) deliver(ctx context.Context, failMsg string, msgs []awsses.Message) {
	var failed atomic.Int32
	var wg sync.WaitGroup
	slots := make(chan struct{}, sendConcurrency)

	for _, m := range msgs {
		slots <- struct{}{}
		wg.Add(1)

		go func() {
			defer wg.Done()
			defer func() { <-slots }()

			if err := n.send(ctx, m); err != nil {
				failed.Add(1)
				slog.ErrorContext(ctx, "booking email not sent", slog.String("error", err.Error()))
			}
		}()
	}

	wg.Wait()

	if f := failed.Load(); f > 0 {
		slog.ErrorContext(ctx, failMsg, slog.String("stage", "send"), slog.Int("failed", int(f)), slog.Int("total", len(msgs)))
	}
}

// send retries transient failures with backoff. A rejection is permanent for that message, so
// it is not retried, except once without the calendar attachment, which is the usual cause.
func (n *Notifier) send(ctx context.Context, m awsses.Message) error {
	err := n.sendWithRetry(ctx, m)

	if errors.Is(err, awsses.ErrRejected) && len(m.Attachments) > 0 {
		slog.ErrorContext(ctx, "email with calendar invite was rejected by the mail provider", app.ErrAttr(err), slog.Int("attachments", len(m.Attachments)))
		m.Attachments = nil
		return n.sendWithRetry(ctx, m)
	}

	return err
}

func (n *Notifier) sendWithRetry(ctx context.Context, m awsses.Message) error {
	var err error

	for attempt := 0; attempt <= len(retryBackoff); attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(retryBackoff[attempt-1]):
			case <-ctx.Done():
				return err
			}
		}

		err = n.sender.Send(ctx, m)
		if err == nil || errors.Is(err, awsses.ErrRejected) {
			return err
		}

		slog.WarnContext(ctx, "email send failed, will retry", slog.Int("attempt", attempt+1), app.ErrAttr(err))
	}

	return err
}

func (n *Notifier) load(ctx context.Context, uid string) (notice, error) {
	v, err := n.repo.BookingByUID(ctx, uid)
	if err != nil {
		return notice{}, err
	}

	ids := []int64{v.Booking.ID}
	hosts, err := n.repo.BookingHosts(ctx, ids)
	if err != nil {
		return notice{}, err
	}

	return toNotice(v, hosts, n.frontendURL), nil
}

func toNotice(v repo.BookingView, hosts []repo.BookingHost, frontendURL string) notice {
	b := v.Booking
	out := notice{
		uid:             b.UID,
		title:           b.Title,
		start:           b.StartAt.UTC(),
		end:             b.EndAt.UTC(),
		notes:           b.Notes,
		answers:         parseAnswers(b.Answers),
		guests:          parseGuests(b.GuestEmails),
		reason:          b.CancelReason,
		where:           where(v),
		guest:           person{name: b.AttendeeName, email: b.AttendeeEmail, zone: b.AttendeeTimeZone, phone: b.AttendeePhone},
		hosts:           make([]person, 0, len(hosts)),
		manageURL:       frontendURL + "/booking?uid=" + b.UID,
		hostBookingsURL: frontendURL + "/bookings",
	}

	for _, h := range hosts {
		out.hosts = append(out.hosts, person{name: app.DisplayName(h.Name, h.Email), email: h.Email, zone: h.TimeZone})
	}

	return out
}

func where(v repo.BookingView) string {
	switch v.Location {
	case "in-person":
		return v.LocationAddress
	case "custom":
		return v.LocationURL
	}

	label, ok := locationLabels[v.Location]
	if !ok {
		return ""
	}

	if url := v.JoinURL(); url != "" {
		return label + ": " + url
	}

	if v.Location == "phone" {
		return label
	}

	return label + " (the host will share the link)"
}

func parseAnswers(raw []byte) []repo.Answer {
	var out []repo.Answer

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}

	return out
}

func parseGuests(raw []byte) []string {
	var out []string

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}

	return out
}
