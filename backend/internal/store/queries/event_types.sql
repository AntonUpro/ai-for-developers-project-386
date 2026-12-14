-- name: ListEventTypes :many
SELECT id, name, description, duration_minutes
FROM event_types
ORDER BY name ASC, id ASC;

-- name: GetEventType :one
SELECT id, name, description, duration_minutes
FROM event_types
WHERE id = $1;

-- name: CreateEventType :one
INSERT INTO event_types (id, name, description, duration_minutes)
VALUES ($1, $2, $3, $4)
RETURNING id, name, description, duration_minutes;
