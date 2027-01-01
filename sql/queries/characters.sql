-- name: CreateCharacter :one

INSERT INTO characters (name, class, user_id, stat_points_available, talent_points_available)
values ($1, $2, $3, sqlc.arg(stat_points_available)::int, sqlc.arg(talent_points_available)::int)
returning *;

-- name: GetCharacterByID :one

select * from characters where id = $1;

-- name: GetCharacterByUserID :many

select * from characters where user_id = $1;

-- name: UpdateCharacter :one

UPDATE characters
SET name = $1,
    race = $2,
    class = $3,
    level = $4,
    strength = $5,
    dexterity = $6,
    fortitude = $7,
    willpower = $8,
    alacrity = $9,
    wisdom = $10,
    current_hp = $11,
    max_hp = $12,
    current_wp = $13,
    max_wp = $14,
    driving_fate = $15,
    binding_fate = $16,
    talents_invested = $17,
    talent_points_available = $18,
    inventory = $19,
    updated_at = NOW(),
    max_ap = $20,
    overcap_ap = $21,
    action_points = $22,
    equipped_slots = $23,
    stat_points_available = $24

WHERE id = $25
RETURNING *;

-- name: DeleteCharacter :exec

delete from characters where id = $1 and user_id = $2;

-- name: UpdateCharacterHP :exec
UPDATE characters SET current_hp = $2 WHERE id = $1;

-- name: UpdateCharacterWP :exec  
UPDATE characters SET current_wp = $2 WHERE id = $1;

-- name: ValidateCharacterOwnership :one
SELECT id FROM characters WHERE id = $1 AND user_id = $2;

-- name: UpdateCharacterXP :one
UPDATE characters
SET experience = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateCharacterLevel :one
UPDATE characters
SET level = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateCharacterInventory :one
UPDATE characters
SET inventory = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateCharacterEquippedSlots :one
UPDATE characters
SET equipped_slots = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING *;
-- name: ApplyXPAward :one
-- XP, level and earned talent and stat points together, so an award is never half saved
UPDATE characters
SET experience = $2,
    level = $3,
    talent_points_available = talent_points_available + sqlc.arg(talent_points_gained)::int,
    stat_points_available = stat_points_available + sqlc.arg(stat_points_gained)::int,
    updated_at = NOW()
WHERE id = $1
RETURNING *;
