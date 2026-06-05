-- name: InsertCave :exec
INSERT INTO cave (id, name, rows, columns, created_at, updated_at)
VALUES (@id, @name, @rows, @columns, @created_at, @updated_at);

-- name: GetCave :one
SELECT * FROM cave WHERE id = @id;

-- name: ListCaves :many
SELECT * FROM cave ORDER BY name;

-- name: UpdateCave :execrows
UPDATE cave SET name = @name, rows = @rows, columns = @columns, updated_at = @updated_at WHERE id = @id;

-- name: DeleteCave :execrows
DELETE FROM cave WHERE id = @id;
