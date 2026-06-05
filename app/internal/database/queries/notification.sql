-- Agents de notification (scopes par user_id) + ledger anti-doublon.

-- name: CreateNotificationAgent :exec
INSERT INTO notification_agent (id, user_id, name, kind, url, enabled, triggers, created_at)
VALUES (@id, @user_id, @name, @kind, @url, @enabled, @triggers, @created_at);

-- name: GetNotificationAgent :one
SELECT * FROM notification_agent WHERE id = @id;

-- name: ListNotificationAgentsByUser :many
SELECT * FROM notification_agent WHERE user_id = @user_id ORDER BY created_at;

-- name: ListEnabledNotificationAgents :many
SELECT * FROM notification_agent WHERE enabled = 1 ORDER BY user_id;

-- name: UpdateNotificationAgent :execrows
UPDATE notification_agent
SET name = @name, kind = @kind, url = @url, enabled = @enabled, triggers = @triggers
WHERE id = @id;

-- name: DeleteNotificationAgent :execrows
DELETE FROM notification_agent WHERE id = @id;

-- name: InsertNotified :exec
INSERT OR IGNORE INTO notified (user_id, bottle_id, status, notified_at)
VALUES (@user_id, @bottle_id, @status, @notified_at);

-- name: NotifiedExists :one
SELECT COUNT(*) FROM notified
WHERE user_id = @user_id AND bottle_id = @bottle_id AND status = @status;
