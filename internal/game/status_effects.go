package game

import (
	"context"
	"fmt"
	"time"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

type StatusEffectResponse struct {
	ID                string    `json:"id"`
	AffectedCharacter string    `json:"character_id"`
	Effect            string    `json:"effect"`
	Duration          int       `json:"duration"`
	Persists          bool      `json:"persists"`
	IsActive          bool      `json:"is_active"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	Instruction       string    `json:"instruction"`
	Value             int       `json:"value"`
}

// ApplyStatusEffect adds a status effect to a character and returns the result.
// Called by both HTTP handler and AI tool handler.
func ApplyStatusEffect(ctx context.Context, db *database.Queries, characterID uuid.UUID, effect string, duration int, persists bool, ai_instruction string, value int, combatSession *CombatSession) (StatusEffectResponse, error) {
	if duration < 1 {
		return StatusEffectResponse{}, fmt.Errorf("duration must be at least 1, got %d: it counts down at the start of the affected combatant's turn (1 = until the start of their next turn); use 9999 for an effect that lasts until used or removed", duration)
	}
	if combatSession != nil {
		for i, c := range combatSession.Combatants {
			if c.ID == characterID && c.Type == "npc" {
				statusEffect := StatusEffect{
					ID:          uuid.New(),
					Effect:      effect,
					Duration:    duration,
					Persists:    persists,
					IsActive:    true,
					Instruction: ai_instruction,
					Value:       value,
				}
				combatSession.Combatants[i].StatusEffects = append(combatSession.Combatants[i].StatusEffects, statusEffect)
				err := saveCombatState(ctx, db, combatSession)
				if err != nil {
					return StatusEffectResponse{}, err
				}
				return StatusEffectResponse{
					ID:                statusEffect.ID.String(),
					AffectedCharacter: characterID.String(),
					Effect:            statusEffect.Effect,
					Duration:          statusEffect.Duration,
					Persists:          statusEffect.Persists,
					IsActive:          statusEffect.IsActive,
					Instruction:       statusEffect.Instruction,
					Value:             statusEffect.Value,
					CreatedAt:         time.Now(),
					UpdatedAt:         time.Now(),
				}, nil
			}
		}
	}

	dbResult, err := db.AddStatusEffect(ctx, database.AddStatusEffectParams{
		CharacterID: characterID,
		Effect:      effect,
		Duration:    int32(duration),
		Persists:    persists,
		Instruction: ai_instruction,
		Value:       int32(value),
	})
	if err != nil {
		return StatusEffectResponse{}, err
	}
	return StatusEffectResponse{
		ID:                dbResult.ID.String(),
		AffectedCharacter: characterID.String(),
		Effect:            dbResult.Effect,
		Duration:          int(dbResult.Duration),
		Persists:          dbResult.Persists,
		IsActive:          dbResult.IsActive,
		Instruction:       dbResult.Instruction,
		Value:             int(dbResult.Value),
		CreatedAt:         dbResult.CreatedAt,
		UpdatedAt:         dbResult.UpdatedAt,
	}, nil
}

// GetStatusEffects returns all active status effects for a character.
// Called by both HTTP handler and AI tool handler.
func GetStatusEffects(ctx context.Context, db *database.Queries, characterID uuid.UUID) ([]StatusEffectResponse, error) {
	dbResults, err := db.GetStatusEffectsByID(ctx, characterID)
	if err != nil {
		return nil, err
	}
	var effects []StatusEffectResponse
	for _, e := range dbResults {
		effects = append(effects, StatusEffectResponse{
			ID:                e.ID.String(),
			AffectedCharacter: e.CharacterID.String(),
			Effect:            e.Effect,
			Duration:          int(e.Duration),
			Persists:          e.Persists,
			IsActive:          e.IsActive,
			Instruction:       e.Instruction,
			Value:             int(e.Value),
			CreatedAt:         e.CreatedAt,
			UpdatedAt:         e.UpdatedAt,
		})
	}
	return effects, nil
}

// TickStatusEffects counts a player's effects down by one, as their turn
// starts. An effect that reaches 0 (or was already at 0 or below) expires and
// is removed at once. It returns the effects left and the names that expired.
func TickStatusEffects(ctx context.Context, db *database.Queries, characterID uuid.UUID) ([]StatusEffectResponse, []string, error) {
	current, err := GetStatusEffects(ctx, db, characterID)
	if err != nil {
		return nil, nil, err
	}

	expired := []string{}
	for _, effect := range current {
		id := uuid.MustParse(effect.ID)
		effect.Duration--
		if effect.Duration <= 0 {
			if err := db.RemoveStatusEffect(ctx, database.RemoveStatusEffectParams{ID: id, CharacterID: characterID}); err != nil {
				return nil, nil, err
			}
			expired = append(expired, effect.Effect)
			continue
		}
		if _, err := db.UpdateStatusDuration(ctx, database.UpdateStatusDurationParams{
			ID:          id,
			Duration:    int32(effect.Duration),
			IsActive:    true,
			CharacterID: characterID,
		}); err != nil {
			return nil, nil, err
		}
	}

	remaining, err := GetStatusEffects(ctx, db, characterID)
	return remaining, expired, err
}

// tickEffects counts an NPC's session effects down by one, as its turn
// starts, and returns the ones left and the names that expired.
func tickEffects(effects []StatusEffect) (kept []StatusEffect, expired []string) {
	kept, expired = []StatusEffect{}, []string{}
	for _, se := range effects {
		se.Duration--
		if se.Duration <= 0 {
			expired = append(expired, se.Effect)
			continue
		}
		kept = append(kept, se)
	}
	return kept, expired
}

func RemoveStatusEffect(ctx context.Context, db *database.Queries, characterID uuid.UUID, effectID uuid.UUID, combatSession *CombatSession) error {
	if combatSession != nil {
		for i, c := range combatSession.Combatants {
			if c.ID == characterID && c.Type == "npc" {
				var updatedEffects []StatusEffect
				for _, se := range combatSession.Combatants[i].StatusEffects {
					if se.ID != effectID {
						updatedEffects = append(updatedEffects, se)
					}
				}
				combatSession.Combatants[i].StatusEffects = updatedEffects
				err := saveCombatState(ctx, db, combatSession)
				if err != nil {
					return err
				}
				return nil
			}
		}
	}

	return db.RemoveStatusEffect(ctx, database.RemoveStatusEffectParams{
		ID:          effectID,
		CharacterID: characterID,
	})
}
