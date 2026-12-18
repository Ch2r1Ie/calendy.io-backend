package awsses

import (
	"errors"
	"testing"
)

func TestNewValidatesConfigOutsideLocal(t *testing.T) {
	cases := []struct {
		name                      string
		from, region, key, secret string
	}{
		{"missing from", "", "ap-southeast-1", "", ""},
		{"missing region", "no-reply@calendy.io", "", "", ""},
		{"key without secret", "no-reply@calendy.io", "ap-southeast-1", "AKIAEXAMPLE", ""},
		{"secret without key", "no-reply@calendy.io", "ap-southeast-1", "", "secret"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := New(false, c.from, c.region, c.key, c.secret); !errors.Is(err, errNotConfigured) {
				t.Fatalf("expected errNotConfigured, got %v", err)
			}
		})
	}
}

func TestNewAcceptsValidConfig(t *testing.T) {
	if _, err := New(false, "no-reply@calendy.io", "ap-southeast-1", "AKIAEXAMPLE", "secret"); err != nil {
		t.Fatal(err)
	}

	if _, err := New(false, "no-reply@calendy.io", "ap-southeast-1", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestNewLocalNeedsNoConfig(t *testing.T) {
	if _, err := New(true, "", "", "", ""); err != nil {
		t.Fatal(err)
	}
}
