package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// Tools for permanent character changes: character identity (creation only),
// spending stat and talent points, and story consequences. The DM says what
// changes; the server checks it and does the numbers.

// refuseDuringFight stops a permanent stat change while the campaign has an
// active fight: the fight keeps its own copy of each combatant's stats.
func (d *Dispatcher) refuseDuringFight(ctx context.Context) error {
	_, err := d.db.GetActiveCombatByCampaign(ctx, uuid.NullUUID{UUID: d.campaignID, Valid: true})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to check for an active fight: %w", err)
	}
	return fmt.Errorf("a fight is in progress; permanent stat changes wait until it ends")
}

func (d *Dispatcher) handleUpdateCharacter(ctx context.Context, args json.RawMessage) (string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(args, &fields); err != nil {
		return "", err
	}
	if err := game.CheckIdentityFields(fields); err != nil {
		return "", err
	}
	var toolArgs struct {
		CharacterID uuid.UUID `json:"character_id"`
		game.IdentityUpdate
	}
	if err := json.Unmarshal(args, &toolArgs); err != nil {
		return "", err
	}
	if err := d.requireCharacter(ctx, toolArgs.CharacterID); err != nil {
		return "", err
	}
	campaign, err := d.db.GetCampaign(ctx, d.campaignID)
	if err != nil {
		return "", fmt.Errorf("failed to load campaign: %w", err)
	}
	if campaign.CharacterCreationComplete {
		return "", fmt.Errorf("character creation is finished; a character's identity no longer changes")
	}

	result, err := game.UpdateIdentity(ctx, d.db, d.cfg.DataDir, toolArgs.CharacterID, toolArgs.IdentityUpdate)
	if err != nil {
		return "", err
	}
	if line := identityLogLine(result); line != "" {
		d.addLog("%s", line)
	}
	logAIDispatcher(fmt.Sprintf("Character %s(%v) identity updated", result.After.Name, result.After.ID))
	return characterToolResult(ctx, d, "character updated", result.After.ID)
}

func (d *Dispatcher) handleAllocateStatPoints(ctx context.Context, args json.RawMessage) (string, error) {
	var toolArgs struct {
		CharacterID uuid.UUID `json:"character_id"`
		game.StatDelta
	}
	if err := json.Unmarshal(args, &toolArgs); err != nil {
		return "", err
	}
	if err := d.requireCharacter(ctx, toolArgs.CharacterID); err != nil {
		return "", err
	}
	if err := d.refuseDuringFight(ctx); err != nil {
		return "", err
	}
	result, err := game.AllocateStatPoints(ctx, d.db, toolArgs.CharacterID, toolArgs.StatDelta)
	if err != nil {
		return "", err
	}
	d.addLog("%s", allocationLogLine(result, toolArgs.Total()))
	logAIDispatcher(fmt.Sprintf("Character %s(%v) spent %d stat points", result.After.Name, result.After.ID, toolArgs.Total()))
	return characterToolResult(ctx, d, "stat points spent", result.After.ID)
}

func (d *Dispatcher) handleInvestTalentPoints(ctx context.Context, args json.RawMessage) (string, error) {
	var toolArgs struct {
		CharacterID uuid.UUID `json:"character_id"`
		Branch      string    `json:"branch"`
		Points      int       `json:"points"`
	}
	if err := json.Unmarshal(args, &toolArgs); err != nil {
		return "", err
	}
	if err := d.requireCharacter(ctx, toolArgs.CharacterID); err != nil {
		return "", err
	}
	if err := d.refuseDuringFight(ctx); err != nil {
		return "", err
	}
	result, err := game.InvestTalentPoints(ctx, d.db, d.cfg.DataDir, toolArgs.CharacterID, toolArgs.Branch, toolArgs.Points)
	if err != nil {
		return "", err
	}
	d.addLog("%s", talentLogLine(result, toolArgs.Points))
	logAIDispatcher(fmt.Sprintf("Character %s(%v) invested %d talent points in %s", result.Character.Name, result.Character.ID, toolArgs.Points, result.Branch))
	unlocked := "none"
	if len(result.Unlocked) > 0 {
		unlocked = strings.Join(result.Unlocked, ", ")
	}
	return characterToolResult(ctx, d, fmt.Sprintf("talent points invested; newly unlocked skills: %s", unlocked), result.Character.ID)
}

func (d *Dispatcher) handleApplyStoryChange(ctx context.Context, args json.RawMessage) (string, error) {
	var toolArgs struct {
		CharacterID uuid.UUID `json:"character_id"`
		Reason      string    `json:"reason"`
		game.StatDelta
	}
	if err := json.Unmarshal(args, &toolArgs); err != nil {
		return "", err
	}
	if err := d.requireCharacter(ctx, toolArgs.CharacterID); err != nil {
		return "", err
	}
	if err := d.refuseDuringFight(ctx); err != nil {
		return "", err
	}
	result, err := game.ApplyStoryChange(ctx, d.db, toolArgs.CharacterID, toolArgs.StatDelta, toolArgs.Reason)
	if err != nil {
		return "", err
	}
	d.addLog("%s", storyChangeLogLine(result, toolArgs.Reason))
	logAIDispatcher(fmt.Sprintf("Character %s(%v) story change: %s", result.After.Name, result.After.ID, toolArgs.Reason))
	return characterToolResult(ctx, d, "story change applied", result.After.ID)
}

// characterToolResult is a tool result with the character's updated sheet.
func characterToolResult(ctx context.Context, d *Dispatcher, what string, id uuid.UUID) (string, error) {
	info, err := game.GetCharacterInfo(ctx, d.db, id)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: %s", what, data), nil
}

// statChangesText lists moved stats, e.g. "STR 15→18 · FOR 12→14".
func statChangesText(changes []game.StatChange) []string {
	parts := make([]string, 0, len(changes))
	for _, c := range changes {
		parts = append(parts, fmt.Sprintf("%s %d→%d", c.Label, c.Before, c.After))
	}
	return parts
}

// poolChangesText lists max HP/WP that moved, with current alongside, e.g.
// "Max HP 65→68 (HP 40→43)".
func poolChangesText(before, after database.Character) []string {
	var parts []string
	if before.MaxHp != after.MaxHp {
		parts = append(parts, fmt.Sprintf("Max HP %d→%d (HP %d→%d)", before.MaxHp, after.MaxHp, before.CurrentHp, after.CurrentHp))
	}
	if before.MaxWp != after.MaxWp {
		parts = append(parts, fmt.Sprintf("Max WP %d→%d (WP %d→%d)", before.MaxWp, after.MaxWp, before.CurrentWp, after.CurrentWp))
	}
	return parts
}

func joinLog(head string, parts ...[]string) string {
	all := []string{head}
	for _, p := range parts {
		all = append(all, p...)
	}
	return strings.Join(all, " · ")
}

// allocationLogLine: "Alphonse spends 5 stat points · STR 15→18 · FOR 12→14 · Max HP 65→68 (HP 40→43) · stat points left: 0".
func allocationLogLine(r game.StatChangeResult, spent int) string {
	return joinLog(fmt.Sprintf("%s spends %d stat point%s", r.After.Name, spent, plural(spent)),
		statChangesText(r.Changes), poolChangesText(r.Before, r.After),
		[]string{fmt.Sprintf("stat points left: %d", r.After.StatPointsAvailable)})
}

// storyChangeLogLine: "Alphonse — Hexed by the Marsh Witch · WIS 12→10 · Max WP 45→41 (WP 30→26)".
func storyChangeLogLine(r game.StatChangeResult, reason string) string {
	return joinLog(fmt.Sprintf("%s — %s", r.After.Name, strings.TrimSpace(reason)),
		statChangesText(r.Changes), poolChangesText(r.Before, r.After))
}

// talentLogLine: "Alphonse +1 talent point in lightning (now 3) · unlocks: Storm Step · talent points left: 0".
func talentLogLine(r game.TalentResult, points int) string {
	parts := []string{}
	if len(r.Unlocked) > 0 {
		parts = append(parts, "unlocks: "+strings.Join(r.Unlocked, ", "))
	}
	parts = append(parts, fmt.Sprintf("talent points left: %d", r.Character.TalentPointsAvailable))
	return joinLog(fmt.Sprintf("%s +%d talent point%s in %s (now %d)", r.Character.Name, points, plural(points), r.Branch, r.Points), parts)
}

// identityLogLine notes fates chosen in character creation and what they
// changed; other identity edits (name, race, class) need no log line.
func identityLogLine(r game.StatChangeResult) string {
	var fates []string
	if r.Before.DrivingFate != r.After.DrivingFate {
		fates = append(fates, "driving fate "+r.After.DrivingFate)
	}
	if r.Before.BindingFate != r.After.BindingFate {
		fates = append(fates, "binding fate "+r.After.BindingFate)
	}
	if len(fates) == 0 {
		return ""
	}
	return joinLog(r.After.Name+" "+strings.Join(fates, ", "), statChangesText(r.Changes))
}

// gearLogLine notes max HP/WP moved by equipping or unequipping; empty when
// nothing moved.
func gearLogLine(r game.StatChangeResult) string {
	parts := poolChangesText(r.Before, r.After)
	if len(parts) == 0 {
		return ""
	}
	return joinLog(r.After.Name+" gear change", parts)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
