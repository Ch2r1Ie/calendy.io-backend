---
name: request-validation
description: Use whenever you add or change an API route, request model, handler or service in the calendy.io backend, or change a zod schema in frontend/lib/request-validation.ts. Every request must be validated on the server to the same rules as the frontend zod schema (never weaker), with a body limit on the route.
---

# Request validation (backend must match frontend zod)

The browser validates with zod in `frontend/lib/request-validation.ts`, but the
browser is not a trust boundary. The Go API must enforce **the same rules, or
stricter**, for every request. Never rely on the frontend check.

When either side changes, change both in the same task.

## Checklist for every route

1. **Body limit** on the route in `main.go`: size `middleware.BodyLimit(...)`
   to the request's actual encoded maximum, accounting for JSON and file encoding.
   Check the current route and schema rather than copying limits from another endpoint.
2. **Bind errors** return 400 with `app.Err_InvalidRequest`.
3. **Path params**: parse with the package's `idParam` (int64); a failure is
   400. Public string params (`handle`, `link`, `uid`) are checked for empty and
   for max runes (`maxHandleRunes`, `maxSlugRunes`, `maxUIDRunes`).
4. **Query params** (list `tab`/`cursor`, insights `from`/`to`/`timeZone`, busy
   range) are validated in the service, not trusted.
5. **Fields**: trim first, then check. Count length with
   `utf8.RuneCountInString` (zod counts code points), except fields zod counts
   in bytes (Apple `username`/`password`, calendar ids), which use `len`.
6. Failures return `&app.Err_InvalidRequest`. Do not leak which field failed.
7. Limits live in the package's `constant.go`, named `maxXxxRunes`,
   `maxXxx`, `minXxx`. Never inline a magic number.

## Where validation lives

- Shared helpers in `app/`: `app.ValidEmail`, `app.ValidTimeZone`,
  `app.LoadTimeZone`.
- Per feature, in the service: `buildEventType`, `cleanProfile`, `cleanEntry`,
  `cleanRanges`/`cleanWeekly`/`cleanOverrides`, `parseGuest`, `changeStatus`.
- Question rules: `repo.NormalizeQuestions` in `db/repo/question.go`.

## zod to Go map

| zod rule | Go check |
|---|---|
| `text(n)` (trimmed, <= n code points) | `utf8.RuneCountInString(strings.TrimSpace(v)) <= n` |
| `text(n, true)` (required) | also `!= ""` |
| `zone` | `app.ValidTimeZone` |
| `z.email()` | `app.ValidEmail` (<= 254 runes) |
| `z.iso.date()` | `time.Parse("2006-01-02")` and round-trip equals input |
| `z.iso.datetime({offset})` | `time.Parse(time.RFC3339)` |
| slug `^(?=.{1,64}$)(?!-+$)[a-z0-9-]+$` | `validSlug` |
| handle 3-40, `^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$` | `validHandle` |
| `z.enum([...])` | `map[string]bool` lookup (`kinds`, `locations`, `timeFormats`, `weekStarts`, `validReasons`) |
| time range: int, 0-1440, step 5, start < end | `cleanRanges` |
| ranges: max 12, no overlap | `cleanRanges` |
| weekly: exactly 7 days; overrides: max 400, unique dates | `cleanWeekly`, `cleanOverrides` |
| event duration 5-720; options max 6, unique, include default | `normalizeDurations` |
| seats 2-1000; price 0-99999999 | `checkPaymentAndSeats` |
| questions: max 20, label 1-100, id `^[a-z0-9-]{1,40}$` | `repo.NormalizeQuestions` |
| guests: max 10 emails | `cleanGuests` |
| phone: <= 30, chars `+0-9 ().-`, >= 5 digits | `validPhone` |
| socials: max 8, unique type, https host allow-list | `cleanSocials`, `validURL` |
| time off: end >= start, <= 366 days | `cleanEntry` |
| holidays: max 200, country `^[A-Za-z]{2}$` | `SetHolidays`, `validCountry` |
| calendars: max 250, ids <= 1024 bytes | `SaveCalendars` |

## Rules of thumb

- If the backend can be stricter than zod (extra window checks, ownership,
  plan limits), that is fine. It must never be looser.
- Unknown JSON fields are ignored, same as zod's default object parsing.
- Required-by-question rules (phone, notes, guests, custom answers) are enforced
  from the event type's saved questions, not from what the client sent.
- Validate before any database or third-party call.
- Verify changed validators with appropriate checks and follow `go-backend` for
  the project's test-file convention. Run `go build ./...` and `go vet ./...`.

## Known convention (do not "fix" in passing)

Handlers return HTTP 500 for service errors, with the app code in the body
(`1001` invalid request, `1010` not found, ...). The frontend reads the code.
Changing status codes is a separate, cross-cutting change.
