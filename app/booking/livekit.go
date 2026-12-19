package booking

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// LiveKit holds the settings of the self-hosted LiveKit server. A room needs no API call to
// create: the server opens it when the first person joins with a valid token, so a booking
// always gets a link and never depends on a host's connected account.
type LiveKit struct {
	URL       string
	APIKey    string
	APISecret string
}

type joinGrant struct {
	Room           string `json:"room"`
	RoomJoin       bool   `json:"roomJoin"`
	CanPublish     bool   `json:"canPublish"`
	CanSubscribe   bool   `json:"canSubscribe"`
	CanPublishData bool   `json:"canPublishData"`
}

type joinClaims struct {
	Issuer    string    `json:"iss"`
	Subject   string    `json:"sub"`
	Name      string    `json:"name"`
	NotBefore int64     `json:"nbf"`
	Expires   int64     `json:"exp"`
	Video     joinGrant `json:"video"`
}

// joinToken signs the short-lived access token LiveKit expects (HS256 with the API secret).
func (l LiveKit) joinToken(room, identity, name string, now, expires time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}

	claims, err := json.Marshal(joinClaims{
		Issuer:    l.APIKey,
		Subject:   identity,
		Name:      name,
		NotBefore: now.Add(-time.Minute).Unix(),
		Expires:   expires.Unix(),
		Video:     joinGrant{Room: room, RoomJoin: true, CanPublish: true, CanSubscribe: true, CanPublishData: true},
	})
	if err != nil {
		return "", err
	}

	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	mac := hmac.New(sha256.New, []byte(l.APISecret))
	mac.Write([]byte(signing))

	return signing + "." + enc.EncodeToString(mac.Sum(nil)), nil
}

func newIdentity() (string, error) {
	raw := make([]byte, identityBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

func joinName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return defaultJoinName
	}

	return name
}

// meetingLink is the page guests and hosts open to join the room of a booking.
func meetingLink(frontendURL, uid string) string {
	return strings.TrimRight(frontendURL, "/") + "/meet?" + url.Values{"room": {uid}}.Encode()
}
