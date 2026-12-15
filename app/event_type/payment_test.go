package event_type

import (
	"context"
	"testing"

	"backend/db/repo"
	"time"
)

const testPrefix = "https://x.supabase.co/storage/v1/object/public/profile-photos/7/checkout/"

func TestCheckPricesPerLength(t *testing.T) {
	p := &Payment{PriceCents: 1000, DurationPrices: map[int]int{15: 1000, 30: 2000}}
	price, prices, ok := checkPrices(p, 15, []int{15, 30}, 50)
	if !ok || price != 1000 || prices[30] != 2000 {
		t.Fatalf("got %d %v %v", price, prices, ok)
	}

	for name, bad := range map[string]map[int]int{
		"missing length": {15: 1000},
		"extra length":   {15: 1000, 30: 2000, 45: 3000},
		"below minimum":  {15: 1000, 30: 10},
	} {
		if _, _, ok := checkPrices(&Payment{PriceCents: 1000, DurationPrices: bad}, 15, []int{15, 30}, 50); ok {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestCheckPricesSingle(t *testing.T) {
	price, prices, ok := checkPrices(&Payment{PriceCents: 500}, 30, nil, 50)
	if !ok || price != 500 || len(prices) != 0 {
		t.Fatalf("got %d %v %v", price, prices, ok)
	}

	if _, _, ok := checkPrices(&Payment{PriceCents: 10}, 30, nil, 50); ok {
		t.Error("price below minimum accepted")
	}
}

func TestCheckCheckout(t *testing.T) {
	if got, ok := checkCheckout(nil, "usd", testPrefix); !ok || len(got.Methods) != 1 || got.Methods[0] != methodCard {
		t.Fatalf("default: %v %v", got, ok)
	}

	cases := []struct {
		name     string
		in       Checkout
		currency string
		ok       bool
	}{
		{"card and link", Checkout{Methods: []string{"card", "link"}}, "usd", true},
		{"promptpay thb", Checkout{Methods: []string{"promptpay"}}, "thb", true},
		{"promptpay usd", Checkout{Methods: []string{"promptpay"}}, "usd", false},
		{"no methods defaults to card", Checkout{}, "usd", true},
		{"duplicate", Checkout{Methods: []string{"card", "card"}}, "usd", false},
		{"unknown", Checkout{Methods: []string{"paypal"}}, "usd", false},
		{"image of another user", Checkout{Methods: []string{"card"}, ImageURL: "https://x.supabase.co/storage/v1/object/public/profile-photos/8/checkout/a.jpg"}, "usd", false},
		{"own image", Checkout{Methods: []string{"card"}, ImageURL: "https://x.supabase.co/storage/v1/object/public/profile-photos/7/checkout/a.jpg"}, "usd", true},
		{"other host", Checkout{Methods: []string{"card"}, ImageURL: "https://evil.example/storage/v1/object/public/profile-photos/7/checkout/a.jpg"}, "usd", false},
		{"nested path", Checkout{Methods: []string{"card"}, ImageURL: "https://x.supabase.co/storage/v1/object/public/profile-photos/7/checkout/a/b.jpg"}, "usd", false},
	}

	for _, c := range cases {
		in := c.in
		if _, ok := checkCheckout(&in, c.currency, testPrefix); ok != c.ok {
			t.Errorf("%s: ok=%v want %v", c.name, ok, c.ok)
		}
	}
}

func TestBuildEventTypeFreeLinkStoresEmptyPriceObject(t *testing.T) {
	s := &Service{now: time.Now}
	row, err := s.buildEventType(context.Background(), 1, CreateRequest{Title: "15 min", Slug: "15min", DurationMinutes: 15, Kind: "personal", TimeZone: "Asia/Bangkok", Location: "google-meet"})
	if err != nil {
		t.Fatal(err)
	}

	if string(row.DurationPrices) != "{}" {
		t.Fatalf("duration prices %s", row.DurationPrices)
	}
}

func TestCheckDatesNormalizesTimes(t *testing.T) {
	got, ok := checkDates(&repo.DateRules{TimeFrom: "9:00", TimeTo: "17:00"})
	if !ok || got.TimeFrom != "09:00" || got.TimeTo != "17:00" {
		t.Fatalf("got %+v %v", got, ok)
	}

	if _, ok := checkDates(&repo.DateRules{TimeFrom: "10:00"}); ok {
		t.Fatal("one-sided window accepted")
	}
}
