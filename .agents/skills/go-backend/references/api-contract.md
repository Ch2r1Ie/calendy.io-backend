# API contract

## Envelope

Success, HTTP 200:

```json
{"code": "0000", "message": "Success", "data": { ... }}
```

An action with nothing to return sends `app.HTTPSuccessResponse(struct{}{})`
(`data` is omitted because of `omitempty`).

Error, any non-200:

```json
{"code": "1010", "message": "not found"}
```

Clients branch on `code`, never on `message` or the HTTP status alone.

## Codes and HTTP statuses

| HTTP | Code | When | Who answers |
|---|---|---|---|
| 200 | `0000` | success | handler |
| 400 | `1001` | body is not JSON, path/query param not parseable, required header missing | handler / middleware |
| 401 | `1005` | no, invalid or expired Supabase token, or no confirmed email | auth middleware |
| 403 | `1006` | cross-origin POST rejected (`http.CrossOriginProtection` in `main.go`) | main.go |
| 429 | `1007` | rate limited | per-path rate limiter (`middleware/ratelimit.go`) |
| 500 | `1001` | validation failed in the service | service |
| 500 | `1006` | team: only the owner may do this | service |
| 500 | `1010` | not found (or not the caller's) | service |
| 500 | `1011` | duplicate / state conflict | service |
| 403 | `1012` | step-up needed: no second factor proved recently | `RequireRecentMFA` |
| 401 | `1016` | token is not aal2 and the user has a verified factor (MFA pending) | auth middleware |
| 500 | `1017` | booking: the time is not offered (outside hours, window or notice) or a host took it meanwhile | service |
| 500 | `1018` | profile: the username is already used or reserved | service |
| 500 | `1019` | calendar: a calendar provider refused the stored access (revoked or expired); reconnect | service |
| 500 | `1020` | payment: Stripe is not connected or configured for a paid link, or a Stripe call failed | service |
| 500 | `1021` | payment: the card was declined when charging a held card | service |
| 500 | `2000` | lock timeout, repo failure or provider failure the service maps on purpose | service |
| 500 | `9999` | any other error | `NewErrorResponse` default |

Every service error goes out as HTTP 500 with its code; the handler does not
pick statuses per error. Add new codes to this table when you add them to
`app/error.go`.

## Routes

- Prefix `/api/<feature>` (kebab-case: `/api/event-type`). Webhooks under
  `/webhook/<provider>`. Probes `/liveness`, `/readiness`, `/health` sit
  outside the global middleware.
- GET for reads, POST for every write. No PUT/PATCH/DELETE (CORS allows
  GET and POST only):
  - `GET /api/x` list, `GET /api/x/:id` one
  - `POST /api/x` create
  - `POST /api/x/:id` update
  - `POST /api/x/:id/delete` delete
  - `POST /api/x/:id/<verb>` other actions (`/cancel`, `/confirm`,
    `/decline`, `/charge`)
- Middleware order on a route: `BodyLimit` first (POST only), then auth,
  then membership/role:
  `e.POST("/api/x", h.Create, middleware.BodyLimit("8K"), requireAuth)`.
- Body limits sized to the request: `1K` status flips, `4K` small forms,
  `8K`–`32K` larger forms, MB only for uploads and webhooks.
- Public routes (booking page, OAuth callbacks) list no auth middleware
  and validate everything they read; the per-path rate limiter still applies.
- Handler timeout and server write timeout are set globally in `main.go`;
  long work (sending emails, syncing calendars) goes to a background job,
  not a request.

## spec/ files

One plain-text file per endpoint, `spec/<feature>-<action>.txt`, indexed in
`spec/README.md` (file → method + path + one-line purpose). Written from the
code, updated in the same change as the code. Shape:

```
POST /api/event-type   (create an event type)
==================
Sources: app/event_type/handler.go (Create), service.go (Create), constant.go
         db/repo/event_type.go (AddEventType), main.go

Route: requireAuth + body limit 8K, per-path rate limiter (main.go).

Before the handler runs:
  no / invalid session                -> HTTP 401 1005

Responses: success is HTTP 200 {code: "0000", message: "Success", data: ...}.
Errors from the service are HTTP 500 with their code: 1001 invalid request,
1011 conflict, 2000 technical, 9999 anything else.


FLOW

  Body: {title, slug, duration}   (a body that is not JSON -> HTTP 400 1001)
       |
       v
  title trimmed, required, at most 100 characters
  slug lowercase letters, digits, '-', at most 64
  duration 5..720 minutes
       +-- fails -> 1001
       |
       v
  INSERT event type {user_id, title, slug, duration, created_at}
       +-- same slug for this user already exists -> 1011
       +-- DB error                               -> 9999
       |
       v
  {id, title, slug, duration, hidden}

  Notes in plain sentences: why a rule exists, what the frontend shows.
```

Keep every error the endpoint can return in the spec, including the ones
from middleware, so the frontend can handle each code without reading Go.
