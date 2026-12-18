# Database schema

The schema is split by domain into `sql/schema/`, one file per domain. Apply the files in name order because later files depend on tables created by earlier files. All files use the same database.

| File | Domain | Tables | Go code |
|---|---|---|---|
| `01_user.sql` | Users, shared by every domain | `users` | `db/repo/user.go` |
| `02_auth.sql` | Supabase identity mapping | `user_identities` | `app/auth`, `db/repo/user.go` |
| `04_event_type.sql` | Links (event types) | `event_types` | `app/event_type`, `db/repo/event_type.go` |
| `05_availability.sql` | Availability schedules, and which schedule a link uses | `schedules`, `event_types.schedule_id` | `app/availability`, `db/repo/schedule.go` |
| `07_booking.sql` | Bookings (the host is the link's owner) | `bookings` | `app/booking`, `app/insights`, `db/repo/booking.go`, `db/repo/insights.go` |
| `08_time_off.sql` | Out of office: time off and blocked holidays | `time_off`, `time_off_holidays`, `time_off_settings` | `app/timeoff`, `db/repo/time_off.go` |
| `09_calendar.sql` | Calendar connections and booking events | `calendar_connections`, `connected_calendars`, `booking_calendar_events` | `app/calendar`, `db/repo/calendar.go` |
| `10_integration.sql` | External provider credentials | `integration_connections`, `integration_meetings` | `db/repo/integration.go` |
| `11_payment.sql` | Stripe payments for paid booking links | `payments` | `app/booking` (payment.go), `app/payment`, `db/repo/payment.go`, `db/repo/payment_history.go` |

`03`, `06`, `12` and `13` are intentionally missing: `03` held the old auth tables (removed when sign-in moved to Supabase), `06` held teams, `12` held discount codes, and `13` held passes (all removed). Do not reuse them. The next free number is `14`.

A new domain gets the next number and its own file (for example `14_workflow.sql`), named after its `app/<feature>` package. A change to an existing table goes in that table's file. No database has been deployed yet, so there are no migration files: edit the schema file directly, and start a migrations folder only once a real database exists.

## Apply

All files, in order, with psql:

```sh
(for f in sql/schema/*.sql; do
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$f" || exit 1
done)
```

For a new Supabase database, inspect the destination first and apply the schema
only if the Calendy tables do not already exist. Then apply
`sql/supabase/protect-app-tables.sql` to enable row-level security on the
application tables. No direct Data API access policies are added: the Go backend
must connect with the table-owning role or a role with `BYPASSRLS`.

Throwaway database for checking a change:

```sh
docker run --rm -d --name db -e POSTGRES_PASSWORD=x -p 5433:5432 postgres:17
until docker exec db pg_isready -U postgres; do sleep 1; done
(for f in sql/schema/*.sql; do
  docker exec -i db psql -U postgres -v ON_ERROR_STOP=1 < "$f" || exit 1
done)
```

With that database up, the Postgres checks in `db/repo` run against it: `CALENDY_TEST_DSN='postgres://postgres:x@localhost:5433/postgres?sslmode=disable' go test ./db/repo/`. Without the variable they are skipped. Remove the database afterward with `docker rm -f db`.

## Clear application data

`sql/truncate.sql` deletes all rows from the listed Calendy application tables and resets their identity sequences; it leaves the tables and schema in place. It does not remove Supabase Auth accounts or data held by external services. Run it only after checking which database `DATABASE_URL` points to:

```sh
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f sql/truncate.sql
```

The script uses `RESTRICT`, so PostgreSQL stops if another table references a listed table. Add any new application tables to the script when updating the schema.

## Repo files that read bookings

| File | Use |
|---|---|
| `db/repo/booking.go` | Booking lists and lookups, hosts, busy times, per-host counts, creation, status changes |
| `db/repo/insights.go` | Booking totals, trend, links, guests and members |
| `db/repo/payment.go` | Payment completion and expiry update bookings; seat takers read them |
| `db/repo/profile.go` | Account deletion removes the user's bookings |
