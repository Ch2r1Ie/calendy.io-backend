CREATE TABLE users (
    id           bigserial PRIMARY KEY,
    email        text        NOT NULL,
    name         text        NOT NULL DEFAULT '' CHECK (char_length(name) <= 100),
    picture      text        NOT NULL DEFAULT '' CHECK (char_length(picture) <= 2048),
    handle       text        NOT NULL
                             CHECK (char_length(handle) BETWEEN 3 AND 40 AND handle ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'),
    headline     text        NOT NULL DEFAULT '' CHECK (char_length(headline) <= 100),
    bio          text        NOT NULL DEFAULT '' CHECK (char_length(bio) <= 500),
    location     text        NOT NULL DEFAULT '' CHECK (char_length(location) <= 100),
    website      text        NOT NULL DEFAULT '' CHECK (char_length(website) <= 200),
    socials      jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(socials) = 'array' AND jsonb_array_length(socials) <= 8),
    time_zone    text        NOT NULL DEFAULT 'UTC' CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    time_format  text        NOT NULL DEFAULT '12h' CHECK (time_format IN ('12h', '24h')),
    week_start   text        NOT NULL DEFAULT 'sunday' CHECK (week_start IN ('sunday', 'monday')),
    onboarded    boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);

CREATE UNIQUE INDEX users_email_key ON users (lower(email));
CREATE UNIQUE INDEX users_handle_key ON users (lower(handle));
