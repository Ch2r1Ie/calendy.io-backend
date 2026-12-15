package notify

import (
	"html"
	"strconv"
	"strings"
	"time"

	"backend/http/email"
)

type row struct {
	label string
	value string
}

func guestConfirmed(nt notice, ics email.Attachment) email.Message {
	when := whenIn(nt, nt.guest.zone)
	intro := "Your booking is confirmed."
	rows := detailRows(nt, nt.guest.zone)

	return message(nt.guest.email, "Confirmed: "+nt.title+" on "+when, intro, rows,
		"Need to make a change? Manage or cancel your booking:", nt.manageURL, ics)
}

func extraGuestConfirmed(nt notice, to string, ics email.Attachment) email.Message {
	when := whenIn(nt, nt.guest.zone)
	intro := nt.guest.name + " added you to a booking."
	return message(to, "Invitation: "+nt.title+" on "+when, intro, detailRows(nt, nt.guest.zone), "", "", ics)
}

func hostBooked(nt notice, host person, ics email.Attachment) email.Message {
	when := whenIn(nt, host.zone)
	intro := nt.guest.name + " booked " + nt.title + " with you."
	rows := append(detailRows(nt, host.zone), row{"Guest", nt.guest.name + " <" + nt.guest.email + ">"}, row{"Guest's time zone", nt.guest.zone})

	return message(host.email, "New booking: "+nt.title+" with "+nt.guest.name+" on "+when, intro, rows, "To manage or cancel this booking, open your bookings:", nt.hostBookingsURL, ics)
}

func extraGuestCanceled(nt notice, to string, byHost bool, ics email.Attachment) email.Message {
	intro := "A booking you were invited to was canceled by " + nt.guest.name + "."
	if byHost {
		intro = "A booking you were invited to was canceled by the host."
	}
	rows := append(detailRows(nt, nt.guest.zone), row{"Reason", orNone(nt.reason)})
	return message(to, "Canceled: "+nt.title+" on "+whenIn(nt, nt.guest.zone), intro, rows, "", "", ics)
}

func guestCanceled(nt notice, ics email.Attachment) email.Message {
	when := whenIn(nt, nt.guest.zone)
	intro := "Your booking was canceled by the host."
	rows := detailRows(nt, nt.guest.zone)
	rows = append(rows, row{"Reason", orNone(nt.reason)})

	return message(nt.guest.email, "Canceled: "+nt.title+" on "+when, intro, rows, "", "", ics)
}

func hostCanceled(nt notice, host person, ics email.Attachment) email.Message {
	when := whenIn(nt, host.zone)
	intro := nt.guest.name + " canceled " + nt.title + "."
	rows := append(detailRows(nt, host.zone), row{"Guest", nt.guest.name + " <" + nt.guest.email + ">"}, row{"Reason", orNone(nt.reason)})

	return message(host.email, "Canceled by guest: "+nt.title+" on "+when, intro, rows, "", "", ics)
}

func detailRows(nt notice, zone string) []row {
	loc, name := location(zone)
	start, end := nt.start.In(loc), nt.end.In(loc)
	rows := []row{
		{"What", nt.title},
		{"When", start.Format(dateLayout) + ", " + start.Format(timeLayout) + " - " + end.Format(timeLayout) + " (" + name + ")"},
		{"Duration", duration(nt.end.Sub(nt.start))},
		{"Hosts", hostNames(nt.hosts)},
	}

	if len(nt.series) > 1 {
		rows[1] = row{"First session", rows[1].value}
		rows = append(rows, row{"Sessions", sessionList(nt, loc, name)})
	}

	if nt.where != "" {
		rows = append(rows, row{"Where", nt.where})
	}

	if len(nt.guests) > 0 {
		rows = append(rows, row{"Other guests", strings.Join(nt.guests, ", ")})
	}

	if nt.guest.phone != "" {
		rows = append(rows, row{"Guest phone", nt.guest.phone})
	}

	for _, a := range nt.answers {
		rows = append(rows, row{a.Label, a.Value})
	}

	if nt.notes != "" {
		rows = append(rows, row{"Notes", nt.notes})
	}

	return rows
}

func guestReminder(nt notice, until string) email.Message {
	when := whenIn(nt, nt.guest.zone)
	intro := "Reminder: " + nt.title + " starts in " + until + "."

	return message(nt.guest.email, "Reminder: "+nt.title+" on "+when, intro, detailRows(nt, nt.guest.zone),
		"Need to make a change? Manage or cancel your booking:", nt.manageURL, email.Attachment{})
}

func extraGuestReminder(nt notice, to, until string) email.Message {
	intro := "Reminder: " + nt.title + " with " + hostNames(nt.hosts) + " starts in " + until + "."
	return message(to, "Reminder: "+nt.title+" on "+whenIn(nt, nt.guest.zone), intro, detailRows(nt, nt.guest.zone), "", "", email.Attachment{})
}

func hostReminder(nt notice, host person, until string) email.Message {
	when := whenIn(nt, host.zone)
	intro := "Reminder: " + nt.title + " with " + nt.guest.name + " starts in " + until + "."
	rows := append(detailRows(nt, host.zone), row{"Guest", nt.guest.name + " <" + nt.guest.email + ">"}, row{"Guest's time zone", nt.guest.zone})

	return message(host.email, "Reminder: "+nt.title+" with "+nt.guest.name+" on "+when, intro, rows, "To manage or cancel this booking, open your bookings:", nt.hostBookingsURL, email.Attachment{})
}

func message(to, subject, intro string, rows []row, linkText, link string, ics email.Attachment) email.Message {
	var text strings.Builder
	text.WriteString(intro + "\n\n")

	for _, r := range rows {
		text.WriteString(r.label + ": " + r.value + "\n")
	}

	if link != "" {
		text.WriteString("\n" + linkText + "\n" + link + "\n")
	}

	if ics.Filename != "" {
		text.WriteString("\nA calendar file is attached.\n")
	}

	text.WriteString("\n- " + productName + "\n")

	var h strings.Builder
	h.WriteString(`<!DOCTYPE html><html><body style="font-family:-apple-system,Segoe UI,Helvetica,Arial,sans-serif;color:#1c1c1c;line-height:1.5">`)
	h.WriteString(`<p style="font-size:16px">` + html.EscapeString(intro) + `</p>`)
	h.WriteString(`<table cellpadding="6" style="border-collapse:collapse;font-size:14px">`)

	for _, r := range rows {
		value := html.EscapeString(r.value)

		if r.label == "Where" {
			for _, label := range linkedLabels {
				prefix := label + ": https://"
				if strings.HasPrefix(r.value, prefix) {
					url := strings.TrimPrefix(r.value, label+": ")
					value = html.EscapeString(label) + `: <a href="` + html.EscapeString(url) + `">` + html.EscapeString(url) + `</a>`
					break
				}
			}
		}

		h.WriteString(`<tr><td style="color:#707070;vertical-align:top;white-space:nowrap">` + html.EscapeString(r.label) +
			`</td><td style="white-space:pre-wrap">` + value + `</td></tr>`)
	}

	h.WriteString(`</table>`)

	if link != "" {
		h.WriteString(`<p style="font-size:14px">` + html.EscapeString(linkText) + `<br><a href="` + html.EscapeString(link) + `">Manage or cancel booking</a></p>`)
	}

	attached := ""
	if ics.Filename != "" {
		attached = "A calendar file is attached. "
	}

	h.WriteString(`<p style="font-size:12px;color:#707070">` + attached + `Sent by ` + productName + `.</p></body></html>`)

	out := email.Message{
		To:      to,
		Subject: oneLine(subject),
		Text:    text.String(),
		HTML:    h.String(),
	}

	if ics.Filename != "" {
		out.Attachments = []email.Attachment{ics}
	}

	return out
}

func whenIn(nt notice, zone string) string {
	loc, name := location(zone)
	start := nt.start.In(loc)
	return start.Format(dateLayout) + " at " + start.Format(timeLayout) + " (" + name + ")"
}

func location(zone string) (*time.Location, string) {
	if zone != "" {
		if loc, err := time.LoadLocation(zone); err == nil {
			return loc, zone
		}
	}

	return time.UTC, defaultZone
}

func duration(d time.Duration) string {
	total := int(d.Minutes())
	h, m := total/60, total%60
	var parts []string

	if h > 0 {
		parts = append(parts, plural(h, "hour"))
	}

	if m > 0 || h == 0 {
		parts = append(parts, plural(m, "minute"))
	}

	return strings.Join(parts, " ")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}

	return strconv.Itoa(n) + " " + unit + "s"
}

func hostNames(hosts []person) string {
	names := make([]string, 0, len(hosts))

	for _, h := range hosts {
		names = append(names, h.name)
	}

	return strings.Join(names, ", ")
}

func orNone(s string) string {
	if s == "" {
		return "No reason given"
	}

	return s
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func sessionList(nt notice, loc *time.Location, zone string) string {
	lines := make([]string, len(nt.series))

	for i, e := range nt.series {
		start, end := e.start.In(loc), e.end.In(loc)
		lines[i] = strconv.Itoa(i+1) + ". " + start.Format(dateLayout) + ", " + start.Format(timeLayout) + " - " + end.Format(timeLayout)
	}

	return strconv.Itoa(len(nt.series)) + " sessions (" + zone + ")\n" + strings.Join(lines, "\n")
}
