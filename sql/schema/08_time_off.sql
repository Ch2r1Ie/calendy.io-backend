CREATE TABLE time_off (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    start_date date        NOT NULL,
    end_date   date        NOT NULL,
    time_zone  text        NOT NULL CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    reason     text        NOT NULL CHECK (reason IN ('vacation', 'travel', 'sick', 'public-holiday', 'other')),
    note       text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CHECK (end_date >= start_date AND end_date - start_date < 366)
);

CREATE INDEX time_off_user_dates_idx ON time_off (user_id, end_date, start_date);

CREATE TABLE time_off_holidays (
    id           bigserial PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    country      text        NOT NULL CHECK (country ~ '^[A-Z]{2}$'),
    holiday_date date        NOT NULL,
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    time_zone    text        NOT NULL CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    created_at   timestamptz NOT NULL,
    UNIQUE (user_id, country, holiday_date, name)
);

CREATE INDEX time_off_holidays_user_date_idx ON time_off_holidays (user_id, holiday_date);

CREATE TABLE time_off_settings (
    user_id         bigint      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    holiday_country text        NOT NULL CHECK (holiday_country ~ '^[A-Z]{2}$'),
    updated_at      timestamptz NOT NULL
);
