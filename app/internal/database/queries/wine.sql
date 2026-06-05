-- name: CountWines :one
SELECT COUNT(*) FROM wine;

-- name: DeleteAllWines :exec
DELETE FROM wine;

-- name: InsertWine :exec
INSERT INTO wine (id, lwin, name, name_norm, producer, wine_type, color, country,
  region, appellation, appellation_id, grapes, photo_url, first_vintage, last_vintage, pb)
VALUES (@id, @lwin, @name, @name_norm, @producer, @wine_type, @color, @country,
  @region, @appellation, @appellation_id, @grapes, @photo_url, @first_vintage, @last_vintage, @pb);

-- name: GetWinePb :one
SELECT pb FROM wine WHERE id = @id;
