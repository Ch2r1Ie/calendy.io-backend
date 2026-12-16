package booking

import (
	"backend/app"
	"backend/db/repo"
	"errors"
	"testing"
)

func TestPickAddons(t *testing.T) {
	link := repo.TblEventType{Addons: []byte(`[{"id":"rec","name":"Recording","priceCents":500},{"id":"rep","name":"Report","priceCents":900}]`)}

	got, err := pickAddons(link, []string{"rep", "rec"})
	if err != nil || repo.AddonsTotal(got) != 1400 {
		t.Fatalf("got %v, %v", got, err)
	}

	if got, err := pickAddons(link, nil); err != nil || len(got) != 0 {
		t.Errorf("none picked: %v, %v", got, err)
	}

	for _, ids := range [][]string{{"nope"}, {"rec", "rec"}} {
		if _, err := pickAddons(link, ids); !errors.Is(err, &app.Err_InvalidRequest) {
			t.Errorf("%v accepted: %v", ids, err)
		}
	}
}
