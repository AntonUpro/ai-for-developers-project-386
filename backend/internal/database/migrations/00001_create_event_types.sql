-- +goose Up
CREATE TABLE event_types (
    id text PRIMARY KEY,
    name text NOT NULL,
    description text,
    duration_minutes integer NOT NULL,
    CONSTRAINT event_types_id_length CHECK (char_length(id) BETWEEN 1 AND 64),
    CONSTRAINT event_types_id_format CHECK (id ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT event_types_name_normalized CHECK (name = btrim(name)),
    CONSTRAINT event_types_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT event_types_description_normalized CHECK (description IS NULL OR description = btrim(description)),
    CONSTRAINT event_types_description_length CHECK (description IS NULL OR char_length(description) BETWEEN 1 AND 1000),
    CONSTRAINT event_types_duration_range CHECK (duration_minutes BETWEEN 5 AND 480),
    CONSTRAINT event_types_duration_step CHECK (duration_minutes % 5 = 0)
);

-- +goose Down
DROP TABLE event_types;
