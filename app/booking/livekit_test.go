package booking

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestJoinTokenIsSignedForOneRoom(t *testing.T) {
	live := LiveKit{URL: "wss://livekit.example.com", APIKey: "APIkey", APISecret: "secret-value"}
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	token, err := live.joinToken("room-uid", "id-1", "Ada", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}

	mac := hmac.New(sha256.New, []byte(live.APISecret))
	mac.Write([]byte(parts[0] + "." + parts[1]))

	if want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil)); parts[2] != want {
		t.Fatal("signature does not match the API secret")
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}

	var got joinClaims
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	if got.Issuer != "APIkey" || got.Subject != "id-1" || got.Name != "Ada" || got.Video.Room != "room-uid" || !got.Video.RoomJoin {
		t.Fatalf("unexpected claims: %+v", got)
	}

	if got.Expires != now.Add(time.Hour).Unix() {
		t.Fatalf("expires at %d", got.Expires)
	}
}

func TestMeetingLinkAndName(t *testing.T) {
	if got := meetingLink("https://calendy.io/", "abc"); got != "https://calendy.io/meet?room=abc" {
		t.Fatalf("got %q", got)
	}

	if joinName("  ") != "Guest" || joinName(" Ada ") != "Ada" {
		t.Fatal("name is trimmed and defaults to Guest")
	}
}

func TestJoinNameKeepsLongNamesForValidation(t *testing.T) {
	if got := joinName(strings.Repeat("a", maxNameRunes+1)); len(got) != maxNameRunes+1 {
		t.Fatal("long names must reach the length check")
	}
}
