# Code style and templates

Templates use a made-up `event_type` feature. Copy the shape, not the fields.

## General

- No comments in Go code (only `//go:` directives). If something needs
  explaining, the explanation goes in `spec/` or `CLAUDE.md`.
- `gofmt` formatting; imports in three groups: standard library, third party,
  then `backend/...`.
- Constructors are `New` / `NewService` / `NewHandler` / `NewXFunc`
  (middleware). Structs hold deps in short unexported fields
  (`repo`, `files`, `google`, `now`).
- Exported only what another package calls. Helpers, constants and wire
  structs are unexported.
- Values over pointers for results (`(EventType, error)`, return
  `EventType{}` on error). Pointers only for "optional" (`*string`,
  `*time.Time`) and for errors (`&app.Err_NotFound`).
- `ctx context.Context` is the first parameter of every service, repo and
  client method; take it from `c.Request().Context()` in the handler.
- Early returns; check `errors.Is(err, X)` cases first, then `if err != nil`.
- Never build a struct, slice or map literal inside a function call's
  arguments. Assign it to a named variable first, then pass the variable.
  The name says what the value is (`payments`, `busy`, `input`, `ids`).
  Two exceptions: `append(list, T{...})`, where the literal is the new
  element, and an empty literal such as `struct{}{}`.

  ```go
  payments := booking.Payments{Accounts: integrationService, Gateway: stripeClient, FrontendURL: cfg.Auth.FrontendURL}
  busy := []booking.BusyFunc{repository.TimeOffSpans, calendarService.Busy}
  bookingService := booking.NewService(repository, bookingNotifier, payments, busy, timer)
  ```
- A long SQL call puts the query and its args on their own lines.
- Lengths of user text are counted in runes (`utf8.RuneCountInString`),
  after `strings.TrimSpace`.
- Allocate result slices with `make([]T, 0, len(rows))` so empty lists
  encode as `[]`, not `null`.
- JSON tags are camelCase, matching the frontend types.

## constant.go

```go
package event_type

const (
	maxTitleRunes = 100
	maxSlugRunes  = 64
	minDuration   = 5
	maxDuration   = 720
)
```

## model.go

```go
package event_type

type EventType struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Duration int    `json:"duration"`
	Hidden   bool   `json:"hidden"`
}

type EventTypesResponse struct {
	EventTypes []EventType `json:"eventTypes"`
}

type CreateRequest struct {
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Duration int    `json:"duration"`
}
```

List responses wrap the slice in an object (`{"eventTypes": [...]}`) so
fields can be added later without breaking clients.

## handler.go

```go
package event_type

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"backend/app"
	"backend/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	resp, err := h.svc.List(ctx, userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Create(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req CreateRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Create(ctx, userID, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Delete(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id := c.Param("id")
	if id == "" {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	if err := h.svc.Delete(ctx, userID, id); err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}
```

Every handler method has the same three blocks: context values, input,
service call + answer. Numeric ids are parsed with `strconv.ParseUint`
(400 on failure); optional query params become pointers (`*uint64`) before
the service call.

## service.go

```go
package event_type

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	repo repo.EventTypeRepository
	cal  calendarChecker
	now  func() time.Time
}

type calendarChecker interface {
	Busy(ctx context.Context, userID string, from, to time.Time) ([]repo.Busy, error)
}

func NewService(r repo.EventTypeRepository, cal calendarChecker, now func() time.Time) *Service {
	return &Service{repo: r, cal: cal, now: now}
}

func (s *Service) List(ctx context.Context, userID string) (EventTypesResponse, error) {
	rows, err := s.repo.EventTypes(ctx, userID)
	if err != nil {
		return EventTypesResponse{}, err
	}

	eventTypes := make([]EventType, 0, len(rows))
	for _, row := range rows {
		eventTypes = append(eventTypes, toEventType(row))
	}

	return EventTypesResponse{EventTypes: eventTypes}, nil
}

func (s *Service) Create(ctx context.Context, userID string, req CreateRequest) (EventType, error) {
	title := strings.TrimSpace(req.Title)
	slug := strings.TrimSpace(req.Slug)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes || !validSlug(slug) || req.Duration < minDuration || req.Duration > maxDuration {
		return EventType{}, &app.Err_InvalidRequest
	}

	eventType := repo.TblEventType{
		UserID:    userID,
		Title:     title,
		Slug:      slug,
		Duration:  req.Duration,
		CreatedAt: s.now().UTC(),
	}
	row, err := s.repo.AddEventType(ctx, eventType)
	if errors.Is(err, repo.ErrDuplicate) {
		return EventType{}, &app.Err_Conflict
	}
	if err != nil {
		return EventType{}, err
	}

	return toEventType(row), nil
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	err := s.repo.DeleteEventType(ctx, userID, id)
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}
	return err
}

func validSlug(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > maxSlugRunes {
		return false
	}
	return strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

func toEventType(row repo.TblEventType) EventType {
	return EventType{
		ID:       row.ID,
		Title:    row.Title,
		Slug:     row.Slug,
		Duration: row.Duration,
		Hidden:   row.Hidden,
	}
}
```

- The service takes the **narrowest interface** it needs: a repo interface
  from `db/repo`, a client interface from `http/<service>`, or a small
  unexported interface declared in the service file for another feature's
  service (`calendarChecker` above). Never take another feature's `*Service`.
- Mapping repo errors to app errors happens here, only here:
  not found → `Err_NotFound`, duplicate → `Err_Conflict`, lock timeout →
  `Err_Technical`, "row exists but not yours" → `Err_Forbidden` (only on a
  confirmed absence of access; other failures stay errors).
- Scope every query by the caller (`userID`, `teamID`) in the repo call
  itself, so a wrong id gives not-found, never someone else's row.

## db/repo/<table>.go

Plain `database/sql` with the pgx driver (`github.com/jackc/pgx/v5/stdlib`),
no ORM. Queries are SQL strings with `$1, $2` placeholders, run on `r.q`
(the pool, a transaction or a locked connection, whichever the Repo is bound
to).

```go
package repo

import (
	"context"
	"time"
)

type EventTypeRepository interface {
	EventTypes(ctx context.Context, userID string) ([]TblEventType, error)
	EventType(ctx context.Context, userID, id string) (TblEventType, error)
	AddEventType(ctx context.Context, e TblEventType) (TblEventType, error)
	DeleteEventType(ctx context.Context, userID, id string) error
}

var _ EventTypeRepository = (*Repo)(nil)

const eventTypeColumns = "id, user_id, title, slug, duration, hidden, created_at"

func (r *Repo) EventTypes(ctx context.Context, userID string) ([]TblEventType, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+eventTypeColumns+" FROM event_type WHERE user_id = $1 ORDER BY created_at, id",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TblEventType
	for rows.Next() {
		var e TblEventType
		if err := scanEventType(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repo) EventType(ctx context.Context, userID, id string) (TblEventType, error) {
	var e TblEventType
	row := r.q.QueryRowContext(ctx,
		"SELECT "+eventTypeColumns+" FROM event_type WHERE id = $1 AND user_id = $2",
		id, userID,
	)
	if err := scanEventType(row, &e); err != nil {
		return TblEventType{}, translate(err)
	}
	return e, nil
}

func (r *Repo) AddEventType(ctx context.Context, e TblEventType) (TblEventType, error) {
	err := r.q.QueryRowContext(ctx,
		"INSERT INTO event_type (user_id, title, slug, duration, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id",
		e.UserID, e.Title, e.Slug, e.Duration, e.CreatedAt,
	).Scan(&e.ID)
	if err != nil {
		return TblEventType{}, translate(err)
	}
	return e, nil
}

func (r *Repo) DeleteEventType(ctx context.Context, userID, id string) error {
	return affectedOne(r.q.ExecContext(ctx,
		"DELETE FROM event_type WHERE id = $1 AND user_id = $2",
		id, userID,
	))
}

type scanner interface{ Scan(dest ...any) error }

func scanEventType(s scanner, e *TblEventType) error {
	return s.Scan(&e.ID, &e.UserID, &e.Title, &e.Slug, &e.Duration, &e.Hidden, &e.CreatedAt)
}
```

`TblEventType` lives in `entity.go` as a plain struct (no tags), field order
matching its `columns` constant:

```go
type TblEventType struct {
	ID        string
	UserID    string
	Title     string
	Slug      string
	Duration  int
	Hidden    bool
	CreatedAt time.Time
}
```

- `repo.Repo` implements every interface; `main.go` passes the same `r` to
  every service.
- Interface methods are nouns for reads (`EventTypes`, `EventType`) and
  verb+noun for writes (`AddEventType`, `UpdateEventType`,
  `DeleteEventType`).
- Every query is scoped by its owner (`user_id = $n`, `team_id = $n`) in
  the SQL itself.
- Always placeholders, never string-built values. Only fixed identifiers
  (column lists, `ORDER BY` picked from a whitelist) are concatenated.
- One `xxxColumns` constant and one `scanXxx` per table, so SELECT and Scan
  never drift apart. `defer rows.Close()` and return `rows.Err()`.
- Errors go through `translate(err)`: `sql.ErrNoRows` → `ErrNotFound`,
  unique violation `23505` → `ErrDuplicate`. A delete/update uses
  `affectedOne(r.q.ExecContext(...))`, which gives `ErrNotFound` on 0 rows.
- Nullable columns scan into `sql.NullString` / `*string` / `*time.Time`.
  Times are `timestamptz` and stored in UTC.
- Multi-step writes: `r.Transaction(ctx, func(tx *Repo) error {...})`;
  return an error to roll back. A Transaction inside a Transaction joins the
  outer one.
- Serialised work (no double booking of one slot):
  `r.Locked(ctx, LockKey("booking", hostID), func(l *Repo) error {...})`
  holds a Postgres advisory lock on one pooled connection (waits up to 10 s,
  then `ErrLockTimeout`, which the service maps to `Err_Technical`).
  `l.Transaction` inside it is allowed; `Locked` inside `Locked` or inside a
  Transaction is refused.
- Schema: every change goes in its domain's file in `sql/schema/` (see `sql/README.md`).

## http/<service>/client.go

```go
package google_calendar

import (
	"context"
	"fmt"
	"net/http"

	"backend/http/httpx"
)

type Client interface {
	FreeBusy(ctx context.Context, token string, req FreeBusyRequest) (FreeBusy, error)
}

type client struct {
	http *http.Client
}

func New() Client {
	return &client{http: httpx.NewClient(requestTimeout)}
}

func (c *client) FreeBusy(ctx context.Context, token string, req FreeBusyRequest) (FreeBusy, error) {
	var result freeBusyResponse
	request := httpx.Request{
		Method: http.MethodPost,
		URL:    apiBaseURL + freeBusyPath,
		Bearer: token,
		JSON:   toFreeBusyBody(req),
	}
	err := httpx.Do(ctx, c.http, request, &result)
	if httpx.Status(err) == http.StatusUnauthorized {
		return FreeBusy{}, ErrUnauthorized
	}
	if err != nil {
		return FreeBusy{}, fmt.Errorf("google: freebusy request: %w", err)
	}

	return toFreeBusy(result), nil
}
```

- `New` returns the interface; the struct stays unexported.
- Every outside call goes through `httpx.Do`; build the client with
  `httpx.NewClient(timeout)` (no redirects). Responses are capped at 1 MiB.
  `out` may be a struct pointer, `*[]byte` for raw bytes, or nil. A non-2xx
  answer is a `*httpx.StatusError`; read it with `httpx.Status(err)`.
  OAuth token calls use `httpx.Exchange` and `httpx.Refresh`.
- Error messages start with the provider name: `"google: ..."`, wrapped with
  `%w`. Known provider outcomes become sentinels in `error.go`
  (`var ErrUnauthorized = errors.New("google: token rejected")`).
- Wire structs (`freeBusyResponse`) are unexported; the package returns its
  own clean exported types. Provider codes and paths live in `constant.go`.
- `httpx.Do` redacts transport errors (`httpx.Redact`); never log a request
  body or token.

## middleware/<name>.go

```go
func (a *Auth) RequireAuth() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			token, ok := strings.CutPrefix(c.Request().Header.Get(echo.HeaderAuthorization), bearerPrefix)
			if !ok || token == "" {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
			}

			claims, err := a.supabase.Verify(c.Request().Context(), token)
			if err != nil {
				return c.JSON(http.StatusUnauthorized, app.NewErrorResponse(&app.Err_Unauthorized))
			}

			userID, err := a.userID(c.Request().Context(), claims)
			if err != nil {
				return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
			}

			c.Set(xUserID, userID)
			return next(c)
		}
	}
}
```

(Simplified from `middleware/auth.go`, which also handles MFA states.)
Getters live in `middleware/constant.go` and take a minimal interface so
they work with any context:

```go
func UserID(c interface{ Get(string) any }) int64 {
	id, _ := c.Get(xUserID).(int64)
	return id
}
```

Token and MFA details: `auth` skill.

## config/config.go

```go
type Config struct {
	Server        Server
	AccessControl AccessControl
	Database      Database
	Header        Header
	RateLimit     RateLimit
	Google        Google
	Supabase      Supabase
	Email         Email
	Auth          Auth
	Calendar      Calendar
	Integrations  Integrations
}

type Server struct {
	Port string `env:"PORT,notEmpty"`
}

type RateLimit struct {
	RPS       float64       `env:"RATE_LIMIT_RPS" envDefault:"20"`
	Burst     int           `env:"RATE_LIMIT_BURST" envDefault:"40"`
	ExpiresIn time.Duration `env:"RATE_LIMIT_EXPIRES_IN" envDefault:"3m"`
}
```

One sub-struct per concern, `github.com/caarlos0/env/v11` tags,
`notEmpty` for what the app cannot run without, `envDefault` for tunables.
`C()` parses once (`sync.Once`) and `log.Fatal`s on error. Each new var also
goes in `.env.template` with a one-line comment.

## Errors (app/error.go)

`app/error.go` is the one list of codes (1001, 1005, 1006, 1007, 1010, 1011,
1012, 1016-1021, 2000, 9999); the table with HTTP statuses is in
`references/api-contract.md`.

```go
Err_NotFound = AppError{Code: "1010", Message: "not found"}
```

A new feature-specific code gets the next free `10xx` number (after 1021),
is added to the table in `references/api-contract.md` and told to the
frontend. Return it as a pointer: `return &app.Err_SlotUnavailable`.
