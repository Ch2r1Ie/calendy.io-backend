# Database schema

The schema is split by domain into `sql/schema/`, one file per domain. Files are applied in name order, so each file only references tables from lower-numbered files.

| File | Domain | Tables | Go code |
|---|---|---|---|
| `01_user.sql` | Users, shared by every domain | `users` | `db/repo/user.go` |
| `02_auth.sql` | Supabase identity mapping | `user_identities` | `app/auth`, `db/repo/user.go` |
| `04_event_type.sql` | Links (event types) | `event_types` | `app/event_type`, `db/repo/event_type.go` |
| `05_availability.sql` | Availability schedules | `schedules` | `app/availability`, `db/repo/schedule.go` |
| `07_booking.sql` | Bookings (the host is the link's owner) | `bookings` | `app/booking`, `app/insights`, `db/repo/booking.go`, `db/repo/insights.go` |
| `08_time_off.sql` | Out of office: time off and blocked holidays | `time_off`, `time_off_holidays`, `time_off_settings` | `app/timeoff`, `db/repo/time_off.go` |
| `09_calendar.sql` | Calendar connections and booking events | `calendar_connections`, `connected_calendars`, `booking_calendar_events` | `app/calendar`, `db/repo/calendar.go` |
| `10_integration.sql` | External provider credentials | `integration_connections`, `integration_meetings` | `db/repo/integration.go` |
| `11_payment.sql` | Stripe payments for paid booking links | `payments` | `app/booking` (payment.go), `app/payment`, `db/repo/payment.go`, `db/repo/payment_history.go` |
| `13_pass.sql` | Packages a host sells, the passes guests buy, their payments (and `bookings.pass_id`, which references passes) | `offers`, `passes`, `pass_payments` | `app/pass`, `app/booking` (pricing.go), `db/repo/pass.go` |

`03`, `06` and `12` are intentionally missing: `03` held the old auth tables (removed when sign-in moved to Supabase), `06` held teams and `12` held discount codes (both removed). Do not reuse them. The next free number is `14`.

A new domain gets the next number and its own file (for example `14_workflow.sql`), named after its `app/<feature>` package. A change to an existing table goes in that table's file. No database has been deployed yet, so there are no migration files: edit the schema file directly, and start a migrations folder only once a real database exists.

## Apply

All files, in order, with psql:

```sh
for f in sql/schema/*.sql; do psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$f"; done
```

For a new Supabase database, inspect the destination first and apply the schema
only if the Calendy tables do not already exist. Then apply
`sql/supabase/protect-app-tables.sql` to enable row-level security on the
application tables. No direct Data API access policies are added: the Go backend
must connect with the table-owning role or a role with `BYPASSRLS`.

Throwaway database for checking a change (the postgres image runs the folder's files in name order on first start):

```sh
docker run --rm -d --name calendy-db -e POSTGRES_PASSWORD=x -p 5433:5432 \
  -v "$PWD/sql/schema:/docker-entrypoint-initdb.d:ro" postgres:17
docker rm -f calendy-db
```

With that database up, the Postgres checks in `db/repo` (`pass_payment_pg_test.go`) run against it: `CALENDY_TEST_DSN='postgres://postgres:x@localhost:5433/postgres?sslmode=disable' go test ./db/repo/`. Without the variable they are skipped.

## Repo files that read bookings

| File | Use |
|---|---|
| `db/repo/booking.go` | Booking lists and lookups, hosts, busy times, per-host counts, creation, status changes |
| `db/repo/insights.go` | Booking totals, trend, links, guests and members |
| `db/repo/payment.go` | Payment completion and expiry update bookings; seat takers read them |
| `db/repo/profile.go` | Account deletion removes the user's bookings |
