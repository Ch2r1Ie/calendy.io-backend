package repo

import "encoding/json"

type Addon struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PriceCents int    `json:"priceCents"`
}

func ParseAddons(raw []byte) []Addon {
	out := []Addon{}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return []Addon{}
	}

	return out
}

func AddonsTotal(list []Addon) int {
	total := 0

	for _, a := range list {
		total += a.PriceCents
	}

	return total
}
