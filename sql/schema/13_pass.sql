-- Packages (N sessions) a host sells, and the passes guests buy.
-- A pass pays for sessions with credits instead of money. Credits are not stored: what is left is the pass's
-- credits minus the bookings that carry its pass_id and are not canceled, so a cancel gives the credit back and
-- nothing can drift.
CREATE TABLE offers (
    id             bigserial PRIMARY KEY,
    user_id        bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description    text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    -- Sessions in the package.
    credits        integer     NOT NULL CHECK (credits BETWEEN 1 AND 1000),
    -- One-off price.
    price_cents    integer     NOT NULL CHECK (price_cents BETWEEN 1 AND 99999999),
    currency       text        NOT NULL CHECK (currency ~ '^[a-z]{3}$'),
    -- Days the credits last after purchase; 0 = never expire.
    valid_days     integer     NOT NULL DEFAULT 0 CHECK (valid_days BETWEEN 0 AND 3650),
    -- Links the credits work on (event_types ids); [] = every link of the host.
    event_type_ids jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(event_type_ids) = 'array'),
    active         boolean     NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);

CREATE INDEX offers_user_id_idx ON offers (user_id);

CREATE TABLE passes (
    id                     bigserial PRIMARY KEY,
    user_id                bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    offer_id               bigint,
    -- Frozen from the offer when bought, so editing or deleting the offer never changes a pass.
    offer_name             text        NOT NULL CHECK (char_length(offer_name) BETWEEN 1 AND 100),
    credits                integer     NOT NULL CHECK (credits BETWEEN 1 AND 1000),
    price_cents            integer     NOT NULL CHECK (price_cents > 0),
    currency               text        NOT NULL CHECK (currency ~ '^[a-z]{3}$'),
    -- Days the credits last once the pass is paid; 0 = never expire.
    valid_days             integer     NOT NULL DEFAULT 0 CHECK (valid_days BETWEEN 0 AND 3650),
    event_type_ids         jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(event_type_ids) = 'array'),
    -- The secret the guest enters when booking; the pass belongs to holder_email.
    code                   text        NOT NULL CHECK (code ~ '^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{12}$'),
    holder_name            text        NOT NULL CHECK (char_length(holder_name) BETWEEN 1 AND 100),
    holder_email           text        NOT NULL CHECK (char_length(holder_email) BETWEEN 3 AND 254),
    -- pending: checkout open. active: usable. expired: checkout never completed.
    status                 text        NOT NULL CHECK (status IN ('pending', 'active', 'expired')),
    -- When the credits run out of time (null = never).
    expires_at             timestamptz,
    stripe_account_id      text        NOT NULL CHECK (char_length(stripe_account_id) BETWEEN 1 AND 255),
    checkout_session_id    text        NOT NULL CHECK (char_length(checkout_session_id) BETWEEN 1 AND 255),
    checkout_url           text        NOT NULL CHECK (char_length(checkout_url) BETWEEN 1 AND 2048),
    created_at             timestamptz NOT NULL,
    updated_at             timestamptz NOT NULL
);

CREATE UNIQUE INDEX passes_code_key ON passes (code);
CREATE UNIQUE INDEX passes_checkout_session_id_key ON passes (checkout_session_id);
CREATE INDEX passes_user_id_idx ON passes (user_id, created_at DESC);

-- Money received for a pass: one row, the purchase. Amount is what Stripe charged, 0 for a fully discounted checkout.
CREATE TABLE pass_payments (
    id                bigserial PRIMARY KEY,
    pass_id           bigint      NOT NULL REFERENCES passes (id) ON DELETE CASCADE,
    payment_intent_id text        NOT NULL DEFAULT '' CHECK (char_length(payment_intent_id) <= 255),
    amount_cents      integer     NOT NULL CHECK (amount_cents >= 0),
    currency          text        NOT NULL CHECK (currency ~ '^[a-z]{3}$'),
    created_at        timestamptz NOT NULL
);

CREATE UNIQUE INDEX pass_payments_pass_id_key ON pass_payments (pass_id);

-- Exception to "a change to a table goes in that table's file": this column references passes, which has to exist first.
ALTER TABLE bookings ADD COLUMN pass_id bigint REFERENCES passes (id) ON DELETE SET NULL;

CREATE INDEX bookings_pass_id_idx ON bookings (pass_id) WHERE pass_id IS NOT NULL;
