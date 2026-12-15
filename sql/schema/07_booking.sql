CREATE TABLE bookings (
    id                 bigserial PRIMARY KEY,
    uid                text        NOT NULL,
    title              text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    event_type_id      bigint      NOT NULL REFERENCES event_types (id) ON DELETE RESTRICT,
    start_at           timestamptz NOT NULL,
    end_at             timestamptz NOT NULL,
    status             text        NOT NULL CHECK (status IN ('accepted', 'unconfirmed', 'awaiting-payment', 'canceled')),
    attendee_name      text        NOT NULL CHECK (char_length(attendee_name) BETWEEN 1 AND 100),
    attendee_email     text        NOT NULL CHECK (char_length(attendee_email) BETWEEN 3 AND 254),
    attendee_time_zone text        NOT NULL CHECK (char_length(attendee_time_zone) BETWEEN 1 AND 64),
    attendee_phone     text        NOT NULL DEFAULT '' CHECK (char_length(attendee_phone) <= 30),
    notes              text        NOT NULL DEFAULT '' CHECK (char_length(notes) <= 1000),
    guest_emails       jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(guest_emails) = 'array'),
    answers            jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(answers) = 'array'),
    meeting_url        text        NOT NULL DEFAULT '' CHECK (char_length(meeting_url) <= 2048),
    location_option    jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(location_option) = 'object'),
    cancel_reason      text        NOT NULL DEFAULT '' CHECK (char_length(cancel_reason) <= 500),
    -- Add-ons the guest chose, as [{id, name, priceCents}] frozen at booking time, and their sum.
    addons             jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(addons) = 'array'),
    addons_cents       integer     NOT NULL DEFAULT 0 CHECK (addons_cents >= 0),
    -- Sessions booked together share series_uid; series_index is 1-based, series_total the count booked. '' / 0 = single booking.
    -- Set once the 24 hour / 1 hour reminder email has been claimed for sending (at most once each).
    reminder_24h_sent_at timestamptz,
    reminder_1h_sent_at  timestamptz,
    series_uid         text        NOT NULL DEFAULT '' CHECK (char_length(series_uid) <= 64),
    series_index       integer     NOT NULL DEFAULT 0 CHECK (series_index >= 0),
    series_total       integer     NOT NULL DEFAULT 0 CHECK (series_total >= 0),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CHECK (end_at > start_at)
);

CREATE UNIQUE INDEX bookings_uid_key ON bookings (uid);
CREATE INDEX bookings_event_type_id_idx ON bookings (event_type_id);
CREATE INDEX bookings_series_uid_idx ON bookings (series_uid) WHERE series_uid <> '';
CREATE INDEX bookings_reminder_idx ON bookings (start_at) WHERE status = 'accepted' AND (reminder_24h_sent_at IS NULL OR reminder_1h_sent_at IS NULL);
CREATE INDEX bookings_start_at_idx ON bookings (start_at);
CREATE INDEX bookings_unpaid_idx ON bookings (created_at) WHERE status = 'awaiting-payment';
