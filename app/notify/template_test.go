package notify

import (
	"strings"
	"testing"
	"time"

	"backend/db/repo"
	"backend/http/awsses"
)

func TestBookingEmailsUseRecipientManagementLinks(t *testing.T) {
	n := notice{
		title: "Consultation", guest: person{name: "Guest", email: "guest@example.test"},
		manageURL:       "http://localhost:3001/booking?uid=test-token",
		hostBookingsURL: "http://localhost:3001/bookings",
	}
	host := hostBooked(n, person{email: "host@example.test"}, awsses.Attachment{})
	guest := guestConfirmed(n, awsses.Attachment{})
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
			seen := map[string]awsses.Message{}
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

func TestCalendyMeetLinkIsInTheEmail(t *testing.T) {
	url := "https://calendy.io/meet?room=abc"
	v := repo.BookingView{Location: "livekit", Booking: repo.TblBooking{MeetingURL: url}}

	n := notice{title: "Consultation", where: where(v), guest: person{name: "Guest", email: "guest@example.test"}}
	guest := guestConfirmed(n, awsses.Attachment{})

	if !strings.Contains(guest.Text, "Calendy Meet: "+url) {
		t.Errorf("text email is missing the Calendy Meet link: %q", guest.Text)
	}

	if !strings.Contains(guest.HTML, `<a href="`+url+`">`) {
		t.Errorf("html email does not link the Calendy Meet room: %q", guest.HTML)
	}
}
