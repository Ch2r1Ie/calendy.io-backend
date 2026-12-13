CREATE TABLE bookings (
    id                 bigserial PRIMARY KEY,
    uid                text        NOT NULL,
    title              text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    event_type_id      bigint      REFERENCES event_types (id) ON DELETE SET NULL,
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
    canceled_at        timestamptz,
    payment_expires_at timestamptz,
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CHECK (end_at > start_at),
    CHECK ((status = 'canceled') = (canceled_at IS NOT NULL))
);

CREATE UNIQUE INDEX bookings_uid_key ON bookings (uid);
CREATE INDEX bookings_event_type_id_idx ON bookings (event_type_id) WHERE event_type_id IS NOT NULL;
CREATE INDEX bookings_start_at_idx ON bookings (start_at);
CREATE INDEX bookings_payment_expires_at_idx ON bookings (payment_expires_at) WHERE status = 'awaiting-payment';

CREATE TABLE booking_hosts (
    booking_id bigint NOT NULL REFERENCES bookings (id) ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (booking_id, user_id)
);

CREATE INDEX booking_hosts_user_id_idx ON booking_hosts (user_id, booking_id);
