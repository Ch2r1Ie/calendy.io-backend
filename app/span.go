package app

import (
	"slices"
	"time"
)

type Span struct {
	Start time.Time
	End   time.Time
}

func MergeSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return nil
	}

	sorted := slices.Clone(spans)
	slices.SortFunc(sorted, func(a, b Span) int { return a.Start.Compare(b.Start) })
	out := []Span{sorted[0]}

	for _, s := range sorted[1:] {
		last := &out[len(out)-1]
		if !s.Start.After(last.End) {
			if s.End.After(last.End) {
				last.End = s.End
			}

			continue
		}

		out = append(out, s)
	}

	return out
}

func ClipSpans(spans []Span, from, to time.Time) []Span {
	out := make([]Span, 0, len(spans))

	for _, s := range spans {
		if s.End.After(from) && s.Start.Before(to) {
			out = append(out, s)
		}
	}

	return out
}

func Overlaps(spans []Span, start, end time.Time) bool {
	for _, s := range spans {
		if start.Before(s.End) && end.After(s.Start) {
			return true
		}
	}

	return false
}
