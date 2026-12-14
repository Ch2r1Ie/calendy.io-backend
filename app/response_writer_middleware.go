package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"backend/serror"
)

type Writer struct {
	http.ResponseWriter
	statusCode int
	meta       map[string]string
}

func newWriter(w http.ResponseWriter, meta map[string]string) *Writer {
	return &Writer{ResponseWriter: w, meta: meta}
}

func (w *Writer) Write(b []byte) (int, error) {
	if w.statusCode != http.StatusOK {
		var resp Response[any]

		if err := json.NewDecoder(bytes.NewReader(b)).Decode(&resp); err != nil {
			slog.Debug(err.Error())
		}

		msg, attrs := serror.DecodeMessage(resp.Message)

		attrs = append(attrs, slog.Int("status-code", w.statusCode))

		for k, v := range w.meta {
			attrs = append(attrs, slog.String(k, v))
		}

		if resp.Code != "" {
			attrs = append(attrs, slog.String("code", resp.Code))
		}

		level := slog.LevelInfo

		if w.statusCode == http.StatusBadRequest || w.statusCode == http.StatusInternalServerError {
			level = slog.LevelError
		}

		if msg != "" {
			slog.LogAttrs(context.Background(), level, msg, attrs...)
		}

		if resp.Message != msg {
			var out bytes.Buffer
			json.HTMLEscape(&out, []byte(resp.Message))
			b = bytes.Replace(b, out.Bytes(), []byte(msg), 1)
		}
	}

	return w.ResponseWriter.Write(b)
}

func (w *Writer) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func AutoLoggingMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		meta := map[string]string{}

		if ref := refIDFromContext(c.Request().Context()); ref != "" {
			meta[string(refIDKey)] = ref
		}

		w := newWriter(c.Response().Writer, meta)
		c.Response().Writer = w
		return next(c)
	}
}
