CREATE TABLE schedules (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    time_zone  text        NOT NULL CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    is_default boolean     NOT NULL DEFAULT false,
    weekly     jsonb       NOT NULL CHECK (jsonb_typeof(weekly) = 'array' AND jsonb_array_length(weekly) = 7),
    overrides  jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(overrides) = 'array'),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX schedules_user_id_idx ON schedules (user_id);
CREATE UNIQUE INDEX schedules_one_default_per_user ON schedules (user_id) WHERE is_default;

-- A link may use one of the owner's schedules instead of their default. NULL = the default
-- schedule. Added here, not in 04_event_type.sql, because schedules is created after event_types.
ALTER TABLE event_types ADD COLUMN IF NOT EXISTS schedule_id bigint REFERENCES schedules (id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS event_types_schedule_id_idx ON event_types (schedule_id) WHERE schedule_id IS NOT NULL;
