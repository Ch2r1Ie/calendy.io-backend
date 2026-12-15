---
name: go-backend
description: Follow the calendy.io Go backend conventions for feature packages, repository interfaces, external clients, API responses, and endpoint specifications.
---

# calendy.io Go backend

The layout and code style come from the Expense backend (an Echo API in
production). Unlike Expense, the database layer is plain `database/sql` with
the pgx Postgres driver, no ORM. Follow them so every package reads the same way. Sign-in,
sessions and 2FA belong to the `auth` skill; this skill is about where code
goes and how it is written.

## Rules that always apply

1. **Layers, one direction.** `main.go` wires everything. `app/<feature>`
   (handler → service) calls `db/repo` through interfaces and
   `http/<service>` through interfaces. `app/` never imports `net/http`
   clients or SQL; `db/repo` and `http/*` never import `app/<feature>`; no
   `app/<feature>` imports another (share through `app/` helpers or interfaces).
2. **A feature is four files**: `constant.go`, `model.go`, `service.go`,
   `handler.go` in `app/<feature>/`. Split a big service into more files by
   topic (`create.go`, `edit.go`), same package, never sub-packages.
3. **Handlers are thin**: read context values, bind/parse, call the service
   once, answer. No business rules, no validation beyond "is it JSON / is the
   path param a number".
4. **Services validate and decide**, and return the shared errors from
   `app/error.go` (`&app.Err_InvalidRequest`, `&app.Err_NotFound`, ...).
   Raw errors pass through unchanged and become `9999`; repo failures a service
   chooses to map are `2000`.
5. **Every response uses the envelope**:
   `{"code":"0000","message":"Success","data":...}` via
   `app.HTTPSuccessResponse`, errors via `app.NewErrorResponse(err)`.
   Service errors are HTTP 500 with the code in the body; only bad JSON / bad
   path params are 400, auth failures 401, membership/role 403, rate limit 429.
6. **Routes are GET and POST only.** Writes are `POST /api/x`,
   `POST /api/x/:id`, deletes are `POST /api/x/:id/delete`. Every POST route
   gets `middleware.BodyLimit(...)` sized to its body.
7. **No `time.Now()` in services.** They take `now func() time.Time`; main
   passes `time.Now`. Store and return times in UTC (RFC 3339); convert to a
   user's timezone only where the feature needs it (bookings, availability).
8. **Config only from env** through `config.C()`; secrets never in code or
   logs. Outside calls use `httpx` (`httpx.Do`), which redacts errors.
9. **Go code has no comments** (only `//go:` directives). How the code
   behaves is written in `spec/<endpoint>.txt` and `CLAUDE.md`, updated in the
   same change as the code.
10. **No `_test.go` files unless asked.** The interfaces and `now` injection
    exist so tests are easy when they are asked for (see
    `references/code-style.md`, Tests).
11. **Name a value before passing it.** A struct, slice or map literal is
    assigned to a named variable first and the variable is passed; never
    build one inside a call's arguments (`append` elements and empty literals like `struct{}{}` excepted). See
    `references/code-style.md`, General.
12. **Log failures and state changes for investigation.** Plain `slog` with
    `slog.ErrorContext` (never `slog.Warn`), the `app.ErrAttr(err)` field and the ids of the
    rows involved; one Info line per business event; small fields only (ids and counts, never
    emails, tokens, bodies or slices). Read the `logging` skill before writing a service.

## Adding an endpoint or feature

1. Find what the frontend expects: `../frontend/lib/queries/<name>.ts` and
   its types. Match field names (camelCase JSON) and shapes.
2. Repo: add the queries to `db/repo/<table>.go` behind a
   `<Thing>Repository` interface with `var _ ThingRepository = (*Repo)(nil)`.
3. Outside API (Google Calendar, Zoom, email, ...): `http/<service>/` with
   `client.go` (interface + `New`, built on `http/httpx`), `model.go`,
   `constant.go`, `error.go`.
4. Feature: `app/<feature>/` four files. Request/response structs in
   `model.go`, limits in `constant.go`, `toX(row)` mappers at the bottom of
   `service.go`.
5. Wire in `main.go` inside its own `{ }` block:
   `xService := x.NewService(r, ..., timer)`, `xHandler := x.NewHandler(xService)`,
   then the routes with their middleware chain.
6. Write `spec/<feature>-<action>.txt` and add it to `spec/README.md`.
7. Run the checks.

## Checks

```sh
gofmt -l .        # must print nothing
go vet ./...
go build ./...
```

`make check` runs all three; `make run` loads `.env.local` and runs. Do not report
work as done until all three pass.

## References (read the one you need)

- `references/layout.md`: the full directory tree, what each package owns,
  the calendy feature → package map, `main.go` structure.
- `references/code-style.md`: copyable templates for handler, service,
  model, constant, repo, http client, middleware, config, plus naming, error
  handling and test conventions.
- `references/api-contract.md`: envelope, error codes and HTTP statuses,
  route and middleware conventions, the `spec/` file format.
