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

// Modifiers in the combat state include gear: Alphonse's talisman (+1 WIL)
// takes WIL 14 to 15, so his runes add +3, not +2. Base stats are listed for
// level-ups; an NPC with no gear gets a single stats line.
func TestGetCombatStateUsesGearInModifiers(t *testing.T) {
	alphonse := game.Combatant{
		ID: uuid.New(), Name: "Alphonse", Type: "player", IsAlive: true,
		Strength: 20, Dexterity: 14, Fortitude: 11, Willpower: 14, Alacrity: 12, Wisdom: 14,
		Inventory: []game.Item{
			{ID: "blade", Type: "weapon", Strength: 1},
			{ID: "talisman", Type: "accessory", Willpower: 1},
			{ID: "spare", Type: "accessory", Wisdom: 5}, // carried, not equipped
		},
		EquippedSlots: game.EquippedSlots{Weapon: "blade", Accessory1: "talisman"},
	}
	lurker := game.Combatant{ID: uuid.New(), Name: "Shadow Lurker", Type: "npc", IsAlive: true,
		Strength: 10, Dexterity: 12, Fortitude: 10, Willpower: 10, Alacrity: 10, Wisdom: 10}
	got := GetCombatState(game.CombatSession{ID: uuid.New(), Combatants: []game.Combatant{alphonse, lurker}})
	for _, want := range []string{
		"Base stats (for level-ups only, never for combat math) — STR: 20 | DEX: 14 | FOR: 11 | WIL: 14 | ALC: 12 | WIS: 14",
		"Effective stats (gear included) — STR: 21 | DEX: 14 | FOR: 11 | WIL: 15 | ALC: 12 | WIS: 14",
		"STR: +4 | DEX: +2 | FOR: +2 | WIL: +3 | ALC: +2 | WIS: +2",
		"  Stats — STR: 10 | DEX: 12 | FOR: 10 | WIL: 10 | ALC: 10 | WIS: 10",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("combat state is missing %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "Base stats") != 1 {
		t.Errorf("only the geared combatant should list base stats:\n%s", got)
	}
}
