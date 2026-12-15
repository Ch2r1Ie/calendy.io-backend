package app

import "log/slog"

const maxLoggedErrorRunes = 400

func ErrAttr(err error) slog.Attr {
	if err == nil {
		return slog.String("error", "")
	}

	return slog.String("error", LimitRunes(err.Error(), maxLoggedErrorRunes))
}
