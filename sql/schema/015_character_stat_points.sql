-- +goose Up
-- Stat points a character has earned but not yet spent: 10 at creation, 5 per
-- level. Existing characters start at 0 (their points were already spent).
ALTER TABLE characters ADD COLUMN stat_points_available INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE characters DROP COLUMN stat_points_available;
