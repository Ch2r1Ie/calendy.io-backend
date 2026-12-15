package integration

type Connection struct {
	Provider string `json:"provider"`
	Account  string `json:"account"`
	Status   string `json:"status"`
}

type ConnectionsResponse struct {
	Available   []string     `json:"available"`
	Connections []Connection `json:"connections"`
}

type StartResponse struct {
	URL string `json:"url"`
}

type state struct {
	UserID   int64  `json:"userId"`
	Provider string `json:"provider"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}
