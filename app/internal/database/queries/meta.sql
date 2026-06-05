-- name: GetMeta :one
SELECT value FROM meta WHERE key = @key;

-- name: SetMeta :exec
INSERT INTO meta (key, value) VALUES (@key, @value)
ON CONFLICT(key) DO UPDATE SET value = excluded.value;
