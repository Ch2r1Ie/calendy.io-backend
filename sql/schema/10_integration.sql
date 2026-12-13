CREATE TABLE integration_connections (
    user_id          bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         text        NOT NULL CHECK (provider IN ('outlook-calendar', 'apple-calendar', 'zoom', 'microsoft-teams', 'stripe')),
    account_id       text        NOT NULL CHECK (char_length(account_id) BETWEEN 1 AND 255),
    account_name     text        NOT NULL DEFAULT '' CHECK (char_length(account_name) <= 254),
    credentials_enc  bytea       NOT NULL,
    status           text        NOT NULL DEFAULT 'connected' CHECK (status IN ('connected', 'reconnect')),
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (user_id, provider)
);

CREATE TABLE integration_meetings (
    booking_id bigint NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider IN ('zoom', 'microsoft-teams')),
    meeting_id text NOT NULL CHECK (char_length(meeting_id) BETWEEN 1 AND 1024),
    PRIMARY KEY (booking_id, provider)
);

CREATE INDEX integration_meetings_user_id_idx ON integration_meetings (user_id);
