-- +goose Up
-- a number an effect carries, such as the points left on a Spirit Shield
ALTER TABLE status_effects
    ADD COLUMN value INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE status_effects
    DROP COLUMN value;
