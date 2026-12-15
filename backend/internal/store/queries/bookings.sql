-- name: CreateBooking :one
INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, event_type_id, guest_name, guest_email, start_at, end_at;

-- name: GetBooking :one
SELECT
    b.id,
    b.event_type_id,
    b.guest_name,
    b.guest_email,
    b.start_at,
    b.end_at,
    e.name AS event_type_name,
    e.description AS event_type_description,
    e.duration_minutes AS event_type_duration_minutes
FROM bookings b
JOIN event_types e ON e.id = b.event_type_id
WHERE b.id = $1;

-- name: ListBookings :many
SELECT
    b.id,
    b.event_type_id,
    b.guest_name,
    b.guest_email,
    b.start_at,
    b.end_at,
    e.name AS event_type_name,
    e.description AS event_type_description,
    e.duration_minutes AS event_type_duration_minutes
FROM bookings b
JOIN event_types e ON e.id = b.event_type_id
WHERE b.start_at > sqlc.arg(now)
ORDER BY b.start_at;

-- name: ListBookedIntervals :many
SELECT start_at, end_at
FROM bookings
WHERE start_at < sqlc.arg(range_end) AND end_at > sqlc.arg(range_start)
ORDER BY start_at;
