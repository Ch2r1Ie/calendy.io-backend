package logger

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"backend/config"
)

type CtxAttrFunc func(ctx context.Context) (slog.Attr, bool)

func New(ctxAttrs ...CtxAttrFunc) {
	opts := &slog.HandlerOptions{Level: level(), AddSource: true, ReplaceAttr: clipAttr}

	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, opts)

	if config.IsLocalEnv() {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	if len(ctxAttrs) > 0 {
		handler = &ctxHandler{Handler: handler, ctxAttrs: ctxAttrs}
	}

	slog.SetDefault(slog.New(handler))
}

func level() slog.Level {
	switch strings.ToUpper(os.Getenv("LOG_LEVEL")) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

type ctxHandler struct {
	slog.Handler
	ctxAttrs []CtxAttrFunc
}

func (h *ctxHandler) Handle(ctx context.Context, rec slog.Record) error {
	for _, extract := range h.ctxAttrs {
		if a, ok := extract(ctx); ok {
			rec.AddAttrs(a)
		}
	}

	return h.Handler.Handle(ctx, rec)
}

func (h *ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithAttrs(attrs), ctxAttrs: h.ctxAttrs}
}

func (h *ctxHandler) WithGroup(name string) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithGroup(name), ctxAttrs: h.ctxAttrs}
}

const maxAttrBytes = 1000

func clipAttr(_ []string, a slog.Attr) slog.Attr {
	switch a.Value.Kind() {
	case slog.KindString:
		if s := a.Value.String(); len(s) > maxAttrBytes {
			return slog.String(a.Key, strings.ToValidUTF8(s[:maxAttrBytes], "")+"...[clipped]")
		}
	case slog.KindAny:
		switch v := a.Value.Any().(type) {
		case []byte:
			return slog.String(a.Key, "[bytes omitted]")
		case error:
			if s := v.Error(); len(s) > maxAttrBytes {
				return slog.String(a.Key, strings.ToValidUTF8(s[:maxAttrBytes], "")+"...[clipped]")
			}
		}
	}

	return a
}
