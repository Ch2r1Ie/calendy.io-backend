# Layout

Module name is `backend` (`go.mod`), so imports read `backend/app`,
`backend/db/repo`, `backend/http/google_calendar`. Entry point is root `main.go`.

```
main.go                 router(): global middleware, then every dependency and
                        route, grouped in { } blocks per feature; graceful
                        shutdown; /liveness /readiness /health
Makefile                run (loads .env) and check (gofmt, vet, build)
Dockerfile              multi-stage: golang:alpine build, alpine + ca-certificates
.env.template           every env var with a comment; copy to .env
CLAUDE.md               short: what this is, which skill to load, cross-cutting
                        behaviour notes

app/                    shared helpers only, no feature logic:
  app.go                ctxKey type and context keys
  error.go              AppError, Err_* codes, NewErrorResponse
  header.go             Response[T], HeaderResp, HTTPSuccessResponse
  ref_id.go             RefIDMiddleware, RefIDLogAttr
  response_writer_middleware.go
                        AutoLoggingMiddleware: logs every non-200 body with ref-id
  constant.go           shared constants (public URLs, ...)
  secure.go             token and encryption helpers (AES-GCM, hashing)
  timezone.go           LoadTimeZone, ValidTimeZone
  text.go               LimitRunes, CopyName, ValidEmail, DisplayName
  span.go               Span, MergeSpans, IntersectSpans, ClipSpans, Overlaps
  oauth_state.go        NewStateSigner (Seal/Open with expiry), StateCookie
  round_robin.go        RoundRobinCandidate, RankRoundRobin, RoundRobinWeek
  calendar_event.go     CalendarEvent: the booking event handed to calendar sync
app/<feature>/          one package per feature:
  constant.go           limits and fixed values (maxNameRunes, ...), unexported
  model.go              request/response structs with json tags, plus small
                        internal types
  service.go            Service struct, NewService, exported methods, then
                        unexported helpers and toX mappers
  handler.go            Handler struct, NewHandler, one method per route
  <topic>.go            optional split of a large service (create.go, edit.go)
  README.md             optional: a flow too long for CLAUDE.md

db/
  db.go                 database/sql pool with the pgx driver: limits, ping,
                        panics on failure
db/repo/
  repo.go               Repo struct (pool + current querier), NewRepo, with(q)
  entity.go             Tbl* plain structs, one per table
  model.go              non-table structs passed in/out of repo methods
  constant.go           enum values (statuses, roles), lock prefixes, DB codes
  error.go              ErrNotFound, ErrDuplicate, ErrLockTimeout, ... (sentinel
                        errors; the driver's own not-found error is translated
                        to ErrNotFound inside the repo)
  lock.go               Transaction(ctx, fn), Locked(ctx, key, fn), LockKey
  <table>.go            one file per table/aggregate: its Repository interface,
                        the compile-time check, the methods

http/<service>/         one package per outside API (snake_case dir and name):
  client.go             Client interface, unexported client struct on httpx, New(...)
  model.go              exported results + unexported wire structs
  constant.go           base URL, paths, timeouts, provider codes
  error.go              ErrNotFound, ... sentinel errors of that provider
http/httpx/             shared JSON client: NewClient, Do, StatusError, Status,
                        Redact, plus OAuth Exchange and Refresh
http/calendarapi/       provider-neutral calendar Client interface, Grant, Token,
                        Calendar, Interval, Event, Created and errors;
                        google_calendar, microsoft_calendar, apple_calendar implement it
http/email/             Cloudflare Email Sending client (Sender)
http/integrations/      Zoom, Teams and Stripe OAuth clients and meeting creation;
                        provider.go: Providers(zoom, teams, stripe Credentials)
http/{supabase,stripe,storage}/   JWT verification and admin API, Stripe payments, photo storage
ics/                    ics.Escape, ics.Param, ics.Fold (no trailing CRLF) for
                        notify and apple_calendar
middleware/
  constant.go           context keys and typed getters: UserID(c), Subject(c), MFAPending(c)
  auth.go               Supabase JWT: RequireAuth, AllowPendingMFA, RequireRecentMFA
  ratelimit.go          per-path rate limiter (429, 1007)
config/
  config.go             Config struct of sub-structs with env tags; C() once
  env.go                Env, IsLocalEnv()
  parser.go             generic parseEnv[T]
logger/                 slog JSON handler (text when ENV=local), ctx attrs
serror/                 decodes ((msg+file:line:func)) in error messages for logs
spec/                   one .txt per endpoint + README.md index
sql/                    schema/NN_<domain>.sql, one file per domain, and README
```

## calendy features -> packages

One package per feature (snake_case dirs get an import alias in `main.go`,
`event_type "backend/app/event_type"`). The frontend tab to package map is in
the root `ARCHITECTURE.md`.

| Package | Owns |
|---|---|
| `app/auth` | `GET /api/auth/session` (see the `auth` skill) |
| `app/user` | profile, time settings, photo, onboarding, account delete |
| `app/event_type` | links (event types), locations, hidden, duplicate |
| `app/availability` | schedules |
| `app/timeoff` | time off and blocked holidays |
| `app/booking` | public and host booking, slots, seats, payment, guest manage; split by topic |
| `app/calendar` | one Service with a provider registry (google, outlook, apple), busy times, event sync |
| `app/integration` | Zoom, Teams and Stripe connections, meeting rooms, payment account |
| `app/team` | teams, members, invites, team links |
| `app/notify` | booking and invite emails, ics attachments |
| `app/insights` | booking statistics |

No `app/<feature>` imports another. Shared types and helpers live in `app/`
itself (`app.Span`, `app.CalendarEvent`, `app.RoundRobinCandidate`) and in
`db/repo` (`repo.TimeRange`, `repo.DateOverride`). Features reach each other
only through interfaces that `main.go` satisfies.

## main.go shape

```go
func main() {
	cfg := config.C()
	_ = logger.New(nil, app.RefIDLogAttr)

	e, stop := router(cfg)
	defer stop()

	e.Server.Addr = ":" + cfg.Server.Port
	e.Server.ReadHeaderTimeout = serverReadHeaderTimeout
	e.Server.ReadTimeout = serverReadTimeout
	e.Server.WriteTimeout = serverWriteTimeout
	e.Server.MaxHeaderBytes = 1 << 20

	go gracefully(e)

	slog.Info("run at :" + cfg.Server.Port)
	if err := e.StartServer(e.Server); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP server ListenAndServe: " + err.Error())
		return
	}
	slog.Info("bye")
}

func router(cfg config.Config) (*echo.Echo, func()) {
	e := echo.New()
	e.HideBanner = true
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
	requireAuth := appMiddleware.NewAuth(supabase, repository, timer).RequireAuth()

	{
		eventTypeService := event_type.NewService(repository, timer, integrationService, integrationService)
		eventTypeHandler := event_type.NewHandler(eventTypeService)
		e.GET("/api/event-type", eventTypeHandler.List, requireAuth)
		e.POST("/api/event-type", eventTypeHandler.Create, middleware.BodyLimit("8K"), requireAuth)
		e.POST("/api/event-type/:id/hidden", eventTypeHandler.SetHidden, middleware.BodyLimit("1K"), requireAuth)
		e.POST("/api/event-type/:id/delete", eventTypeHandler.Delete, requireAuth)
	}

	return e, func() { /* close the pool */ }
}
```

Order of things in `router`: probes before global middleware (so they skip
CORS, ref ID and rate limit), then global middleware, then clients, then
shared services used by several features, then one `{ }` block per feature.
Services shared across features are created above the blocks; a service used
by one feature only is created inside its block.

Real client IP: the app runs behind a Cloudflare Worker, so set
`e.IPExtractor` to read the header the Worker forwards, trusting only that hop
(`CLIENT_IP_HEADER`, default `CF-Connecting-IP`). Never trust a client-sent `X-Forwarded-For`.
