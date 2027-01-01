package ai

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

func TestTakeLog(t *testing.T) {
	d := &Dispatcher{}
	if d.TakeLog() != "" {
		t.Fatal("new dispatcher should have no log")
	}
	d.addLog("🎲 %dd%d: %v = %d", 1, 20, []int{13}, 13)
	d.addLog("☠ %s dies", "Lurker")
	if got := d.TakeLog(); got != "🎲 1d20: [13] = 13\n☠ Lurker dies" {
		t.Errorf("TakeLog() = %q", got)
	}
	if got := d.TakeLog(); got != "" {
		t.Errorf("TakeLog should clear the lines, got %q", got)
	}
	var nilD *Dispatcher
	if nilD.TakeLog() != "" {
		t.Error("nil dispatcher should give no log")
	}
}

func TestRefusedLogLine(t *testing.T) {
	got := refusedLogLine("apply_damage", errors.New("apply_damage rejected, nothing was applied:\n Lurker is already dead"))
	if got != "✗ apply_damage refused: apply_damage rejected, nothing was applied: Lurker is already dead" {
		t.Errorf("got %q", got)
	}
	id := uuid.New()
	got = refusedLogLine("apply_damage", fmt.Errorf("Training Dummy (%v) has no active Mark; entity %v is not here", id, id))
	if got != "✗ apply_damage refused: Training Dummy has no active Mark; entity is not here" {
		t.Errorf("IDs should be left out, got %q", got)
	}
	long := refusedLogLine("x", errors.New(strings.Repeat("a", 300)))
	if !strings.HasSuffix(long, "…") || len(long) > 230 {
		t.Errorf("long reasons should be cut short, got %d bytes", len(long))
	}
}

func TestLogLineFormats(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	session := game.CombatSession{
		TurnOrder:  []uuid.UUID{a, b},
		Combatants: []game.Combatant{{ID: a, Name: "Alphonse"}, {ID: b, Name: "Shadow Lurker"}},
	}
	cases := []struct{ got, want string }{
		{costLine(2, 1, 0), "−2 AP, −1 WP"},
		{costLine(0, 0, 3), "−3 HP"},
		{costLine(0, 0, 0), "no cost"},
		{effectDuration(1, false, 0), "1 turn"},
		{effectDuration(4, false, 5), "4 turns, value 5"},
		{effectDuration(0, true, 0), "until removed"},
		{turnLogLine(game.TurnStartReport{Name: "Twisted Priest"}, 3), "— Twisted Priest's turn · round 3 —"},
		{turnLogLine(game.TurnStartReport{Name: "Alphonse", Expired: []string{"Burning", "Chilled"}}, 2), "— Alphonse's turn · round 2 · expired: Burning, Chilled —"},
		{startCombatLogLine(session), "⚔ Combat begins · turn order: Alphonse, Shadow Lurker"},
		{xpLogLine("Alphonse", 150, game.XPAwardResult{LeveledUp: true, NewLevel: 3, StatPointsAwarded: 5, TalentPointsAwarded: 1,
			MaxHPBefore: 62, MaxHPAfter: 68, MaxWPBefore: 45, MaxWPAfter: 50}),
			"Alphonse +150 XP (now level 3) · Max HP 62→68 · Max WP 45→50 · +5 stat points, +1 talent point to spend"},
		{allocationLogLine(game.StatChangeResult{
			Before:  database.Character{MaxHp: 65, CurrentHp: 40, MaxWp: 45, CurrentWp: 45},
			After:   database.Character{Name: "Alphonse", MaxHp: 68, CurrentHp: 43, MaxWp: 45, CurrentWp: 45},
			Changes: []game.StatChange{{Label: "STR", Before: 15, After: 18}, {Label: "FOR", Before: 12, After: 14}},
		}, 5), "Alphonse spends 5 stat points · STR 15→18 · FOR 12→14 · Max HP 65→68 (HP 40→43) · stat points left: 0"},
		{storyChangeLogLine(game.StatChangeResult{
			Before:  database.Character{MaxWp: 45, CurrentWp: 30},
			After:   database.Character{Name: "Alphonse", MaxWp: 41, CurrentWp: 26},
			Changes: []game.StatChange{{Label: "WIS", Before: 12, After: 10}},
		}, " Hexed by the Marsh Witch "), "Alphonse — Hexed by the Marsh Witch · WIS 12→10 · Max WP 45→41 (WP 30→26)"},
		{talentLogLine(game.TalentResult{Character: database.Character{Name: "Alphonse"}, Branch: "lightning", Points: 3, Unlocked: []string{"Storm Step"}}, 1),
			"Alphonse +1 talent point in lightning (now 3) · unlocks: Storm Step · talent points left: 0"},
		{identityLogLine(game.StatChangeResult{
			After:   database.Character{Name: "Kael", DrivingFate: "Marked by War"},
			Changes: []game.StatChange{{Label: "STR", Before: 10, After: 14}, {Label: "FOR", Before: 10, After: 14}},
		}), "Kael driving fate Marked by War · STR 10→14 · FOR 10→14"},
		{identityLogLine(game.StatChangeResult{After: database.Character{Name: "Kael", Race: "Elf"}}), ""},
		{gearLogLine(game.StatChangeResult{Before: database.Character{MaxHp: 60}, After: database.Character{Name: "Kael", MaxHp: 60}}), ""},
		{xpLogLine("Alphonse", -20, game.XPAwardResult{}), "Alphonse -20 XP"},
		{deathLogLine(game.DamageOutcome{Name: "Shadow Lurker", EnemiesAlive: 1}, true), "☠ Shadow Lurker dies (enemies left: 1)"},
		{deathLogLine(game.DamageOutcome{Name: "Alphonse", IsPlayer: true}, true), "☠ Alphonse dies (party left: 0)"},
		{deathLogLine(game.DamageOutcome{Name: "Alphonse", IsPlayer: true}, false), "☠ Alphonse is dead"},
		{vitals{HP: 1, MaxHP: 20, WP: 4, MaxWP: 10}.poolLine("hp"), "HP 1/20"},
		{vitals{HP: 1, MaxHP: 20, WP: 4, MaxWP: 10}.poolLine("WP"), "WP 4/10"},
		{withSource(" Volt Strike "), " (Volt Strike)"},
		{withSource(""), ""},
		{restLogLine(database.Character{CurrentHp: 20, CurrentWp: 30}, database.Character{Name: "Alphonse", CurrentHp: 50, MaxHp: 65, CurrentWp: 45, MaxWp: 45}, "short"),
			"Alphonse short rest · HP 20→50/65 · WP 30→45/45"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
