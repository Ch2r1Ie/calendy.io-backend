package auth

type User struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Initials   string `json:"initials"`
	Picture    string `json:"picture"`
	Handle     string `json:"handle"`
	TimeZone   string `json:"timeZone"`
	TimeFormat string `json:"timeFormat"`
	WeekStart  string `json:"weekStart"`
	Onboarded  bool   `json:"onboarded"`
}

type SessionResponse struct {
	User       User     `json:"user"`
	MFAPending bool     `json:"mfaPending"`
	MFAMethods []string `json:"mfaMethods"`
}
