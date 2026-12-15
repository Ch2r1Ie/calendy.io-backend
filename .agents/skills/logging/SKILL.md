---
name: logging
description: How to log in the calendy.io Go backend so an incident can be investigated later. Use whenever writing, changing or reviewing Go code that can fail or change state (services in app/<feature>, repo calls, outside APIs, webhooks, background goroutines, middleware): add slog calls with slog.ErrorContext (never slog.Warn), put the error and the ids needed to find the row in the fields, and keep every field small so logs cannot fill the disk or spike memory.
---

# Logging for investigation

Logs are how a person, months later, finds out what went wrong in something nobody expected. Every
place that can fail or change state should leave a line that answers: **what operation, for whom
(ids), what error**. Use plain `log/slog`; the handler (`logger/logger.go`) adds the request ref-id,
the source file and line, and clips oversized fields.

## Rules

1. **Failures are `slog.ErrorContext`. Never `slog.Warn` / `slog.WarnContext`.** If something did
   not work as it should, it is an error, even when the user still got an answer (a calendar event
   that was not added, an email that was rejected, a refund that failed). Use `slog.InfoContext`
   for normal business events. `slog.Debug` only for noise you want off in production.
2. **Always pass `ctx`** (`slog.ErrorContext(ctx, ...)`), so the ref-id from `RefIDMiddleware`
   ties the line to the request. In a goroutine use the `context.WithoutCancel` / `WithTimeout`
   context you already made for it.
3. **Log where the error is born, once.** Log at the call into a dependency that failed (a
   `s.repo...`, `s.pay.Gateway...`, `s.calendar...`, `s.video...` call, `app.Decrypt`, an outside
   API) and then just `return err`. Do not log again in each caller up the chain, and do not log
   expected business outcomes (`&app.Err_NotFound`, `&app.Err_InvalidRequest`, `repo.ErrNotFound`
   mapped to a 4xx): the response middleware already logs every non-200 response with its code.
4. **Message = operation, then "failed"**: `"event_type.update failed"`, `"booking.start_checkout failed"`.
   Dotted `feature.action` names are greppable and stable. No sentences, no error text in the message.
5. **Error text goes in a field**: `app.ErrAttr(err)` (key `error`, clipped to 400 runes). Never
   build the message with `"..."+err.Error()`.
6. **Add the ids that find the row**, as typed attrs: `slog.Int64("user_id", userID)`,
   `slog.Int64("booking_id", b.ID)`, `slog.Int64("event_type_id", e.ID)`,
   `slog.String("provider", p)`, plus the numbers that explain the failure (`amount_cents`, `hosts`, `attempt`).
   Stable key names across the codebase: `user_id` (the acting user), `host_id`, `booking_id`,
   `event_type_id`, `payment_id`, `pass_id`, `offer_id`, `connection_id`, `provider`,
   `event_id` (Stripe), `invoice_id`, `subscription_id`.
7. **Log business events at Info**, one line each, after the change succeeded: `booking.created`,
   `booking.status_changed` (from, to), `booking.payment_completed`, `pass.activated`,
   `pass.renewed`, `pass.ended`, `event_type.created`, `user.deleted`. These are the timeline you
   read first in an incident.
8. **Swallowed errors must still be logged.** Whenever code ignores an error and carries on
   (background sync, best-effort cleanup, "treat as free"), log it at Error with the ids, then
   continue. A bare `_ =` on a call that can fail needs a reason.
9. **Webhooks and background jobs log their identity** (`event_id`, `invoice_id`, `booking_id`,
   counts per run), because there is no user request around them.

## What never goes in a log

- Secrets and credentials: tokens, passwords, API keys, signatures, webhook payloads, pass codes,
  OAuth codes, the cron secret, and the booking `uid` (it is the guest's link to manage the booking: log
  the numeric `booking_id` instead).
- Personal data: email addresses, names, phone numbers, notes, answers, addresses, calendar
  event text, meeting links. Log the id (`user_id`, `booking_id`) and look the row up.
- Request or response bodies, SQL with values, file contents, `[]byte`, images.
  Outside calls go through `httpx`, which already logs method, redacted URL, status and a short
  filtered body; do not add your own body logging.

## Keep fields small (disk and memory)

- Log **ids, counts, sizes and short enums**, never the thing itself: `slog.Int("bytes", len(data))`,
  not `data`; `slog.Int("hosts", len(hosts))`, not the slice.
- No `slog.Any` of structs, slices, maps or request/response models. No `%+v` dumps.
- No logging inside tight loops over unbounded data. Log once after the loop with counts
  (`failed`, `total`), or log only the first failure plus the count.
- Error text is clipped by `app.ErrAttr` (400 runes). The handler also clips every string field to
  1000 bytes and replaces `[]byte` with `[bytes omitted]`; that is a safety net, not permission to
  pass large values.
- Do not log on every successful read or every request. Info is for state changes and for
  background runs that did something. Hot paths (slot lists, public pages) log failures only.

## Shape of a call

```go
row, err := s.repo.AddEventType(ctx, eventType)
if errors.Is(err, repo.ErrDuplicate) {
	return EventType{}, &app.Err_Conflict
}

if err != nil {
	slog.ErrorContext(ctx, "event_type.create failed", app.ErrAttr(err), slog.Int64("user_id", userID))

	return EventType{}, err
}

slog.InfoContext(ctx, "event_type.created", slog.Int64("user_id", userID), slog.Int64("id", row.ID))
```

A swallowed error in a background goroutine:

```go
if err := s.bookings.SetBookingMeetingURL(ctx, b.ID, meetURL, s.now().UTC()); err != nil {
	slog.ErrorContext(ctx, "booking.save_meeting_url failed", app.ErrAttr(err), slog.Int64("booking_id", b.ID))
}
```

## Checklist before finishing

1. `grep -rn "slog.Warn" --include='*.go' .` finds nothing.
2. Every new `if err != nil` that returns an error from a repo, gateway or outside call has a
   `slog.ErrorContext` with `app.ErrAttr(err)` and the ids; no new `"..."+err.Error()`.
3. Every new swallowed error is logged.
4. Every new state change (create, cancel, pay, delete) has one Info event with ids.
5. No field holds an email, name, token, code, body or a slice/struct.
6. `go build ./... && go vet ./... && go test ./...`.
