-- +goose Up
-- the combat log line the server wrote for a tool call (dice, damage, turns)
ALTER TABLE messages
    ADD COLUMN log_text TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE messages
    DROP COLUMN log_text;
