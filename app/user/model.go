package user

type OnboardingRequest struct {
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
}

type Social struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type Profile struct {
	Name       string   `json:"name"`
	Email      string   `json:"email"`
	Picture    string   `json:"picture"`
	Handle     string   `json:"handle"`
	Headline   string   `json:"headline"`
	Bio        string   `json:"bio"`
	Location   string   `json:"location"`
	Website    string   `json:"website"`
	Socials    []Social `json:"socials"`
	TimeZone   string   `json:"timeZone"`
	TimeFormat string   `json:"timeFormat"`
	WeekStart  string   `json:"weekStart"`
}

type ProfileRequest struct {
	Name       string   `json:"name"`
	Handle     string   `json:"handle"`
	Headline   string   `json:"headline"`
	Bio        string   `json:"bio"`
	Location   string   `json:"location"`
	Website    string   `json:"website"`
	Socials    []Social `json:"socials"`
	TimeZone   string   `json:"timeZone"`
	TimeFormat string   `json:"timeFormat"`
	WeekStart  string   `json:"weekStart"`
}

type DeleteRequest struct {
	Confirm string `json:"confirm"`
}
