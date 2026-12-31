package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/config"
	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

type Dispatcher struct {
	db         *database.Queries
	cfg        *config.Config
	campaignID uuid.UUID
	log        []string // combat log lines for the current tool call (see TakeLog)
	// the player asked to end their turn this request (see AllowPlayerEndTurn);
	// used up by the first player turn ended
	playerMayEndTurn bool
}

func NewDispatcher(db *database.Queries, cfg *config.Config, campaignID uuid.UUID) *Dispatcher {
	return &Dispatcher{db: db, cfg: cfg, campaignID: campaignID}
}

type toolHandlerFunc func(ctx context.Context, args json.RawMessage) (string, error)

func (d *Dispatcher) ExecuteToolCall(ctx context.Context, toolCall ToolCall) (string, error) {
	handlers := map[string]toolHandlerFunc{
		"request_roll":         d.handleRequestRoll,
		"start_combat":         d.handleStartCombat,
		"get_combat_state":     d.handleGetCombatState,
		"end_combat":           d.handleEndCombat,
		"skip_turn":            d.handleSkipTurn,
		"validate_action":      d.handleValidateAction,
		"apply_damage":         d.handleApplyDamage,
		"apply_heal":           d.handleApplyHeal,
		"apply_status_effect":  d.handleApplyStatusEffect,
		"remove_status_effect": d.handleRemoveStatusEffect,
		"action_failed":        d.handleActionFailed,
		"award_xp":             d.handleAwardXP,
		"get_character":        d.handleGetCharacter,
		"get_skills":           d.handleGetSkills,
		"update_character":     d.handleUpdateCharacter,
		"give_item":            d.handleGiveItem,
		"equip_item":           d.handleEquipItem,
		"rest":                 d.handleRest,
		"end_turn":             d.handleEndTurn,
		"narrate_combat":       d.handleNarrateCombat,
	}

	handler, ok := handlers[toolCall.Function.Name]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", toolCall.Function.Name)
	}

	return handler(ctx, json.RawMessage(toolCall.Function.Arguments))
}

func (d *Dispatcher) handleRequestRoll(ctx context.Context, args json.RawMessage) (string, error) {
	type rollParams struct {
		Sides int `json:"sides"`
		Count int `json:"count"`
	}
	var params rollParams
	err := json.Unmarshal(args, &params)
	if err != nil {
		return "", err
	}

	rolls, total := game.DiceRoll(params.Sides, params.Count)
	log.Printf(" | [DiceRoll] sides:%d count:%d rolls:%v total:%d", params.Sides, params.Count, rolls, total)
	d.addLog("🎲 %dd%d: %v = %d", params.Count, params.Sides, rolls, total)
	return fmt.Sprintf("Rolled %vd%v: %v, Total: %v", params.Count, params.Sides, rolls, total), nil
}

func (d *Dispatcher) handleStartCombat(ctx context.Context, args json.RawMessage) (string, error) {
	var npcData struct {
		NPCs []game.Combatant `json:"npcs"`
	}
	err := json.Unmarshal(args, &npcData)
	if err != nil {
		return "", err
	}
	npcs := npcData.NPCs

	campaign, err := d.db.GetCampaign(ctx, d.campaignID)
	if err != nil {
		return "", err
	}
	var party []game.PartyMember
	err = json.Unmarshal(campaign.Party, &party)
	if err != nil {
		return "", err
	}

	combatSession, err := game.CreateCombatSession(ctx, d.db, party, npcs, &campaign.ID)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Combat session created: %v | NPCs: %d | Party: %d", combatSession.ID, len(npcs), len(party)))
	d.addLog("%s", startCombatLogLine(combatSession))

	jsonCombatSession, err := json.Marshal(combatSession)
	if err != nil {
		return "", err
	}

	return string(jsonCombatSession), nil
}

func (d *Dispatcher) handleGetCombatState(ctx context.Context, args json.RawMessage) (string, error) {
	type getCombatStateArgs struct {
		CombatID uuid.UUID `json:"combat_id"`
	}
	var toolArgs getCombatStateArgs
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	combatSession, err := d.requireCombat(ctx, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	if err := game.AttachPlayerEffects(ctx, d.db, &combatSession); err != nil {
		return "", err
	}
	logAIDispatcher(fmt.Sprintf("Combat state retrieved: %v | Round: %d | CurrentTurn: %v", toolArgs.CombatID, combatSession.Round, combatSession.CurrentTurn))

	jsonCombatSession, err := json.Marshal(combatSession)
	if err != nil {
		return "", err
	}

	return string(jsonCombatSession), nil
}

func (d *Dispatcher) handleEndCombat(ctx context.Context, args json.RawMessage) (string, error) {
	type EndCombatParams struct {
		CombatID uuid.UUID `json:"combat_id"`
		Outcome  string    `json:"outcome"`
	}
	var toolArgs EndCombatParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	_, err = d.requireCombat(ctx, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	combatSession, err := game.EndCombat(ctx, d.db, toolArgs.CombatID, toolArgs.Outcome)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Combat ended: %v | Outcome: %s", toolArgs.CombatID, toolArgs.Outcome))
	d.addLog("Combat over: %s", toolArgs.Outcome)

	jsonCombatSession, err := json.Marshal(combatSession)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Combat Ended Successfully: %s", string(jsonCombatSession)), nil
}

func (d *Dispatcher) handleSkipTurn(ctx context.Context, args json.RawMessage) (string, error) {
	type skipTurnParams struct {
		CombatID uuid.UUID `json:"combat_id"`
		Entity   uuid.UUID `json:"entity"`
		Reason   string    `json:"reason,omitempty"`
	}
	var toolArgs skipTurnParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	combatSession, err := d.requireCombat(ctx, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	if err := game.CheckTurn(combatSession, toolArgs.Entity); err != nil {
		logAIDispatcher(fmt.Sprintf("REJECTED skip_turn: %v", err))
		return "", fmt.Errorf("skip_turn failed: %w", err)
	}
	playerTurn, err := d.checkPlayerTurnEnd(combatSession, toolArgs.Entity)
	if err != nil {
		logAIDispatcher(fmt.Sprintf("REJECTED skip_turn: %v", err))
		return "", err
	}

	skipper := nameOf(&combatSession, toolArgs.Entity)
	combatSession, report, err := game.AdvanceTurn(ctx, toolArgs.CombatID, d.db)
	if err != nil {
		return "", err
	}
	if playerTurn {
		d.playerMayEndTurn = false
	}
	d.addLog("%s skips their turn%s", skipper, withSource(toolArgs.Reason))
	d.addLog("%s", turnLogLine(report, combatSession.Round))

	logAIDispatcher(fmt.Sprintf("Turn skipped: %v | Reason: %s | NextTurn: %v | %s", toolArgs.Entity, toolArgs.Reason, combatSession.CurrentTurn, report))

	jsonCombatSession, err := json.Marshal(combatSession)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Combat Skip Turn Successful. %s\n%s", report, string(jsonCombatSession)), nil
}

func (d *Dispatcher) handleValidateAction(ctx context.Context, args json.RawMessage) (string, error) {
	type validateActionParams struct {
		Action      string    `json:"action"`
		HpCost      int       `json:"hp_cost"`
		WpCost      int       `json:"wp_cost"`
		ApCost      int       `json:"ap_cost"`
		CombatantID uuid.UUID `json:"combatant_id"`
		CombatID    uuid.UUID `json:"combat_id"`
	}
	var toolArgs validateActionParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	session, err := d.requireCombat(ctx, toolArgs.CombatID)
	if err != nil {
		return "", err
	}
	if !game.SessionHasCombatant(session, toolArgs.CombatantID) {
		logAIDispatcher(fmt.Sprintf("REJECTED: entity %v is not a combatant in combat %v", toolArgs.CombatantID, toolArgs.CombatID))
		return "", fmt.Errorf("entity %v is not a combatant in combat %v", toolArgs.CombatantID, toolArgs.CombatID)
	}
	// Checked before ValidateAction, which spends the cost.
	if err := game.CheckTurn(session, toolArgs.CombatantID); err != nil {
		logAIDispatcher(fmt.Sprintf("REJECTED validate_action %q: %v", toolArgs.Action, err))
		return "", fmt.Errorf("validate_action failed: %w", err)
	}

	valid, err := game.ValidateAction(ctx, d.db, toolArgs.Action, toolArgs.HpCost, toolArgs.WpCost, toolArgs.ApCost, toolArgs.CombatantID, toolArgs.CombatID)
	if err != nil {
		return "", err
	}
	if v, err := d.vitalsOf(ctx, toolArgs.CombatantID, &toolArgs.CombatID); err == nil {
		d.addLog("%s: %s (%s) · AP %d left", v.Name, toolArgs.Action, costLine(toolArgs.ApCost, toolArgs.WpCost, toolArgs.HpCost), v.AP)
	}
	return fmt.Sprintf("Action: %s validity is: %v", toolArgs.Action, valid), nil
}

// consumeEntry is one effect used up by the hit that apply_damage resolves.
type consumeEntry struct {
	CombatantID uuid.UUID `json:"combatant_id"`
	Effect      string    `json:"effect"`
	// Force uses up every stack there is, zero included (finishers that still
	// hit without stacks). Without it the effect must be there.
	Force bool `json:"force,omitempty"`
	// Amount drains the effect's value instead of removing it (a shield
	// absorbing part of a hit); the effect is removed when its value reaches 0.
	Amount int `json:"amount,omitempty"`
}

func (d *Dispatcher) handleApplyDamage(ctx context.Context, args json.RawMessage) (string, error) {
	type applyDamageArgs struct {
		Entity     uuid.UUID      `json:"entity"`
		Amount     int            `json:"amount"`
		DamageType string         `json:"type"`
		CombatID   *uuid.UUID     `json:"combat_id,omitempty"`
		Source     string         `json:"source,omitempty"`
		Consume    []consumeEntry `json:"consume,omitempty"`
	}
	var toolArgs applyDamageArgs
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireEntity(ctx, toolArgs.Entity, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	// check every consumed effect before changing anything, so a bad entry
	// leaves both HP and effects untouched
	if err := d.checkConsume(ctx, toolArgs.CombatID, toolArgs.Consume); err != nil {
		return "", fmt.Errorf("apply_damage rejected, nothing was applied: %w", err)
	}

	outcome, err := game.ApplyDamage(ctx, d.db, toolArgs.Entity, toolArgs.Amount, toolArgs.DamageType, toolArgs.Source, toolArgs.CombatID)
	if err != nil {
		return "", fmt.Errorf("apply_damage rejected, nothing was applied: %w", err)
	}
	result := fmt.Sprintf("damage applied successfully to combatant: %v (-%d %s)", toolArgs.Entity, toolArgs.Amount, toolArgs.DamageType)
	result += damageOutcomeNote(outcome, toolArgs.CombatID != nil)
	if v, err := d.vitalsOf(ctx, toolArgs.Entity, toolArgs.CombatID); err == nil {
		d.addLog("%s −%d %s%s · %s", outcome.Name, toolArgs.Amount, pool(toolArgs.DamageType), withSource(toolArgs.Source), v.poolLine(toolArgs.DamageType))
	}
	if outcome.Killed {
		d.addLog("%s", deathLogLine(outcome, toolArgs.CombatID != nil))
	}

	consumed, err := d.consume(ctx, toolArgs.CombatID, toolArgs.Consume)
	if err != nil {
		return "", fmt.Errorf("%s, but using up the status effects failed: %w", result, err)
	}
	if consumed != "" {
		result += "; " + consumed
	}

	logAIDispatcher(result)
	return result, nil
}

// damageOutcomeNote tells the DM about a death, and when one side has
// nobody left, to end the fight.
func damageOutcomeNote(o game.DamageOutcome, inCombat bool) string {
	switch {
	case !o.Killed:
		return ""
	case !inCombat:
		return fmt.Sprintf(". %s is at 0 HP and is dead", o.Name)
	case o.IsPlayer && o.PartyAlive == 0:
		return fmt.Sprintf(". %s is dead. The whole party is dead: narrate their death and call end_combat with outcome defeat", o.Name)
	case o.IsPlayer:
		return fmt.Sprintf(". %s is dead (removed from the turn order; party members still alive: %d)", o.Name, o.PartyAlive)
	case o.EnemiesAlive == 0:
		return fmt.Sprintf(". %s is dead. All enemies are dead: narrate the end of the fight and call end_combat with outcome victory", o.Name)
	default:
		return fmt.Sprintf(". %s is dead (removed from the turn order; enemies still alive: %d)", o.Name, o.EnemiesAlive)
	}
}

// checkConsume rejects a non-forced entry whose effect isn't on the combatant.
func (d *Dispatcher) checkConsume(ctx context.Context, combatID *uuid.UUID, entries []consumeEntry) error {
	if len(entries) == 0 {
		return nil
	}
	var session *game.CombatSession
	if combatID != nil {
		s, err := game.GetActiveCombatSession(ctx, d.db, *combatID)
		if err != nil {
			return err
		}
		session = &s
	}
	for _, e := range entries {
		if strings.TrimSpace(e.Effect) == "" {
			return fmt.Errorf("a consume entry has no effect name")
		}
		if err := d.requireEntity(ctx, e.CombatantID, combatID); err != nil {
			return fmt.Errorf("consume %s: %w", e.Effect, err)
		}
		if e.Amount < 0 {
			return fmt.Errorf("consume %s: amount can't be negative", e.Effect)
		}
		if e.Amount > 0 && e.Force {
			return fmt.Errorf("consume %s: amount and force can't be combined", e.Effect)
		}
		if e.Force {
			continue
		}
		effects, err := game.ActiveEffects(ctx, d.db, session, e.CombatantID)
		if err != nil {
			return err
		}
		if e.Amount > 0 {
			if have := game.EffectValue(effects, e.Effect); have < e.Amount {
				return fmt.Errorf("%s's %s has only %d left, so it can't absorb %d. Absorb at most %d and apply the rest as damage",
					d.combatantLabel(session, e.CombatantID), e.Effect, have, e.Amount, have)
			}
			continue
		}
		if game.CountEffect(effects, e.Effect) == 0 {
			return fmt.Errorf("%s has no active %s to use up (active effects: %s). Leave it out of consume, or set force=true if the skill still works without it",
				d.combatantLabel(session, e.CombatantID), e.Effect, game.DescribeEffects(effects))
		}
	}
	return nil
}

// consume removes every stack of each entry's effect and describes what went.
func (d *Dispatcher) consume(ctx context.Context, combatID *uuid.UUID, entries []consumeEntry) (string, error) {
	if len(entries) == 0 {
		return "", nil
	}
	var session *game.CombatSession
	if combatID != nil {
		s, err := game.GetActiveCombatSession(ctx, d.db, *combatID)
		if err != nil {
			return "", err
		}
		session = &s
	}
	parts := []string{}
	for _, e := range entries {
		if e.Amount > 0 {
			left, err := game.DrainEffectValue(ctx, d.db, combatID, e.CombatantID, e.Effect, e.Amount)
			if err != nil {
				return strings.Join(parts, ", "), err
			}
			state := fmt.Sprintf("%d left", left)
			if left == 0 {
				state = "broken, removed"
			}
			parts = append(parts, fmt.Sprintf("%s on %s absorbed %d (%s)", e.Effect, d.combatantLabel(session, e.CombatantID), e.Amount, state))
			d.addLog("%s on %s absorbed %d (%s)", e.Effect, nameOf(session, e.CombatantID), e.Amount, state)
			continue
		}
		n, err := game.RemoveEffectsByName(ctx, d.db, combatID, e.CombatantID, e.Effect)
		if err != nil {
			return strings.Join(parts, ", "), err
		}
		parts = append(parts, fmt.Sprintf("consumed %s ×%d from %s", e.Effect, n, d.combatantLabel(session, e.CombatantID)))
		d.addLog("%s: %s ×%d used up", nameOf(session, e.CombatantID), e.Effect, n)
	}
	return strings.Join(parts, ", "), nil
}

// combatantLabel names a combatant for messages, falling back to the ID.
func (d *Dispatcher) combatantLabel(session *game.CombatSession, id uuid.UUID) string {
	if session != nil {
		for _, c := range session.Combatants {
			if c.ID == id {
				return fmt.Sprintf("%s (%v)", c.Name, id)
			}
		}
	}
	return id.String()
}

func (d *Dispatcher) handleApplyHeal(ctx context.Context, args json.RawMessage) (string, error) {
	type applyHealArgs struct {
		Entity   uuid.UUID  `json:"entity"`
		Amount   int        `json:"amount"`
		HealType string     `json:"type"`
		CombatID *uuid.UUID `json:"combat_id,omitempty"`
		Source   string     `json:"source,omitempty"`
	}
	var toolArgs applyHealArgs
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireEntity(ctx, toolArgs.Entity, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	err = game.ApplyHeal(ctx, d.db, toolArgs.Entity, toolArgs.Amount, toolArgs.HealType, toolArgs.Source, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("heal applied successfully to combatant: %v (+%d %s)", toolArgs.Entity, toolArgs.Amount, toolArgs.HealType))
	if v, err := d.vitalsOf(ctx, toolArgs.Entity, toolArgs.CombatID); err == nil {
		d.addLog("%s +%d %s%s · %s", v.Name, toolArgs.Amount, pool(toolArgs.HealType), withSource(toolArgs.Source), v.poolLine(toolArgs.HealType))
	}
	return fmt.Sprintf("heal applied successfully to combatant: %v (+%d %s)", toolArgs.Entity, toolArgs.Amount, toolArgs.HealType), nil
}

func (d *Dispatcher) handleApplyStatusEffect(ctx context.Context, args json.RawMessage) (string, error) {
	type statusEffectParams struct {
		CombatantID uuid.UUID  `json:"combatant_id"`
		CombatID    *uuid.UUID `json:"combat_id"`
		Effect      string     `json:"effect"`
		Duration    int        `json:"duration"`
		Persists    bool       `json:"persists"`
		Instruction string     `json:"instruction"`
		Value       int        `json:"value"`
	}
	var toolArgs statusEffectParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireEntity(ctx, toolArgs.CombatantID, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	var combatSession *game.CombatSession
	if toolArgs.CombatID != nil {
		session, err := game.GetActiveCombatSession(ctx, d.db, *toolArgs.CombatID)
		if err != nil {
			return "", err
		}
		combatSession = &session
	}

	statusEffect, err := game.ApplyStatusEffect(ctx, d.db, toolArgs.CombatantID, toolArgs.Effect, toolArgs.Duration, toolArgs.Persists, toolArgs.Instruction, toolArgs.Value, combatSession)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Status effect applied: %s | Target: %v | Duration: %d | Persists: %v", toolArgs.Effect, toolArgs.CombatantID, toolArgs.Duration, toolArgs.Persists))
	if v, err := d.vitalsOf(ctx, toolArgs.CombatantID, toolArgs.CombatID); err == nil {
		d.addLog("%s: %s (%s)", v.Name, toolArgs.Effect, effectDuration(toolArgs.Duration, toolArgs.Persists, toolArgs.Value))
	}

	jsonEffect, err := json.Marshal(statusEffect)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("effect applied successfully: %s", string(jsonEffect)), nil
}

func (d *Dispatcher) handleRemoveStatusEffect(ctx context.Context, args json.RawMessage) (string, error) {
	type removeStatusParams struct {
		CharacterID uuid.UUID  `json:"character_id"`
		StatusID    string     `json:"status_id"`
		Effect      string     `json:"effect"`
		CombatID    *uuid.UUID `json:"combat_id"`
	}
	var toolArgs removeStatusParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireEntity(ctx, toolArgs.CharacterID, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	hasID, hasName := strings.TrimSpace(toolArgs.StatusID) != "", strings.TrimSpace(toolArgs.Effect) != ""
	if hasID == hasName {
		return "", fmt.Errorf("remove_status_effect needs exactly one of status_id (one stack) or effect (every stack of that name)")
	}
	if hasName {
		return d.removeEffectByName(ctx, toolArgs.CharacterID, toolArgs.Effect, toolArgs.CombatID)
	}
	statusID, err := uuid.Parse(strings.TrimSpace(toolArgs.StatusID))
	if err != nil {
		return "", fmt.Errorf("invalid status_id %q: %w", toolArgs.StatusID, err)
	}

	var combatSession *game.CombatSession
	if toolArgs.CombatID != nil {
		session, err := game.GetActiveCombatSession(ctx, d.db, *toolArgs.CombatID)
		if err != nil {
			return "", err
		}
		combatSession = &session
	}

	removed := "a status effect"
	if effects, err := game.ActiveEffects(ctx, d.db, combatSession, toolArgs.CharacterID); err == nil {
		for _, e := range effects {
			if e.ID == statusID {
				removed = e.Effect
			}
		}
	}
	err = game.RemoveStatusEffect(ctx, d.db, toolArgs.CharacterID, statusID, combatSession)
	if err != nil {
		return "", err
	}
	if v, err := d.vitalsOf(ctx, toolArgs.CharacterID, toolArgs.CombatID); err == nil {
		d.addLog("%s: %s removed", v.Name, removed)
	}

	logAIDispatcher(fmt.Sprintf("Status effect removed: %v | Target: %v", statusID, toolArgs.CharacterID))

	return fmt.Sprintf("Status effect(%v) removed successfully.", statusID), nil
}

// removeEffectByName removes every stack of an effect; none there is an error,
// so the DM learns its picture of the fight was wrong.
func (d *Dispatcher) removeEffectByName(ctx context.Context, id uuid.UUID, effect string, combatID *uuid.UUID) (string, error) {
	var session *game.CombatSession
	if combatID != nil {
		s, err := game.GetActiveCombatSession(ctx, d.db, *combatID)
		if err != nil {
			return "", err
		}
		session = &s
	}
	n, err := game.RemoveEffectsByName(ctx, d.db, combatID, id, effect)
	if err != nil {
		return "", err
	}
	if n == 0 {
		effects, err := game.ActiveEffects(ctx, d.db, session, id)
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("%s has no active %s (active effects: %s)", d.combatantLabel(session, id), effect, game.DescribeEffects(effects))
	}
	logAIDispatcher(fmt.Sprintf("Status effect removed: %s ×%d | Target: %v", effect, n, id))
	if v, err := d.vitalsOf(ctx, id, combatID); err == nil {
		d.addLog("%s: %s ×%d removed", v.Name, effect, n)
	}
	return fmt.Sprintf("removed %s ×%d from %s", effect, n, d.combatantLabel(session, id)), nil
}

func (d *Dispatcher) handleActionFailed(ctx context.Context, args json.RawMessage) (string, error) {
	type failedActionParams struct {
		CharacterID uuid.UUID `json:"character_id"`
		Reason      string    `json:"reason"`
	}
	var toolArgs failedActionParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Character[%v] action failed: %s", toolArgs.CharacterID, toolArgs.Reason))
	return fmt.Sprintf("Instructions: respond to the player. Reason action failed: %s", toolArgs.Reason), nil
}

func (d *Dispatcher) handleAwardXP(ctx context.Context, args json.RawMessage) (string, error) {
	type awardXPParams struct {
		CharacterID uuid.UUID `json:"character_id"`
		Amount      int       `json:"amount"`
	}
	var toolArgs awardXPParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	results, err := game.AwardXP(ctx, d.db, toolArgs.CharacterID, toolArgs.Amount)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("XP awarded: %d | Character: %v | LeveledUp: %v", toolArgs.Amount, toolArgs.CharacterID, results.LeveledUp))
	if v, err := d.vitalsOf(ctx, toolArgs.CharacterID, nil); err == nil {
		d.addLog("%s", xpLogLine(v.Name, toolArgs.Amount, results))
	}

	jsonData, err := json.Marshal(results)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("XP awarded successfully: %v", string(jsonData)), nil
}

func (d *Dispatcher) handleGetCharacter(ctx context.Context, args json.RawMessage) (string, error) {
	type getCharacterParams struct {
		CharacterID uuid.UUID `json:"character_id"`
	}
	var toolArgs getCharacterParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	characterInfo, err := game.GetCharacterInfo(ctx, d.db, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	jsonData, err := json.Marshal(characterInfo)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("character %s(%v) info retrieved successfully", characterInfo.Name, characterInfo.ID))
	return string(jsonData), nil
}

func (d *Dispatcher) handleGetSkills(ctx context.Context, args json.RawMessage) (string, error) {
	type getSkillsParams struct {
		CharacterID  uuid.UUID `json:"character_id"`
		TalentPoints int       `json:"talent_points"` //will be zero unless leveling up
	}
	var toolArgs getSkillsParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	characterInfo, err := game.GetCharacterInfo(ctx, d.db, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	skills, err := game.LoadAllSkillsForCharacter(d.cfg.DataDir, characterInfo.Class, characterInfo.TalentsInvested, toolArgs.TalentPoints)
	if err != nil {
		logAIDispatcher(fmt.Sprintf("ai could not retrieve skills, error: %v", err))
		return "", err
	}

	jsonData, err := json.Marshal(skills)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Character %s(%v) skills retrieves successfully", characterInfo.Name, characterInfo.ID))
	return string(jsonData), nil
}

func (d *Dispatcher) handleUpdateCharacter(ctx context.Context, args json.RawMessage) (string, error) {
	type updateCharacterArgs struct {
		CharacterID uuid.UUID `json:"character_id"`
		game.UpdateCharacterRequest
	}
	var toolArgs updateCharacterArgs
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	updatedCharacter, err := game.ApplyCharacterUpdates(ctx, d.db, toolArgs.CharacterID, toolArgs.UpdateCharacterRequest)
	if err != nil {
		return "", err
	}

	jsonData, err := json.Marshal(updatedCharacter)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Character %s(%v) was updated successfully", updatedCharacter.Name, updatedCharacter.ID))
	return fmt.Sprintf("character updated successfully: %s", string(jsonData)), nil
}

func (d *Dispatcher) handleGiveItem(ctx context.Context, args json.RawMessage) (string, error) {
	type giveItemParams struct {
		CharacterID uuid.UUID `json:"character_id"`
		Item        game.Item `json:"item"`
	}
	var toolArgs giveItemParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	characterInfo, err := game.GiveItem(ctx, d.db, toolArgs.CharacterID, toolArgs.Item)
	if err != nil {
		return "", err
	}

	jsonData, err := json.Marshal(characterInfo)
	if err != nil {
		return "", err
	}
	logAIDispatcher(fmt.Sprintf("character %s(%v) has been given item: %v", characterInfo.Name, characterInfo.ID, toolArgs.Item))
	return fmt.Sprintf("item successfully given to character: %s", string(jsonData)), nil
}

func (d *Dispatcher) handleEquipItem(ctx context.Context, args json.RawMessage) (string, error) {
	type equipItemParams struct {
		CharacterID uuid.UUID  `json:"character_id"`
		ItemID      string     `json:"item_id"`
		Slot        string     `json:"slot"`
		CombatID    *uuid.UUID `json:"combat_id"`
	}
	var toolArgs equipItemParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireEntity(ctx, toolArgs.CharacterID, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	_, err = game.UnequipItem(ctx, d.db, toolArgs.CharacterID, toolArgs.Slot)
	if err != nil {
		return "", err
	}
	updatedCharacterInfo, err := game.EquipItem(ctx, d.db, toolArgs.CharacterID, toolArgs.Slot, toolArgs.ItemID, toolArgs.CombatID)
	if err != nil {
		return "", err
	}

	jsonData, err := json.Marshal(updatedCharacterInfo)
	if err != nil {
		return "", err
	}

	logAIDispatcher(fmt.Sprintf("Character %s(%v) successfully equipped item %s", updatedCharacterInfo.Name, updatedCharacterInfo.ID, toolArgs.ItemID))
	return fmt.Sprintf("Item equipped successfully: %s", string(jsonData)), nil
}

func (d *Dispatcher) handleRest(ctx context.Context, args json.RawMessage) (string, error) {
	type restParams struct {
		CharacterID uuid.UUID `json:"character_id"`
		RestType    string    `json:"rest_type"`
		Location    string    `json:"location"`
	}
	var toolArgs restParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	err = d.requireCharacter(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}

	before, err := d.db.GetCharacterByID(ctx, toolArgs.CharacterID)
	if err != nil {
		return "", err
	}
	err = game.CharacterRest(ctx, d.db, toolArgs.CharacterID, toolArgs.RestType)
	if err != nil {
		return "", err
	}
	if after, err := d.db.GetCharacterByID(ctx, toolArgs.CharacterID); err == nil {
		d.addLog("%s", restLogLine(before, after, toolArgs.RestType))
	}

	logAIDispatcher(fmt.Sprintf("Character %v has successfully had a %s rest at %s.", toolArgs.CharacterID, toolArgs.RestType, toolArgs.Location))
	return fmt.Sprintf("Character %v has successfully had a %s rest at %s.", toolArgs.CharacterID, toolArgs.RestType, toolArgs.Location), nil
}

func (d *Dispatcher) handleEndTurn(ctx context.Context, args json.RawMessage) (string, error) {
	type endTurnParams struct {
		CombatID    uuid.UUID `json:"combat_id"`
		CombatantID uuid.UUID `json:"combatant_id"`
	}
	var toolArgs endTurnParams
	err := json.Unmarshal(args, &toolArgs)
	if err != nil {
		return "", err
	}

	session, err := d.requireCombat(ctx, toolArgs.CombatID)
	if err != nil {
		return "", err
	}
	// A missing combatant_id arrives as uuid.Nil, which never matches.
	if err := game.CheckTurn(session, toolArgs.CombatantID); err != nil {
		logAIDispatcher(fmt.Sprintf("REJECTED end_turn: %v", err))
		return "", fmt.Errorf("end_turn failed: %w", err)
	}
	playerTurn, err := d.checkPlayerTurnEnd(session, toolArgs.CombatantID)
	if err != nil {
		logAIDispatcher(fmt.Sprintf("REJECTED end_turn: %v", err))
		return "", err
	}

	combatSession, report, err := game.AdvanceTurn(ctx, toolArgs.CombatID, d.db)
	if err != nil {
		return "", err
	}
	if playerTurn {
		d.playerMayEndTurn = false
	}

	logAIDispatcher(fmt.Sprintf("turn advancement successfully completed: %v | %s", combatSession, report))
	d.addLog("%s", turnLogLine(report, combatSession.Round))
	return fmt.Sprintf("Turn advancement successful. %s\n%v", report, combatSession), nil
}

func (d *Dispatcher) handleNarrateCombat(ctx context.Context, args json.RawMessage) (string, error) {
	var toolArgs struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(args, &toolArgs); err != nil {
		return "", fmt.Errorf("failed to unmarshal narrate args: %w", err)
	}
	return toolArgs.Message, nil
}

func logAIDispatcher(msg string) {
	log.Printf(" | [AIToolDispatcher] %s", msg)
}
