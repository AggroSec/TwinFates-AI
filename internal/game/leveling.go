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
	LevelUpInstructions string `json:"level_up_instructions,omitempty"`
}

const (
	StatPointsPerLevel   = 5
	TalentPointsPerLevel = 1
	LevelUpInstructions  = `Character has gained %d level(s) and is now level %d. Take the following steps in order:
1. Call get_skills to retrieve the full skill tree and present available skills to the player organized by branch.
2. The character earned %d talent point(s) and now has %d unspent (talent_points_available, already saved). Wait for the player to choose how to invest them. Call update_character with the updated talents_invested array and talent_points_available reduced by the points they invested.
3. Inform the player they have %d stat points to distribute across: Strength, Dexterity, Fortitude, Willpower, Alacrity, Wisdom. Use the BASE stats from the character sheet as the starting point — never the effective/with-equipment stats.
4. Wait for the player to allocate their stat points. Call update_character with the new BASE stat totals (old base value + points the player assigned to that stat). Do NOT include any equipment bonuses in the values you send — the system applies those automatically on top of whatever base value you set, so including them will double-count the bonus.
5. Confirm level up is complete by presenting the full character sheet to the player and continue the story.`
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
// TalentPointsPerLevel talent points, stored on the character, and
// StatPointsPerLevel stat points for the DM to have the player allocate.
func AwardXP(ctx context.Context, db *database.Queries, characterID uuid.UUID, amount int) (XPAwardResult, error) {
	character, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return XPAwardResult{}, err
	}

	newXP := int(character.Experience) + amount
	oldLevel := int(character.Level)
	newLevel := LevelForXP(oldLevel, newXP)
	gained := newLevel - oldLevel

	if _, err := db.ApplyXPAward(ctx, database.ApplyXPAwardParams{
		ID:                 characterID,
		Experience:         int32(newXP),
		Level:              int32(newLevel),
		TalentPointsGained: int32(gained * TalentPointsPerLevel),
	}); err != nil {
		return XPAwardResult{}, err
	}

	if gained == 0 {
		return XPAwardResult{NewXP: newXP}, nil
	}
	talents, stats := gained*TalentPointsPerLevel, gained*StatPointsPerLevel
	return XPAwardResult{
		NewXP:               newXP,
		LeveledUp:           true,
		LevelsGained:        gained,
		NewLevel:            newLevel,
		TalentPointsAwarded: talents,
		StatPointsAwarded:   stats,
		LevelUpInstructions: fmt.Sprintf(LevelUpInstructions, gained, newLevel, talents, int(character.TalentPointsAvailable)+talents, stats),
	}, nil
}
