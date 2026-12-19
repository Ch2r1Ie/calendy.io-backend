package calendar

import (
	"testing"

	"backend/db/repo"
)

func TestEventCalendarAlwaysFindsAGoogleCalendarForMeet(t *testing.T) {
	readOnly := repo.TblConnectedCalendar{CalendarID: "holidays"}
	other := repo.TblConnectedCalendar{CalendarID: "other", Writable: true}
	primary := repo.TblConnectedCalendar{CalendarID: "main", Writable: true, Primary: true}
	chosen := repo.TblConnectedCalendar{CalendarID: "chosen", Writable: true, IsDestination: true}

	cases := []struct {
		name      string
		cals      []repo.TblConnectedCalendar
		needsLink bool
		want      string
	}{
		{"chosen destination wins", []repo.TblConnectedCalendar{primary, chosen}, true, "chosen"},
		{"no destination, meet falls back to primary", []repo.TblConnectedCalendar{readOnly, other, primary}, true, "main"},
		{"no destination, meet falls back to first writable", []repo.TblConnectedCalendar{readOnly, other}, true, "other"},
		{"no destination, no link keeps old behaviour", []repo.TblConnectedCalendar{primary}, false, ""},
		{"only read-only calendars cannot hold an event", []repo.TblConnectedCalendar{readOnly}, true, ""},
	}

	for _, c := range cases {
		if got := eventCalendar(c.cals, c.needsLink); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
