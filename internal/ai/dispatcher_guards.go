package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// Guards for IDs the model passes in tool arguments. The dispatcher is bound to one
// campaign; anything outside it is rejected before any game function runs. A returned
// error becomes a "tool execution failed" message to the model (see ChatWithTools),
// so the model is told no and nothing is executed.

// requireCharacter rejects characters that aren't in this campaign's party.
// The party is read fresh each call (not cached) so it can't go stale mid-loop.
func (d *Dispatcher) requireCharacter(ctx context.Context, characterID uuid.UUID) error {
	campaign, err := d.db.GetCampaign(ctx, d.campaignID)
	if err != nil {
		return fmt.Errorf("failed to load campaign: %w", err)
	}
	var party []game.PartyMember
	if err := json.Unmarshal(campaign.Party, &party); err != nil {
		return fmt.Errorf("failed to unmarshal campaign party: %w", err)
	}
	if !game.PartyContains(party, characterID) {
		logAIDispatcher(fmt.Sprintf("REJECTED: character %v is not in campaign %v party", characterID, d.campaignID))
		return fmt.Errorf("character %v is not part of this campaign", characterID)
	}
	return nil
}

// requireCombat rejects combat sessions that don't belong to this campaign.
func (d *Dispatcher) requireCombat(ctx context.Context, combatID uuid.UUID) (game.CombatSession, error) {
	session, err := game.GetActiveCombatSession(ctx, d.db, combatID)
	if err != nil {
		return game.CombatSession{}, fmt.Errorf("no active combat session %v: %w", combatID, err)
	}
	if session.CampaignID != d.campaignID {
		logAIDispatcher(fmt.Sprintf("REJECTED: combat %v does not belong to campaign %v", combatID, d.campaignID))
		return game.CombatSession{}, fmt.Errorf("no active combat session %v in this campaign", combatID)
	}
	return session, nil
}

// requireEntity checks a damage/heal/status target. Inside combat the target must be
// a combatant of a session in this campaign (this is how NPCs are allowed); outside
// combat it must be a party character.
func (d *Dispatcher) requireEntity(ctx context.Context, entityID uuid.UUID, combatID *uuid.UUID) error {
	if combatID == nil {
		return d.requireCharacter(ctx, entityID)
	}
	session, err := d.requireCombat(ctx, *combatID)
	if err != nil {
		return err
	}
	if !game.SessionHasCombatant(session, entityID) {
		logAIDispatcher(fmt.Sprintf("REJECTED: entity %v is not a combatant in combat %v", entityID, *combatID))
		return fmt.Errorf("entity %v is not a combatant in combat %v", entityID, *combatID)
	}
	return nil
}
