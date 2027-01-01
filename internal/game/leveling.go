package game

import (
	"context"
	"fmt"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

type XPAwardResult struct {
	NewXP               int    `json:"new_xp"`
	LeveledUp           bool   `json:"leveled_up"`
	LevelsGained        int    `json:"levels_gained,omitempty"`
	NewLevel            int    `json:"new_level,omitempty"`
	TalentPointsAwarded int    `json:"talent_points_awarded,omitempty"`
	StatPointsAwarded   int    `json:"stat_points_awarded,omitempty"`
	MaxHPBefore         int    `json:"max_hp_before,omitempty"`
	MaxHPAfter          int    `json:"max_hp_after,omitempty"`
	MaxWPBefore         int    `json:"max_wp_before,omitempty"`
	MaxWPAfter          int    `json:"max_wp_after,omitempty"`
	LevelUpInstructions string `json:"level_up_instructions,omitempty"`
}

const (
	StatPointsPerLevel   = 5
	TalentPointsPerLevel = 1
	LevelUpInstructions  = `Character has gained %d level(s) and is now level %d. Max HP and WP have already risen with the new level, and current HP and WP rose by the same amount. Take the following steps in order:
1. Call get_skills to retrieve the full skill tree and present available skills to the player organized by branch.
2. The character earned %d talent point(s) and now has %d unspent (already saved). Wait for the player to choose where to invest them, then call invest_talent_points with the branch and the number of points. The server checks the points and tells you which skills unlocked.
3. The character earned %d stat points and now has %d unspent (already saved). Tell the player and wait for them to choose how to split them across: Strength, Dexterity, Fortitude, Willpower, Alacrity, Wisdom.
4. Call allocate_stat_points with the points to ADD to each stat (e.g. strength: 3, fortitude: 2), never the new totals. The server checks the total, adds them to the base stats and updates HP and WP.
5. The player may keep unspent points for later; they stay saved. Confirm the level-up by presenting the character sheet, then continue the story.`
)

// NextLevelXP is the total experience a character needs to reach the level
// after `level` (XP is cumulative and isn't reset on level-up).
func NextLevelXP(level int) int {
	return 100 * level * (level + 1) / 2
}

// LevelForXP returns the level a character at `level` reaches with `xp` total
// experience: as many levels as the thresholds it has passed, never fewer
// than it already has (a negative award lowers XP but never a level).
func LevelForXP(level, xp int) int {
	for xp >= NextLevelXP(level) {
		level++
	}
	return level
}

// AwardXP adds experience and every level it earns. Each level gained grants
// TalentPointsPerLevel talent points and StatPointsPerLevel stat points,
// both stored on the character for the player to spend, and raises max HP
// and WP (current with them).
func AwardXP(ctx context.Context, db *database.Queries, characterID uuid.UUID, amount int) (XPAwardResult, error) {
	character, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return XPAwardResult{}, err
	}

	newXP := int(character.Experience) + amount
	oldLevel := int(character.Level)
	newLevel := LevelForXP(oldLevel, newXP)
	gained := newLevel - oldLevel

	updated, err := db.ApplyXPAward(ctx, database.ApplyXPAwardParams{
		ID:                 characterID,
		Experience:         int32(newXP),
		Level:              int32(newLevel),
		TalentPointsGained: int32(gained * TalentPointsPerLevel),
		StatPointsGained:   int32(gained * StatPointsPerLevel),
	})
	if err != nil {
		return XPAwardResult{}, err
	}

	if gained == 0 {
		return XPAwardResult{NewXP: newXP}, nil
	}
	// HP and WP scale with level: raise them now, current with max
	if err := SyncPools(&updated); err != nil {
		return XPAwardResult{}, err
	}
	if err := SaveCharacter(ctx, db, updated); err != nil {
		return XPAwardResult{}, err
	}
	talents, stats := gained*TalentPointsPerLevel, gained*StatPointsPerLevel
	return XPAwardResult{
		NewXP:               newXP,
		LeveledUp:           true,
		LevelsGained:        gained,
		NewLevel:            newLevel,
		TalentPointsAwarded: talents,
		StatPointsAwarded:   stats,
		MaxHPBefore:         int(character.MaxHp),
		MaxHPAfter:          int(updated.MaxHp),
		MaxWPBefore:         int(character.MaxWp),
		MaxWPAfter:          int(updated.MaxWp),
		LevelUpInstructions: fmt.Sprintf(LevelUpInstructions, gained, newLevel,
			talents, int(updated.TalentPointsAvailable), stats, int(updated.StatPointsAvailable)),
	}, nil
}
