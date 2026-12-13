CREATE TABLE calendar_connections (
    id                bigserial PRIMARY KEY,
    user_id           bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider          text        NOT NULL CHECK (provider IN ('google', 'outlook', 'apple')),
    account_subject   text        NOT NULL CHECK (char_length(account_subject) BETWEEN 1 AND 255),
    account_email     text        NOT NULL CHECK (char_length(account_email) BETWEEN 1 AND 254),
    refresh_token_enc bytea       NOT NULL,
    status            text        NOT NULL CHECK (status IN ('ok', 'reconnect')),
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL,
    UNIQUE (user_id, provider)
);

CREATE INDEX calendar_connections_account_idx ON calendar_connections (provider, account_subject);

CREATE TABLE connected_calendars (
    connection_id   bigint  NOT NULL REFERENCES calendar_connections (id) ON DELETE CASCADE,
    calendar_id     text    NOT NULL CHECK (char_length(calendar_id) BETWEEN 1 AND 1024),
    name            text    NOT NULL CHECK (char_length(name) <= 255),
    color           text    NOT NULL CHECK (char_length(color) <= 32),
    is_primary      boolean NOT NULL DEFAULT false,
    writable        boolean NOT NULL DEFAULT false,
    check_conflicts boolean NOT NULL DEFAULT false,
    is_destination  boolean NOT NULL DEFAULT false,
    position        integer NOT NULL,
    PRIMARY KEY (connection_id, calendar_id),
    CHECK (NOT is_destination OR writable)
);

CREATE UNIQUE INDEX connected_calendars_destination_key ON connected_calendars (connection_id) WHERE is_destination;

CREATE TABLE booking_calendar_events (
    booking_id  bigint      NOT NULL REFERENCES bookings (id) ON DELETE CASCADE,
    user_id     bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider    text        NOT NULL CHECK (provider IN ('google', 'outlook', 'apple')),
    calendar_id text        NOT NULL CHECK (char_length(calendar_id) BETWEEN 1 AND 1024),
    event_id    text        NOT NULL CHECK (char_length(event_id) BETWEEN 1 AND 1024),
    created_at  timestamptz NOT NULL,
    PRIMARY KEY (booking_id, user_id, provider)
);

CREATE INDEX booking_calendar_events_user_id_idx ON booking_calendar_events (user_id, provider);
