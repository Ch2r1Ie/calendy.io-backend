package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type StateSigner struct {
	key     []byte
	purpose string
}

type sealedState struct {
	Value json.RawMessage `json:"v"`
	Exp   int64           `json:"exp"`
}

func NewStateSigner(key []byte, purpose string) StateSigner {
	return StateSigner{key: key, purpose: purpose}
}

func (s StateSigner) Seal(v any, expires time.Time) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}

	state := sealedState{Value: raw, Exp: expires.Unix()}
	payload, err := json.Marshal(state)
	if err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload)), nil
}

func (s StateSigner) mac(payload []byte) []byte {
	return HMACCode(s.key, s.purpose+":"+string(payload))
}

func (s StateSigner) Open(token string, now time.Time, v any) bool {
	if token == "" || len(token) > maxStateTokenLen {
		return false
	}

	encPayload, encMAC, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}

	payload, err := base64.RawURLEncoding.DecodeString(encPayload)
	if err != nil {
		return false
	}

	mac, err := base64.RawURLEncoding.DecodeString(encMAC)
	if err != nil || !Equal(mac, s.mac(payload)) {
		return false
	}

	var sealed sealedState

	if err := json.Unmarshal(payload, &sealed); err != nil || now.Unix() >= sealed.Exp {
		return false
	}

	return json.Unmarshal(sealed.Value, v) == nil
}

func StateCookie(name, path, value string, maxAge int, secure bool) *http.Cookie {
	c := &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode}

	if maxAge < 0 {
		c.Expires = time.Unix(0, 0).UTC()
	}

	return c
}
