-- name: CreateUser :exec
INSERT INTO user (id, name, email, password_hash, is_admin, created_at)
VALUES (@id, @name, @email, @password_hash, @is_admin, @created_at);

-- name: GetUser :one
SELECT * FROM user WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM user WHERE email = @email;

-- name: ListUsers :many
SELECT * FROM user ORDER BY created_at;

-- name: CountUsers :one
SELECT COUNT(*) FROM user;

-- name: CountAdmins :one
SELECT COUNT(*) FROM user WHERE is_admin = 1;

-- name: UpdatePassword :execrows
UPDATE user SET password_hash = @password_hash WHERE id = @id;

-- name: DeleteUser :execrows
DELETE FROM user WHERE id = @id;

-- name: CreateSession :exec
INSERT INTO session (token, user_id, created_at, expires_at)
VALUES (@token, @user_id, @created_at, @expires_at);

-- name: GetSession :one
SELECT * FROM session WHERE token = @token;

-- name: DeleteSession :exec
DELETE FROM session WHERE token = @token;

-- name: DeleteUserSessions :exec
DELETE FROM session WHERE user_id = @user_id;

-- name: PurgeExpiredSessions :exec
DELETE FROM session WHERE expires_at <= @now;
