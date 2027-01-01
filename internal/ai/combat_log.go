package ai

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// The combat log is short lines the server writes about what a tool call
// really did (dice, damage, deaths, turns), shown to the player next to the
// DM's text. Handlers add lines with addLog; ChatWithTools takes them after
// each call with TakeLog and saves them with the tool result.

func (d *Dispatcher) addLog(format string, args ...any) {
	d.log = append(d.log, fmt.Sprintf(format, args...))
}

// TakeLog returns the lines written since the last call, one per line, and
// clears them.
func (d *Dispatcher) TakeLog() string {
	if d == nil || len(d.log) == 0 {
		return ""
	}
	text := strings.Join(d.log, "\n")
	d.log = nil
	return text
}

// uuidInText matches an ID in an error message, with its brackets if any.
var uuidInText = regexp.MustCompile(` ?\(?[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\)?`)

// refusedLogLine is the log line for a tool call the server turned down.
// IDs are left out; they mean nothing to the player.
func refusedLogLine(tool string, err error) string {
	reason := strings.Join(strings.Fields(uuidInText.ReplaceAllString(err.Error(), "")), " ")
	if len(reason) > 200 {
		reason = reason[:200] + "…"
	}
	return fmt.Sprintf("✗ %s refused: %s", tool, reason)
}

// vitals is a combatant's (or, outside combat, a character's) name and
// current numbers, read after a change so the log shows where they ended up.
type vitals struct {
	Name      string
	HP, MaxHP int
	WP, MaxWP int
	AP        int
}

func (d *Dispatcher) vitalsOf(ctx context.Context, id uuid.UUID, combatID *uuid.UUID) (vitals, error) {
	if combatID != nil {
		session, err := game.GetActiveCombatSession(ctx, d.db, *combatID)
		if err != nil {
			return vitals{}, err
		}
		for _, c := range session.Combatants {
			if c.ID == id {
				return vitals{Name: c.Name, HP: c.HP, MaxHP: c.MaxHP, WP: c.WP, MaxWP: c.MaxWP, AP: c.AP}, nil
			}
		}
		return vitals{}, fmt.Errorf("combatant %v is not in combat %v", id, *combatID)
	}
	ch, err := d.db.GetCharacterByID(ctx, id)
	if err != nil {
		return vitals{}, err
	}
	return vitals{Name: ch.Name, HP: int(ch.CurrentHp), MaxHP: int(ch.MaxHp), WP: int(ch.CurrentWp), MaxWP: int(ch.MaxWp)}, nil
}

// nameOf names a combatant for the log, without its ID.
func nameOf(session *game.CombatSession, id uuid.UUID) string {
	if session != nil {
		for _, c := range session.Combatants {
			if c.ID == id {
				return c.Name
			}
		}
	}
	return "someone"
}

// pool is "HP" or "WP" for a damage or heal type.
func pool(kind string) string {
	return strings.ToUpper(strings.TrimSpace(kind))
}

func (v vitals) poolLine(kind string) string {
	if pool(kind) == "WP" {
		return fmt.Sprintf("WP %d/%d", v.WP, v.MaxWP)
	}
	return fmt.Sprintf("HP %d/%d", v.HP, v.MaxHP)
}

func withSource(source string) string {
	if s := strings.TrimSpace(source); s != "" {
		return " (" + s + ")"
	}
	return ""
}

func deathLogLine(o game.DamageOutcome, inCombat bool) string {
	switch {
	case !inCombat:
		return fmt.Sprintf("☠ %s is dead", o.Name)
	case o.IsPlayer:
		return fmt.Sprintf("☠ %s dies (party left: %d)", o.Name, o.PartyAlive)
	default:
		return fmt.Sprintf("☠ %s dies (enemies left: %d)", o.Name, o.EnemiesAlive)
	}
}

// costLine lists what an action spent, e.g. "−2 AP, −1 WP".
func costLine(ap, wp, hp int) string {
	parts := []string{}
	if ap != 0 {
		parts = append(parts, fmt.Sprintf("−%d AP", ap))
	}
	if wp != 0 {
		parts = append(parts, fmt.Sprintf("−%d WP", wp))
	}
	if hp != 0 {
		parts = append(parts, fmt.Sprintf("−%d HP", hp))
	}
	if len(parts) == 0 {
		return "no cost"
	}
	return strings.Join(parts, ", ")
}

func effectDuration(duration int, persists bool, value int) string {
	parts := []string{}
	if persists {
		parts = append(parts, "until removed")
	} else {
		turns := "turns"
		if duration == 1 {
			turns = "turn"
		}
		parts = append(parts, fmt.Sprintf("%d %s", duration, turns))
	}
	if value > 0 {
		parts = append(parts, fmt.Sprintf("value %d", value))
	}
	return strings.Join(parts, ", ")
}

// turnLogLine marks the start of a turn and what wore off.
func turnLogLine(r game.TurnStartReport, round int) string {
	line := fmt.Sprintf("— %s's turn · round %d", r.Name, round)
	if len(r.Expired) > 0 {
		line += " · expired: " + strings.Join(r.Expired, ", ")
	}
	return line + " —"
}

func startCombatLogLine(s game.CombatSession) string {
	names := make([]string, 0, len(s.TurnOrder))
	for _, id := range s.TurnOrder {
		names = append(names, nameOf(&s, id))
	}
	return "⚔ Combat begins · turn order: " + strings.Join(names, ", ")
}

func xpLogLine(name string, amount int, r game.XPAwardResult) string {
	line := fmt.Sprintf("%s %+d XP", name, amount)
	if !r.LeveledUp {
		return line
	}
	line += fmt.Sprintf(" (now level %d)", r.NewLevel)
	if r.MaxHPAfter != r.MaxHPBefore {
		line += fmt.Sprintf(" · Max HP %d→%d", r.MaxHPBefore, r.MaxHPAfter)
	}
	if r.MaxWPAfter != r.MaxWPBefore {
		line += fmt.Sprintf(" · Max WP %d→%d", r.MaxWPBefore, r.MaxWPAfter)
	}
	return line + fmt.Sprintf(" · +%d stat points, +%d talent point%s to spend",
		r.StatPointsAwarded, r.TalentPointsAwarded, plural(r.TalentPointsAwarded))
}

// restLogLine shows what a rest restored, e.g. "Alphonse short rest · HP 20→50/65 · WP 30→45/45".
func restLogLine(before, after database.Character, restType string) string {
	return fmt.Sprintf("%s %s rest · HP %d→%d/%d · WP %d→%d/%d", after.Name, strings.TrimSpace(restType),
		before.CurrentHp, after.CurrentHp, after.MaxHp, before.CurrentWp, after.CurrentWp, after.MaxWp)
}
