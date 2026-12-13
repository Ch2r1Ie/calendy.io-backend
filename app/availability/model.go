package availability

import "backend/db/repo"

type Schedule struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	TimeZone  string              `json:"timeZone"`
	IsDefault bool                `json:"isDefault"`
	Weekly    [][]repo.TimeRange  `json:"weekly"`
	Overrides []repo.DateOverride `json:"overrides"`
}

type SchedulesResponse struct {
	Schedules []Schedule `json:"schedules"`
}

type CreateRequest struct {
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
}

type UpdateRequest struct {
	Name      string              `json:"name"`
	TimeZone  string              `json:"timeZone"`
	IsDefault bool                `json:"isDefault"`
	Weekly    [][]repo.TimeRange  `json:"weekly"`
	Overrides []repo.DateOverride `json:"overrides"`
}
