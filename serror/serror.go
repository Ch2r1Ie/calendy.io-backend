package serror

import (
	"log/slog"
	"strings"
)

const (
	prefix          = "(("
	suffix          = "))"
	separator       = "+"
	sourceSeparator = ":"
)

func DecodeMessage(s string) (string, []slog.Attr) {
	from := strings.Index(s, prefix)
	to := strings.Index(s, suffix)
	if from < 0 || to < from {
		return s, []slog.Attr{}
	}

	elem := strings.Split(s[from+len(prefix):to], separator)
	if len(elem) != 2 {
		return s, []slog.Attr{}
	}

	sources := strings.Split(elem[1], sourceSeparator)
	if len(sources) != 3 {
		return s, []slog.Attr{}
	}

	s = strings.Replace(s, s[from:to+len(suffix)], elem[0], 1)

	return s, []slog.Attr{
		slog.String("file", sources[0]),
		slog.String("line", sources[1]),
		slog.String("func", sources[2]),
	}
}
