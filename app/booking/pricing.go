package booking

import (
	"backend/app"
	"backend/db/repo"
)

func pickAddons(e repo.TblEventType, ids []string) ([]repo.Addon, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	offered := map[string]repo.Addon{}
	for _, a := range repo.ParseAddons(e.Addons) {
		offered[a.ID] = a
	}

	out := make([]repo.Addon, 0, len(ids))
	seen := map[string]bool{}

	for _, id := range ids {
		a, ok := offered[id]
		if !ok || seen[id] {
			return nil, &app.Err_InvalidRequest
		}

		seen[id] = true
		out = append(out, a)
	}

	return out, nil
}
