package middleware

import (
	"math"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"

	"backend/app"
	"backend/config"
)

var skipPaths = map[string]bool{
	"/liveness":  true,
	"/readiness": true,
	"/health":    true,
}

func NewPerPathRateLimiter(cfg config.RateLimit) echo.MiddlewareFunc {
	storeConfig := middleware.RateLimiterMemoryStoreConfig{
		Rate:      rate.Limit(cfg.RPS),
		Burst:     cfg.Burst,
		ExpiresIn: cfg.ExpiresIn,
	}

	store := middleware.NewRateLimiterMemoryStoreWithConfig(storeConfig)

	limiterConfig := middleware.RateLimiterConfig{
		Skipper: func(c echo.Context) bool {
			return skipPaths[c.Path()]
		},
		Store: store,
		IdentifierExtractor: func(c echo.Context) (string, error) {
			path := c.Path()
			if path == "" {
				path = c.Request().URL.Path
			}

			return path + "|" + c.RealIP(), nil
		},
		BeforeFunc: func(c echo.Context) {
			c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(cfg.Burst))
		},
		ErrorHandler: func(c echo.Context, err error) error {
			return tooManyRequests(c)
		},
		DenyHandler: func(c echo.Context, identifier string, err error) error {
			c.Response().Header().Set("X-RateLimit-Remaining", "0")
			c.Response().Header().Set("Retry-After", strconv.Itoa(retryAfter(cfg.RPS)))
			return tooManyRequests(c)
		},
	}

	return middleware.RateLimiterWithConfig(limiterConfig)
}

func retryAfter(rps float64) int {
	if rps <= 0 {
		return 1
	}

	return max(1, int(math.Ceil(1/rps)))
}

func tooManyRequests(c echo.Context) error {
	return c.JSON(http.StatusTooManyRequests, app.NewErrorResponse(&app.Err_TooManyRequests))
}
