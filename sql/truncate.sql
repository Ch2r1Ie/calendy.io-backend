-- Deletes all Calendy application data and resets identity sequences.
-- Run only against the intended database. Supabase Auth users are not removed.
-- RESTRICT prevents this script from silently truncating other dependent tables.
BEGIN;

TRUNCATE TABLE
    public.users,
    public.user_identities,
    public.event_types,
    public.schedules,
    public.bookings,
    public.time_off,
    public.time_off_holidays,
    public.time_off_settings,
    public.calendar_connections,
    public.connected_calendars,
    public.booking_calendar_events,
    public.integration_connections,
    public.integration_meetings,
    public.payments
RESTART IDENTITY RESTRICT;

COMMIT;
