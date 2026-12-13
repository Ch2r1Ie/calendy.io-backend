package timeoff

type Entry struct {
	ID       string `json:"id"`
	Start    string `json:"start"`
	End      string `json:"end"`
	TimeZone string `json:"timeZone"`
	Reason   string `json:"reason"`
	Note     string `json:"note"`
}

type BlockedHoliday struct {
	Country  string `json:"country"`
	Date     string `json:"date"`
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
}

type TimeOffResponse struct {
	Entries        []Entry          `json:"entries"`
	HolidayCountry *string          `json:"holidayCountry"`
	Holidays       []BlockedHoliday `json:"holidays"`
}

type EntryRequest struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	TimeZone string `json:"timeZone"`
	Reason   string `json:"reason"`
	Note     string `json:"note"`
}

type HolidayItem struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

type HolidaysRequest struct {
	Country  string        `json:"country"`
	TimeZone string        `json:"timeZone"`
	Holidays []HolidayItem `json:"holidays"`
	Pick     bool          `json:"pick"`
}
