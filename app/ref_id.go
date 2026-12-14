package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func RefIDMiddleware(headerKey string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			refID := c.Request().Header.Get(headerKey)
			if refID == "" {
				refID = uuid.NewString()
			}

			c.SetRequest(c.Request().WithContext(newRefIDContext(c.Request().Context(), refID)))
			return next(c)
		}
	}
}

func newRefIDContext(ctx context.Context, refID string) context.Context {
	return context.WithValue(ctx, refIDKey, refID)
}

func refIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(refIDKey).(string); ok {
		return v
	}

	return ""
}

func RefIDLogAttr(ctx context.Context) (slog.Attr, bool) {
	refID := refIDFromContext(ctx)
	if refID == "" {
		return slog.Attr{}, false
	}

	return slog.String(string(refIDKey), refID), true
}
