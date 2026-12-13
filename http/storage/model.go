package storage

type deleteRequest struct {
	Prefixes []string `json:"prefixes"`
}
