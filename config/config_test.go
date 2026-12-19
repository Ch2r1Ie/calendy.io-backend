package config

import "testing"

func TestLiveKitValidate(t *testing.T) {
	cases := []struct {
		name string
		in   LiveKit
		ok   bool
	}{
		{"empty", LiveKit{}, false},
		{"complete", LiveKit{URL: "wss://livekit.example.com", APIKey: "k", APISecret: "s"}, true},
		{"missing secret", LiveKit{URL: "wss://livekit.example.com", APIKey: "k"}, false},
		{"https url", LiveKit{URL: "https://livekit.example.com", APIKey: "k", APISecret: "s"}, false},
		{"no host", LiveKit{URL: "wss://", APIKey: "k", APISecret: "s"}, false},
	}

	for _, c := range cases {
		if err := c.in.validate(); (err == nil) != c.ok {
			t.Fatalf("%s: got %v", c.name, err)
		}
	}
}
