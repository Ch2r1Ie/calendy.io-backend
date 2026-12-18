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
	evn := ev
	if ev.url != "" {
		evn.url = nt.manageURL
	}

	line("BEGIN:VEVENT")
	line("UID:" + nt.uid + icsUIDDomain)
	line("DTSTAMP:" + ev.stamp.UTC().Format(icsTimeLayout))
	line("DTSTART:" + nt.start.UTC().Format(icsTimeLayout))
	line("DTEND:" + nt.end.UTC().Format(icsTimeLayout))
	line("SEQUENCE:" + strconv.Itoa(ev.sequence))
	line("STATUS:" + status)
	line("SUMMARY:" + ics.Escape(nt.title))

	if nt.where != "" {
		line("LOCATION:" + ics.Escape(nt.where))
	}

	if desc := icsDescription(nt, evn); desc != "" {
		line("DESCRIPTION:" + ics.Escape(desc))
	}

	if evn.url != "" {
		line("URL:" + evn.url)
	}

	if len(nt.hosts) > 0 {
		line("ORGANIZER;CN=" + ics.Param(nt.hosts[0].name) + ":mailto:" + nt.hosts[0].email)
	}

	line("ATTENDEE;CN=" + ics.Param(nt.guest.name) + ";ROLE=REQ-PARTICIPANT;PARTSTAT=ACCEPTED;RSVP=FALSE:mailto:" + nt.guest.email)

	for _, h := range nt.hosts[min(1, len(nt.hosts)):] {
		line("ATTENDEE;CN=" + ics.Param(h.name) + ";ROLE=REQ-PARTICIPANT;PARTSTAT=ACCEPTED;RSVP=FALSE:mailto:" + h.email)
	}

	line("END:VEVENT")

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
