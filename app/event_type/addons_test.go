package event_type

import (
	"strings"
	"testing"

	"backend/db/repo"
)

func TestCheckAddons(t *testing.T) {
	ok := []repo.Addon{{ID: "recording", Name: " Recording ", PriceCents: 500}, {ID: "report-2", Name: "Report", PriceCents: 1000}}

	got, valid := checkAddons(ok, true, "usd")
	if !valid || len(got) != 2 || got[0].Name != "Recording" {
		t.Fatalf("valid add-ons: %v %v", got, valid)
	}

	if got, valid := checkAddons(nil, false, "usd"); !valid || got == nil || len(got) != 0 {
		t.Errorf("no add-ons on a free link must be fine: %v %v", got, valid)
	}

	many := make([]repo.Addon, 11)
	for i := range many {
		many[i] = repo.Addon{ID: "a" + strings.Repeat("x", i), Name: "n", PriceCents: 500}
	}

	for name, c := range map[string]struct {
		in   []repo.Addon
		paid bool
	}{
		"free link":     {ok, false},
		"too many":      {many, true},
		"bad id":        {[]repo.Addon{{ID: "Bad Id", Name: "n", PriceCents: 500}}, true},
		"duplicate id":  {[]repo.Addon{{ID: "a", Name: "n", PriceCents: 500}, {ID: "a", Name: "m", PriceCents: 500}}, true},
		"empty name":    {[]repo.Addon{{ID: "a", Name: "  ", PriceCents: 500}}, true},
		"below minimum": {[]repo.Addon{{ID: "a", Name: "n", PriceCents: 10}}, true},
		"above maximum": {[]repo.Addon{{ID: "a", Name: "n", PriceCents: maxPriceCents + 1}}, true},
		"name too long": {[]repo.Addon{{ID: "a", Name: strings.Repeat("x", 61), PriceCents: 500}}, true},
	} {
		if _, valid := checkAddons(c.in, c.paid, "usd"); valid {
			t.Errorf("%s accepted", name)
		}
	}
}
