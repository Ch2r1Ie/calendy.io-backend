package notify

import (
	"strings"
	"testing"
	"time"

	"backend/http/email"
)

func TestBookingEmailsUseRecipientManagementLinks(t *testing.T) {
	n := notice{
		title: "Consultation", guest: person{name: "Guest", email: "guest@example.test"},
		manageURL:       "http://localhost:3001/booking?uid=test-token",
		hostBookingsURL: "http://localhost:3001/bookings",
	}
	host := hostBooked(n, person{email: "host@example.test"}, email.Attachment{})
	guest := guestConfirmed(n, email.Attachment{})
	for _, body := range []string{host.Text, host.HTML} {
		if !strings.Contains(body, n.hostBookingsURL) || strings.Contains(body, n.manageURL) {
			t.Error("host email should link to the host dashboard, not the guest management URL")
		}
	}
	for _, body := range []string{guest.Text, guest.HTML} {
		if !strings.Contains(body, n.manageURL) {
			t.Error("guest email should include the guest management URL")
		}
	}
}

func TestCancellationNotifiesAdditionalGuests(t *testing.T) {
	n := notice{
		title: "Group meeting", guest: person{name: "Booker", email: "booker@example.test", zone: "UTC"},
		guests:    []string{"one@example.test", "two@example.test"},
		hosts:     []person{{name: "Host", email: "host@example.test", zone: "UTC"}},
		manageURL: "http://localhost:3001/booking?uid=private-token", reason: "Schedule change",
	}
	for _, tc := range []struct {
		name    string
		byHost  bool
		primary string
	}{
		{"host cancellation", true, "booker@example.test"},
		{"guest cancellation", false, "host@example.test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			messages := cancellationMessages(n, time.Now(), tc.byHost)
			seen := map[string]email.Message{}
			for _, m := range messages {
				seen[m.To] = m
			}
			for _, to := range []string{tc.primary, "one@example.test", "two@example.test"} {
				m, ok := seen[to]
				if !ok {
					t.Errorf("missing cancellation email to %s", to)
					continue
				}
				if len(m.Attachments) != 1 || m.Attachments[0].Filename != "cancel.ics" {
					t.Errorf("missing cancellation calendar attachment for %s", to)
				}
				if to != n.guest.email && strings.Contains(m.Text+m.HTML, n.manageURL) {
					t.Errorf("private guest link leaked to %s", to)
				}
			}
			if len(messages) != 3 {
				t.Errorf("got %d messages, want 3", len(messages))
			}
		})
	}
}

func TestSeriesEmailListsEverySessionAndOneCalendarFile(t *testing.T) {
	day := func(d int) notice {
		start := time.Date(2026, 3, d, 10, 0, 0, 0, time.UTC)
		return notice{
			uid: "uid-" + start.Format("02"), title: "Coaching", start: start, end: start.Add(time.Hour),
			guest:     person{name: "Guest", email: "guest@example.test", zone: "UTC"},
			hosts:     []person{{name: "Host", email: "host@example.test", zone: "UTC"}},
			manageURL: "http://localhost:3001/booking?uid=uid-" + start.Format("02"),
		}
	}

	first := day(2)
	first.series = []notice{first, day(9), day(16)}

	msg := guestConfirmed(first, buildICS(first, icsEvent{method: icsMethodRequest, stamp: time.Now(), url: first.manageURL}))

	for _, want := range []string{"3 sessions", "2 March 2026", "9 March 2026", "16 March 2026"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("email text missing %q:\n%s", want, msg.Text)
		}
	}

	cal := string(buildICS(first, icsEvent{method: icsMethodRequest, stamp: time.Now()}).Content)
	if got := strings.Count(cal, "BEGIN:VEVENT"); got != 3 {
		t.Errorf("calendar file has %d events, want 3", got)
	}

	if strings.Contains(cal, "URL:") {
		t.Error("host/extra-guest calendar file must not carry guest manage links")
	}

	guestCal := string(buildICS(first, icsEvent{method: icsMethodRequest, stamp: time.Now(), url: first.manageURL}).Content)
	if !strings.Contains(guestCal, "uid=uid-09") {
		t.Error("guest calendar file should link each session to its own booking page")
	}
}

func TestReminderEmailsHaveNoCalendarFileAndTheRightLinks(t *testing.T) {
	n := notice{
		title: "Consultation", start: time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC), end: time.Date(2026, 3, 2, 11, 0, 0, 0, time.UTC),
		guest:           person{name: "Guest", email: "guest@example.test", zone: "Asia/Bangkok"},
		hosts:           []person{{name: "Host", email: "host@example.test", zone: "UTC"}},
		manageURL:       "http://localhost:3001/booking?uid=guest-token",
		hostBookingsURL: "http://localhost:3001/bookings",
	}

	guest := guestReminder(n, "about 24 hours")
	host := hostReminder(n, n.hosts[0], "about 24 hours")

	for _, m := range []email.Message{guest, host} {
		if len(m.Attachments) != 0 {
			t.Errorf("reminder to %s should not attach a calendar file", m.To)
		}

		if !strings.Contains(m.Text, "about 24 hours") || strings.Contains(m.Text, "calendar file") {
			t.Errorf("reminder text to %s: %q", m.To, m.Text)
		}
	}

	if !strings.Contains(guest.Text, "17:00") || !strings.Contains(guest.Text, n.manageURL) {
		t.Error("guest reminder should show the guest's local time and their manage link")
	}

	if strings.Contains(host.Text, n.manageURL) || !strings.Contains(host.Text, n.hostBookingsURL) {
		t.Error("host reminder should link to the dashboard only")
	}
}
