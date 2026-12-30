package game

import (
	"context"
	"fmt"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

// Player effects live in the status_effects table; NPC effects live inside the
// combat session. These helpers hide that split so a status effect can be
// counted, listed and used up by name whoever carries it.

// NormalizeEffectName lets "Etched Rune", "etched-rune" and "etched_rune" match.
func NormalizeEffectName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.NewReplacer(" ", "_", "-", "_").Replace(n)
	return n
}

func effectsFromRows(rows []database.StatusEffect) []StatusEffect {
	effects := []StatusEffect{}
	for _, r := range rows {
		effects = append(effects, StatusEffect{
			ID:          r.ID,
			Effect:      r.Effect,
			Duration:    int(r.Duration),
			Persists:    r.Persists,
			IsActive:    r.IsActive,
			Instruction: r.Instruction,
			Value:       int(r.Value),
		})
	}
	return effects
}

func npcIndex(session *CombatSession, id uuid.UUID) int {
	if session == nil {
		return -1
	}
	for i, c := range session.Combatants {
		if c.ID == id && c.Type == "npc" {
			return i
		}
	}
	return -1
}

// ActiveEffects returns a combatant's active status effects: from the session
// for an NPC in it, otherwise from the status_effects table.
func ActiveEffects(ctx context.Context, db *database.Queries, session *CombatSession, id uuid.UUID) ([]StatusEffect, error) {
	if i := npcIndex(session, id); i >= 0 {
		active := []StatusEffect{}
		for _, se := range session.Combatants[i].StatusEffects {
			if se.IsActive {
				active = append(active, se)
			}
		}
		return active, nil
	}
	rows, err := db.GetStatusEffectsByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return effectsFromRows(rows), nil
}

// AttachPlayerEffects copies player combatants' effects from the status_effects
// table into the session so the DM sees them in the combat state. For display
// only: the table stays the source of truth, so don't save this session.
func AttachPlayerEffects(ctx context.Context, db *database.Queries, session *CombatSession) error {
	for i, c := range session.Combatants {
		if c.Type != "player" {
			continue
		}
		rows, err := db.GetStatusEffectsByID(ctx, c.ID)
		if err != nil {
			return err
		}
		session.Combatants[i].StatusEffects = effectsFromRows(rows)
	}
	return nil
}

// EffectGroup is every active stack of one effect on one combatant.
type EffectGroup struct {
	Effect string
	Stacks []StatusEffect
}

// GroupEffects groups stacks by effect name, in the order each first appears.
func GroupEffects(effects []StatusEffect) []EffectGroup {
	var groups []EffectGroup
	index := map[string]int{}
	for _, se := range effects {
		key := NormalizeEffectName(se.Effect)
		if i, ok := index[key]; ok {
			groups[i].Stacks = append(groups[i].Stacks, se)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, EffectGroup{Effect: se.Effect, Stacks: []StatusEffect{se}})
	}
	return groups
}

// CountEffect returns how many stacks of the named effect are in the list.
func CountEffect(effects []StatusEffect, name string) int {
	want := NormalizeEffectName(name)
	n := 0
	for _, se := range effects {
		if NormalizeEffectName(se.Effect) == want {
			n++
		}
	}
	return n
}

// DescribeEffects lists effects as "etched_rune ×3, ward ×1", or "none".
func DescribeEffects(effects []StatusEffect) string {
	groups := GroupEffects(effects)
	if len(groups) == 0 {
		return "none"
	}
	parts := make([]string, len(groups))
	for i, g := range groups {
		parts[i] = fmt.Sprintf("%s ×%d", g.Effect, len(g.Stacks))
	}
	return strings.Join(parts, ", ")
}

// RemoveEffectsByName removes every active stack of the named effect from a
// combatant and returns how many it removed. The session is loaded fresh, so a
// change saved just before (such as damage) isn't overwritten.
func RemoveEffectsByName(ctx context.Context, db *database.Queries, combatID *uuid.UUID, id uuid.UUID, name string) (int, error) {
	want := NormalizeEffectName(name)
	if combatID != nil {
		session, err := GetActiveCombatSession(ctx, db, *combatID)
		if err != nil {
			return 0, err
		}
		if i := npcIndex(&session, id); i >= 0 {
			kept := []StatusEffect{}
			removed := 0
			for _, se := range session.Combatants[i].StatusEffects {
				if NormalizeEffectName(se.Effect) == want {
					removed++
					continue
				}
				kept = append(kept, se)
			}
			if removed == 0 {
				return 0, nil
			}
			session.Combatants[i].StatusEffects = kept
			return removed, saveCombatState(ctx, db, &session)
		}
	}

	rows, err := db.GetStatusEffectsByID(ctx, id)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, r := range rows {
		if NormalizeEffectName(r.Effect) != want {
			continue
		}
		if err := db.RemoveStatusEffect(ctx, database.RemoveStatusEffectParams{ID: r.ID, CharacterID: id}); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// EffectValue totals the value of every stack of the named effect.
func EffectValue(effects []StatusEffect, name string) int {
	want := NormalizeEffectName(name)
	total := 0
	for _, se := range effects {
		if NormalizeEffectName(se.Effect) == want {
			total += se.Value
		}
	}
	return total
}

// drainStacks takes amount off the named effect's stacks, oldest first.
// It returns the stacks to keep, the IDs emptied (to remove), the new values
// of the stacks that changed, and the value left.
func drainStacks(effects []StatusEffect, name string, amount int) (kept []StatusEffect, emptied []uuid.UUID, changed map[uuid.UUID]int, left int) {
	want := NormalizeEffectName(name)
	changed = map[uuid.UUID]int{}
	for _, se := range effects {
		if NormalizeEffectName(se.Effect) != want {
			kept = append(kept, se)
			continue
		}
		take := min(amount, se.Value)
		amount -= take
		se.Value -= take
		if se.Value <= 0 {
			emptied = append(emptied, se.ID)
			continue
		}
		if take > 0 {
			changed[se.ID] = se.Value
		}
		left += se.Value
		kept = append(kept, se)
	}
	return kept, emptied, changed, left
}

// DrainEffectValue takes amount off the value of a combatant's named effect
// (a shield absorbing a hit) and removes any stack that reaches 0. Draining
// more than the effect has is rejected without changing anything. It returns
// the value left.
func DrainEffectValue(ctx context.Context, db *database.Queries, combatID *uuid.UUID, id uuid.UUID, name string, amount int) (int, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("drain amount must be positive, got %d", amount)
	}
	var session *CombatSession
	if combatID != nil {
		s, err := GetActiveCombatSession(ctx, db, *combatID)
		if err != nil {
			return 0, err
		}
		session = &s
	}
	effects, err := ActiveEffects(ctx, db, session, id)
	if err != nil {
		return 0, err
	}
	if have := EffectValue(effects, name); have < amount {
		return 0, fmt.Errorf("%s has only %d left, can't absorb %d", name, have, amount)
	}

	kept, emptied, changed, left := drainStacks(effects, name, amount)
	if i := npcIndex(session, id); i >= 0 {
		session.Combatants[i].StatusEffects = kept
		return left, saveCombatState(ctx, db, session)
	}
	for _, sid := range emptied {
		if err := db.RemoveStatusEffect(ctx, database.RemoveStatusEffectParams{ID: sid, CharacterID: id}); err != nil {
			return 0, err
		}
	}
	for sid, v := range changed {
		if err := db.UpdateStatusValue(ctx, database.UpdateStatusValueParams{ID: sid, CharacterID: id, Value: int32(v)}); err != nil {
			return 0, err
		}
	}
	return left, nil
}
