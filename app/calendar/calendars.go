package calendar

import (
	"strings"

	"backend/app"
	"backend/db/repo"
	"backend/http/calendar_api"
)

func mergeCalendars(connectionID int64, list []calendar_api.Calendar, old []repo.TblConnectedCalendar) []repo.TblConnectedCalendar {
	prev := make(map[string]repo.TblConnectedCalendar, len(old))
	hadDestination := false

	for _, cal := range old {
		prev[cal.CalendarID] = cal
		hadDestination = hadDestination || cal.IsDestination
	}

	out := make([]repo.TblConnectedCalendar, 0, len(list))
	destination := false

	for _, g := range list {
		if len(out) >= maxCalendars || g.ID == "" || len(g.ID) > maxCalendarIDBytes {
			continue
		}

		cal := repo.TblConnectedCalendar{
			ConnectionID:   connectionID,
			CalendarID:     g.ID,
			Name:           cleanName(g.Name, g.ID),
			Color:          cleanColor(g.Color),
			Primary:        g.Primary,
			Writable:       g.Writable,
			CheckConflicts: g.Primary,
			IsDestination:  false,
			Position:       len(out),
		}

		if p, ok := prev[g.ID]; ok {
			cal.CheckConflicts = p.CheckConflicts
			cal.IsDestination = p.IsDestination && g.Writable
		}

		destination = destination || cal.IsDestination
		out = append(out, cal)
	}

	if !destination && (len(old) == 0 || hadDestination) {
		for i := range out {
			if out[i].Primary && out[i].Writable {
				out[i].IsDestination = true
				break
			}
		}
	}

	return out
}

func cleanName(name, fallback string) string {
	name = strings.TrimSpace(app.LimitRunes(name, maxNameRunes))
	if name == "" {
		name = app.LimitRunes(fallback, maxNameRunes)
	}

	return name
}

func cleanColor(color string) string {
	if len(color) < 4 || len(color) > maxColorBytes || color[0] != '#' {
		return defaultColor
	}

	for _, r := range color[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return defaultColor
		}
	}

	return color
}
