-- +goose Up
-- One-time cleanup: characters created before PR 24 defaulted to 100 HP and
-- WP, above their derived max. Current HP and WP are kept within max.
UPDATE characters SET current_hp = max_hp WHERE current_hp > max_hp;
UPDATE characters SET current_wp = max_wp WHERE current_wp > max_wp;

-- +goose Down
-- Nothing to undo: the old values were out of range.
SELECT 1;
