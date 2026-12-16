package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"backend/app"
	"backend/app/auth"
	"backend/app/availability"
	"backend/app/booking"
	"backend/app/calendar"
	"backend/app/event_type"
	"backend/app/insights"
	"backend/app/integration"
	"backend/app/notify"
	"backend/app/pass"
	"backend/app/payment"
	"backend/app/timeoff"
	"backend/app/user"
	"backend/config"
	"backend/db"
	"backend/db/repo"
	"backend/http/apple_calendar"
	"backend/http/calendarapi"
	"backend/http/email"
	"backend/http/google_calendar"
	"backend/http/integrations"
	"backend/http/microsoft_calendar"
	"backend/http/storage"
	"backend/http/stripe"
	"backend/http/supabase"
	"backend/logger"
	appMiddleware "backend/middleware"
)

const (
	gracefulShutdownDuration = 10 * time.Second
	serverReadHeaderTimeout  = 5 * time.Second
	serverReadTimeout        = 10 * time.Second
	serverWriteTimeout       = 35 * time.Second
	handlerTimeout           = 30 * time.Second
	refundRetryInterval      = 5 * time.Minute
)

func main() {
	cfg := config.C()
	logger.New(app.RefIDLogAttr)

	e, stop := router(cfg)
	defer stop()

	e.Server.Addr = ":" + cfg.Server.Port
	e.Server.ReadHeaderTimeout = serverReadHeaderTimeout
	e.Server.ReadTimeout = serverReadTimeout
	e.Server.WriteTimeout = serverWriteTimeout
	e.Server.MaxHeaderBytes = 1 << 20

	e.Server.Handler = crossOriginProtection(cfg, e)

	drained := make(chan struct{})

	go func() {
		gracefully(e)
		close(drained)
	}()

	slog.Info("server.start", slog.String("addr", ":"+cfg.Server.Port))

	if err := e.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("http server stopped unexpectedly", app.ErrAttr(err))
		return
	}

	<-drained

	slog.Info("server.stopped")
}

func router(cfg config.Config) (*echo.Echo, func()) {
	background, cancelBackground := context.WithCancel(context.Background())

	e := echo.New()

	e.HideBanner = true
	e.IPExtractor = clientIP(cfg.Server.ClientIPHeader)

	e.Use(middleware.Recover())

	if config.IsLocalEnv() {
		e.Use(middleware.Logger())
	}

	e.GET("/liveness", liveness())
	e.GET("/readiness", readiness())

	e.Use(
		securityHeaders,
		corsMiddleware(cfg),
		app.RefIDMiddleware(cfg.Header.RefIDHeaderKey),
		app.AutoLoggingMiddleware,
		handlerTimeoutMiddleware,
		appMiddleware.NewPerPathRateLimiter(cfg.RateLimit),
	)

	timer := time.Now
	database := db.New(cfg.Database.URL)
	e.GET("/health", health(database))

	repository := repo.NewRepo(database)

	supabase := supabase.New(cfg.Supabase.URL, cfg.Supabase.ServiceRoleKey, timer)
	emailSender := email.New(config.IsLocalEnv() && !cfg.Email.SendLocal, cfg.Email.From, cfg.Email.AccountID, cfg.Email.APIToken)

	calendarService := calendar.NewService(repository, newCalendarClients(cfg, timer), cfg.Calendar.TokenKey, cfg.Auth, timer)
	zoomCredentials := integrations.Credentials{ClientID: cfg.Integrations.ZoomClientID, ClientSecret: cfg.Integrations.ZoomClientSecret, RedirectURL: cfg.Integrations.ZoomRedirectURL}
	teamsCredentials := integrations.Credentials{ClientID: cfg.Calendar.OutlookClientID, ClientSecret: cfg.Calendar.OutlookClientSecret, RedirectURL: cfg.Integrations.TeamsRedirectURL}
	stripeCredentials := integrations.Credentials{ClientID: cfg.Integrations.StripeClientID, ClientSecret: cfg.Integrations.StripeSecretKey, RedirectURL: cfg.Integrations.StripeRedirectURL}
	integrationProviders := integrations.Providers(zoomCredentials, teamsCredentials, stripeCredentials)

	integrationService := integration.NewService(repository, integrationProviders, cfg.Auth.StateKey, cfg.Calendar.TokenKey, cfg.Auth.FrontendURL, timer)

	authMiddleware := appMiddleware.New(supabase, repository, timer)
	requireAuth := authMiddleware.RequireAuth()
	allowPendingMFA := authMiddleware.AllowPendingMFA()
	requireRecentMFA := authMiddleware.RequireRecentMFA(cfg.Auth.StepUpWindow)

	{
		integrationHandler := integration.NewHandler(integrationService, cfg.Auth.CookieSecure)

		e.GET("/api/integration", integrationHandler.List, requireAuth)
		e.POST("/api/integration/:provider/start", integrationHandler.Start, middleware.BodyLimit("1K"), requireAuth)
		e.GET("/api/integration/:provider/callback", integrationHandler.Callback)
		e.POST("/api/integration/:provider/disconnect", integrationHandler.Disconnect, middleware.BodyLimit("1K"), requireAuth)
	}

	{
		authHandler := auth.NewHandler(auth.NewService(repository))
		e.GET("/api/auth/session", authHandler.Session, allowPendingMFA)
	}

	{
		eventTypeService := event_type.NewService(repository, timer, integrationService, integrationService, storage.New(cfg.Supabase.URL, cfg.Supabase.ServiceRoleKey))
		eventTypeHandler := event_type.NewHandler(eventTypeService)

		e.GET("/api/event-type", eventTypeHandler.List, requireAuth)
		e.POST("/api/event-type", eventTypeHandler.Create, middleware.BodyLimit("64K"), requireAuth)
		e.POST("/api/event-type/checkout-image", eventTypeHandler.UploadCheckoutImage, middleware.BodyLimit("2M"), requireAuth)
		e.POST("/api/event-type/:id/update", eventTypeHandler.Update, middleware.BodyLimit("64K"), requireAuth)
		e.POST("/api/event-type/:id/hidden", eventTypeHandler.SetHidden, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/event-type/:id/duplicate", eventTypeHandler.Duplicate, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/event-type/:id/delete", eventTypeHandler.Delete, middleware.BodyLimit("1K"), requireAuth)
	}

	{
		availabilityService := availability.NewService(repository, timer)
		availabilityHandler := availability.NewHandler(availabilityService)

		e.GET("/api/schedule", availabilityHandler.List, requireAuth)
		e.POST("/api/schedule", availabilityHandler.Create, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/schedule/:id", availabilityHandler.Update, middleware.BodyLimit("64K"), requireAuth)
		e.POST("/api/schedule/:id/default", availabilityHandler.SetDefault, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/schedule/:id/duplicate", availabilityHandler.Duplicate, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/schedule/:id/delete", availabilityHandler.Delete, middleware.BodyLimit("1K"), requireAuth)
	}

	{
		timeOffService := timeoff.NewService(repository, timer)
		timeOffHandler := timeoff.NewHandler(timeOffService)

		e.GET("/api/time-off", timeOffHandler.List, requireAuth)
		e.POST("/api/time-off", timeOffHandler.Create, middleware.BodyLimit("4K"), requireAuth)
		e.POST("/api/time-off/holidays", timeOffHandler.SetHolidays, middleware.BodyLimit("128K"), requireAuth)
		e.POST("/api/time-off/:id", timeOffHandler.Update, middleware.BodyLimit("4K"), requireAuth)
		e.POST("/api/time-off/:id/delete", timeOffHandler.Delete, middleware.BodyLimit("1K"), requireAuth)
	}

	bookingNotifier := notify.New(repository, emailSender, cfg.Auth.FrontendURL, timer)

	{
		calendarHandler := calendar.NewHandler(calendarService)

		e.GET("/api/calendar", calendarHandler.List, requireAuth)
		e.GET("/api/calendar/busy", calendarHandler.Busy, requireAuth)
		e.POST("/api/calendar/:provider/start", calendarHandler.Start, middleware.BodyLimit("1K"), requireAuth)
		e.GET("/api/calendar/:provider/callback", calendarHandler.Callback)
		e.POST("/api/calendar/:provider/calendars", calendarHandler.SaveCalendars, middleware.BodyLimit("32K"), requireAuth)
		e.POST("/api/calendar/:provider/refresh", calendarHandler.Refresh, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/calendar/:provider/disconnect", calendarHandler.Disconnect, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/calendar/apple/connect", calendarHandler.ConnectApple, middleware.BodyLimit("1K"), requireAuth)
	}

	{
		var stripeClient stripe.Client

		if integrationProviders["stripe"] != nil {
			stripeClient = stripe.New(
				cfg.Integrations.StripeSecretKey,
				cfg.Integrations.StripeWebhookKey,
				cfg.Integrations.StripeAPIVersion,
			)
		}

		passPayments := pass.Payments{Accounts: integrationService, Gateway: stripeClient, FrontendURL: cfg.Auth.FrontendURL}
		passService := pass.NewService(repository, passPayments, bookingNotifier, timer)
		passHandler := pass.NewHandler(passService)
		payments := booking.Payments{Accounts: integrationService, Gateway: stripeClient, FrontendURL: cfg.Auth.FrontendURL, Passes: passService}
		busy := []booking.BusyFunc{repository.TimeOffSpans, calendarService.Busy}
		bookingService := booking.NewService(repository, repository, repository, bookingNotifier, calendarService, integrationService, payments, busy, timer)
		bookingHandler := booking.NewHandler(bookingService)

		go retryRefunds(background, bookingService)

		e.GET("/api/booking", bookingHandler.List, requireAuth)
		e.GET("/api/booking/range", bookingHandler.Range, requireAuth)
		e.POST("/api/booking/:id/cancel", bookingHandler.Cancel, middleware.BodyLimit("4K"), requireAuth)
		e.POST("/api/booking/:id/confirm", bookingHandler.Confirm, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/booking/:id/decline", bookingHandler.Decline, middleware.BodyLimit("4K"), requireAuth)
		e.POST("/api/stripe/webhook", bookingHandler.StripeWebhook, middleware.BodyLimit("256K"))
		e.GET("/api/public/booking/:uid", bookingHandler.GuestBooking)
		e.POST("/api/public/booking/:uid/cancel", bookingHandler.GuestCancel, middleware.BodyLimit("4K"))
		e.GET("/api/public/user/:handle", bookingHandler.PublicUser)
		e.GET("/api/public/user/:handle/link/:link", bookingHandler.PublicUserLink)
		e.GET("/api/public/user/:handle/link/:link/slots", bookingHandler.UserSlots)
		e.GET("/api/public/user/:handle/link/:link/occurrences", bookingHandler.Occurrences)
		e.GET("/api/public/user/:handle/link/:link/offers", passHandler.LinkOffers)
		e.POST("/api/public/user/:handle/offers/:id/buy", passHandler.Buy, middleware.BodyLimit("4K"))
		e.GET("/api/public/pass/:code", passHandler.Info)
		e.GET("/api/offer", passHandler.Offers, requireAuth)
		e.POST("/api/offer", passHandler.CreateOffer, middleware.BodyLimit("8K"), requireAuth)
		e.POST("/api/offer/:id/update", passHandler.UpdateOffer, middleware.BodyLimit("8K"), requireAuth)
		e.POST("/api/offer/:id/delete", passHandler.DeleteOffer, middleware.BodyLimit("1K"), requireAuth)
		e.GET("/api/pass", passHandler.HostPasses, requireAuth)
		e.POST("/api/public/user/:handle/link/:link/book", bookingHandler.BookUser, middleware.BodyLimit("64K"))
	}

	{
		profilePhotoStorage := storage.New(cfg.Supabase.URL, cfg.Supabase.ServiceRoleKey)
		userService := user.NewService(repository, repository, supabase, profilePhotoStorage, timer)
		userHandler := user.NewHandler(userService)

		e.POST("/api/me/onboarding", userHandler.CompleteOnboarding, middleware.BodyLimit("1K"), requireAuth)
		e.GET("/api/me/profile", userHandler.Profile, requireAuth)
		e.POST("/api/me/profile/photo", userHandler.SavePhoto, middleware.BodyLimit("2M"), requireAuth)
		e.POST("/api/me/profile/photo/delete", userHandler.RemovePhoto, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/me/profile", userHandler.SaveProfile, middleware.BodyLimit("16K"), requireAuth)
		e.POST("/api/me/delete", userHandler.Delete, middleware.BodyLimit("1K"), requireAuth, requireRecentMFA)
	}

	{
		insightsService := insights.NewService(repository, timer)
		insightsHandler := insights.NewHandler(insightsService)
		e.GET("/api/insights/bookings", insightsHandler.Bookings, requireAuth)
	}

	{
		paymentHandler := payment.NewHandler(payment.NewService(repository))
		e.GET("/api/payment", paymentHandler.History, requireAuth)
	}

	return e, func() {
		cancelBackground()
		database.Close()
	}
}

func newCalendarClients(cfg config.Config, now func() time.Time) map[string]calendarapi.Client {
	clients := map[string]calendarapi.Client{}

	if cfg.Calendar.GoogleEnabled {
		clients[calendar.Google] =
			google_calendar.New(cfg.Google.ClientID,
				cfg.Google.ClientSecret, cfg.Calendar.GoogleRedirectURL, now)
	}

	if len(cfg.Calendar.TokenKey) == 32 {
		if cfg.Calendar.OutlookClientID != "" &&
			cfg.Calendar.OutlookClientSecret != "" &&
			cfg.Calendar.OutlookRedirectURL != "" {
			clients[calendar.Outlook] = microsoft_calendar.New(cfg.Calendar.OutlookClientID, cfg.Calendar.OutlookClientSecret, cfg.Calendar.OutlookRedirectURL)
		}

		clients[calendar.Apple] = apple_calendar.New(now)
	}

	return clients
}

func clientIP(header string) echo.IPExtractor {
	direct := echo.ExtractIPDirect()

	return func(req *http.Request) string {
		if header == "" {
			return direct(req)
		}

		ip := strings.TrimSpace(req.Header.Get(header))
		if net.ParseIP(ip) == nil {
			return direct(req)
		}

		return ip
	}
}

func handlerTimeoutMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), handlerTimeout)
		defer cancel()
		c.SetRequest(c.Request().WithContext(ctx))

		return next(c)
	}
}

func securityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set("X-Frame-Options", "DENY")
		c.Response().Header().Set("Referrer-Policy", "strict-origin")
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")

		return next(c)
	}
}

func allowedOrigins(cfg config.Config) []string {
	origins := make([]string, 0, len(cfg.AccessControl.AllowOrigin))

	for _, origin := range cfg.AccessControl.AllowOrigin {
		origins = append(origins, strings.TrimSpace(origin))
	}

	return origins
}

func crossOriginProtection(cfg config.Config, next http.Handler) http.Handler {
	p := http.NewCrossOriginProtection()

	for _, origin := range allowedOrigins(cfg) {
		if err := p.AddTrustedOrigin(origin); err != nil {
			log.Fatalf("ACCESS_CONTROL_ALLOW_ORIGIN: %v", err)
		}
	}

	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.InfoContext(r.Context(), "cross-origin request denied", slog.String("method", r.Method), slog.String("origin", r.Header.Get("Origin")), slog.String("sec-fetch-site", r.Header.Get("Sec-Fetch-Site")))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(app.NewErrorResponse(&app.Err_Forbidden))
	}))
	return p.Handler(next)
}

var corsHeaders = []string{
	"Content-Type",
	"Content-Length",
	"Accept-Encoding",
	"Cache-Control",
	"X-Requested-With",
	"Authorization",
}

func corsMiddleware(cfg config.Config) echo.MiddlewareFunc {
	corsConfig := middleware.CORSConfig{
		AllowOrigins: allowedOrigins(cfg),
		AllowMethods: []string{
			http.MethodGet,
			http.MethodPost,
		},
		AllowHeaders:     corsHeaders,
		AllowCredentials: true,
	}

	return middleware.CORSWithConfig(corsConfig)
}

func retryRefunds(ctx context.Context, s *booking.Service) {
	ticker := time.NewTicker(refundRetryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RetryRefunds(ctx)
		}
	}
}

func gracefully(e *echo.Echo) {
	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	<-sigCtx.Done()
	stop()

	d := gracefulShutdownDuration

	slog.Info("server.shutdown", slog.String("grace", d.String()))
	ctx, cancel := context.WithTimeout(context.Background(), d)

	defer cancel()

	if err := e.Shutdown(ctx); err != nil {
		slog.Error("HTTP server shutdown failed", app.ErrAttr(err))
	}
}

func liveness() echo.HandlerFunc {
	h, err := os.Hostname()

	if err != nil {
		h = fmt.Sprintf("unknown host err: %s", err.Error())
	}

	return func(c echo.Context) error {
		body := map[string]string{"hostname": h}
		return c.JSON(http.StatusOK, body)
	}
}

func readiness() echo.HandlerFunc {
	return func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	}
}

func health(database *sql.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()

		if err := database.PingContext(ctx); err != nil {
			slog.ErrorContext(ctx, "database is unreachable", app.ErrAttr(err))
			body := map[string]string{"status": "down"}
			return c.JSON(http.StatusServiceUnavailable, body)
		}

		body := map[string]string{"status": "ok"}
		return c.JSON(http.StatusOK, body)
	}
}
