-- name: InsertBottle :exec
INSERT INTO cellar_bottle (id, wine_id, display_name, producer, wine_type, color, region,
  appellation, grapes, photo_url, vintage, format, quantity, cave_id, placed, row, col,
  override_from, override_to, override_note, added_at, added_by_user_id)
VALUES (@id, @wine_id, @display_name, @producer, @wine_type, @color, @region,
  @appellation, @grapes, @photo_url, @vintage, @format, @quantity, @cave_id, @placed, @row, @col,
  @override_from, @override_to, @override_note, @added_at, @added_by_user_id);

-- name: GetBottle :one
SELECT * FROM cellar_bottle WHERE id = @id;

-- name: ListBottles :many
SELECT * FROM cellar_bottle
WHERE (@cave_id = '' OR cave_id = @cave_id)
  AND (@wine_type = 0 OR wine_type = @wine_type)
  AND (@region = '' OR region = @region)
ORDER BY added_at DESC;

-- name: ListBottlesByCave :many
SELECT * FROM cellar_bottle WHERE cave_id = @cave_id;

-- name: UpdateBottle :execrows
UPDATE cellar_bottle SET vintage = @vintage, format = @format, quantity = @quantity,
  override_from = @override_from, override_to = @override_to, override_note = @override_note
WHERE id = @id;

-- name: PlaceBottle :execrows
UPDATE cellar_bottle SET cave_id = @cave_id, placed = 1, row = @row, col = @col WHERE id = @id;

-- name: UnplaceBottle :execrows
UPDATE cellar_bottle SET placed = 0 WHERE id = @id AND cave_id = @cave_id;

-- name: DecrementBottle :exec
UPDATE cellar_bottle SET quantity = quantity - @count WHERE id = @id;

-- name: SetBottlePhoto :execrows
UPDATE cellar_bottle SET scan_photo_ext = @scan_photo_ext WHERE id = @id;

-- Renvoie au sac les bouteilles dune cave supprimee (jamais perdues) : non
-- placees et detachees de la cave.
-- name: DetachCaveBottles :exec
UPDATE cellar_bottle SET placed = 0, cave_id = '' WHERE cave_id = @cave_id;

-- name: DeleteBottle :execrows
DELETE FROM cellar_bottle WHERE id = @id;
