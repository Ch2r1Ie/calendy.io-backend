package notify

import (
	"strconv"
	"strings"

	"backend/http/awsses"
	"backend/ics"
)

func buildICS(nt notice, ev icsEvent) awsses.Attachment {
	status := "CONFIRMED"
	filename := "invite.ics"

	if ev.method == icsMethodCancel {
		status = "CANCELLED"
		filename = "cancel.ics"
	}

	var b strings.Builder
	line := func(s string) {
		b.WriteString(ics.Fold(s) + "\r\n")
	}

	line("BEGIN:VCALENDAR")
	line("PRODID:" + icsProdID)
	line("VERSION:2.0")
	line("CALSCALE:GREGORIAN")
	line("METHOD:" + ev.method)
	events := nt.series
	if len(events) == 0 {
		events = []notice{nt}
	}

	for _, e := range events {
		evn := ev
		if ev.url != "" {
			evn.url = e.manageURL
		}

		line("BEGIN:VEVENT")
		line("UID:" + e.uid + icsUIDDomain)
		line("DTSTAMP:" + ev.stamp.UTC().Format(icsTimeLayout))
		line("DTSTART:" + e.start.UTC().Format(icsTimeLayout))
		line("DTEND:" + e.end.UTC().Format(icsTimeLayout))
		line("SEQUENCE:" + strconv.Itoa(ev.sequence))
		line("STATUS:" + status)
		line("SUMMARY:" + ics.Escape(e.title))

		if e.where != "" {
			line("LOCATION:" + ics.Escape(e.where))
		}

		if desc := icsDescription(e, evn); desc != "" {
			line("DESCRIPTION:" + ics.Escape(desc))
		}

		if evn.url != "" {
			line("URL:" + evn.url)
		}

		if len(e.hosts) > 0 {
			line("ORGANIZER;CN=" + ics.Param(e.hosts[0].name) + ":mailto:" + e.hosts[0].email)
		}

		line("ATTENDEE;CN=" + ics.Param(e.guest.name) + ";ROLE=REQ-PARTICIPANT;PARTSTAT=ACCEPTED;RSVP=FALSE:mailto:" + e.guest.email)

		for _, h := range e.hosts[min(1, len(e.hosts)):] {
			line("ATTENDEE;CN=" + ics.Param(h.name) + ";ROLE=REQ-PARTICIPANT;PARTSTAT=ACCEPTED;RSVP=FALSE:mailto:" + h.email)
		}

		line("END:VEVENT")
	}

	line("END:VCALENDAR")

	return awsses.Attachment{
		Filename:    filename,
		ContentType: "text/calendar; charset=utf-8; method=" + ev.method,
		Content:     []byte(b.String()),
	}
}

func icsDescription(nt notice, ev icsEvent) string {
	var parts []string

	if nt.guest.phone != "" {
		parts = append(parts, "Guest phone: "+nt.guest.phone)
	}

	for _, a := range nt.answers {
		parts = append(parts, a.Label+": "+a.Value)
	}

	if nt.notes != "" {
		parts = append(parts, "Notes: "+nt.notes)
	}

	if ev.method == icsMethodCancel && nt.reason != "" {
		parts = append(parts, "Reason: "+nt.reason)
	}

	if ev.url != "" {
		parts = append(parts, "Manage or cancel: "+ev.url)
	}

	return strings.Join(parts, "\n")
}
