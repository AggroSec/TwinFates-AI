package ai

import (
	"strings"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// The DM can only use up an effect it can see: the combat state must list
// player and NPC effects with a stack count and every stack's ID.
func TestGetCombatStateListsEffectStacksWithIDs(t *testing.T) {
	r1, r2 := uuid.New(), uuid.New()
	ward := uuid.New()
	session := game.CombatSession{
		ID: uuid.New(),
		Combatants: []game.Combatant{
			{ID: uuid.New(), Name: "Alphonse", Type: "player", IsAlive: true, StatusEffects: []game.StatusEffect{
				{ID: r1, Effect: "etched_rune", Duration: 10, IsActive: true, Instruction: "adds WIL mod magic damage"},
				{ID: r2, Effect: "etched_rune", Duration: 8, IsActive: true, Instruction: "adds WIL mod magic damage"},
			}},
			{ID: uuid.New(), Name: "Shadow Lurker", Type: "npc", IsAlive: true, StatusEffects: []game.StatusEffect{
				{ID: ward, Effect: "ward", Duration: 3, IsActive: true, Instruction: "reduce next damage"},
				{ID: uuid.New(), Effect: "spirit_shield", Duration: 5, IsActive: true, Value: 6, Instruction: "absorbs damage"},
			}},
			{ID: uuid.New(), Name: "Goblin", Type: "npc", IsAlive: true},
		},
	}
	got := GetCombatState(session)
	for _, want := range []string{
		"Combat ID: " + session.ID.String() + " (pass this as combat_id to every combat tool)",
		"- etched_rune ×2 (duration: 8–10)",
		"ids: " + r1.String() + ", " + r2.String(),
		"- ward ×1 (duration: 3)",
		"ids: " + ward.String(),
		"Status Effects: none",
		"- spirit_shield ×1 (duration: 5, value: 6)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("combat state is missing %q:\n%s", want, got)
		}
	}
}
