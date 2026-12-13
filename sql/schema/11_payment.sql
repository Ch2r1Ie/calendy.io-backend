CREATE TABLE payments (
    id                  bigserial PRIMARY KEY,
    booking_id          bigint      NOT NULL REFERENCES bookings (id) ON DELETE CASCADE,
    user_id             bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    stripe_account_id   text        NOT NULL CHECK (char_length(stripe_account_id) BETWEEN 1 AND 255),
    checkout_session_id text        NOT NULL CHECK (char_length(checkout_session_id) BETWEEN 1 AND 255),
    checkout_url        text        NOT NULL CHECK (char_length(checkout_url) BETWEEN 1 AND 2048),
    payment_intent_id   text        NOT NULL DEFAULT '' CHECK (char_length(payment_intent_id) <= 255),
    amount_cents        integer     NOT NULL CHECK (amount_cents > 0),
    currency            text        NOT NULL CHECK (currency ~ '^[a-z]{3}$'),
    status              text        NOT NULL CHECK (status IN ('pending', 'paid', 'refunded', 'expired')),
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL
);

CREATE UNIQUE INDEX payments_booking_id_key ON payments (booking_id);
CREATE UNIQUE INDEX payments_checkout_session_id_key ON payments (checkout_session_id);
CREATE INDEX payments_user_id_idx ON payments (user_id);
