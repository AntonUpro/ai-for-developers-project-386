-- +goose Up
CREATE TABLE bookings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type_id text NOT NULL REFERENCES event_types (id) ON DELETE RESTRICT,
    guest_name text NOT NULL,
    guest_email text NOT NULL,
    start_at timestamptz NOT NULL,
    end_at timestamptz NOT NULL,
    time_range tstzrange GENERATED ALWAYS AS (
        CASE WHEN start_at < end_at THEN tstzrange(start_at, end_at, '[)') END
    ) STORED,
    CONSTRAINT bookings_guest_name_normalized CHECK (guest_name = btrim(guest_name)),
    CONSTRAINT bookings_guest_name_length CHECK (char_length(guest_name) BETWEEN 1 AND 100),
    CONSTRAINT bookings_guest_email_normalized CHECK (guest_email = btrim(guest_email)),
    CONSTRAINT bookings_guest_email_length CHECK (char_length(guest_email) BETWEEN 1 AND 254),
    CONSTRAINT bookings_interval_valid CHECK (start_at < end_at),
    CONSTRAINT bookings_no_overlap EXCLUDE USING gist (time_range WITH &&)
);

CREATE INDEX bookings_start_at_idx ON bookings (start_at);

-- +goose Down
DROP TABLE bookings;
