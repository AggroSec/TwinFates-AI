package game

import (
	"fmt"

	"github.com/google/uuid"
)

// PartyContains reports whether characterID is a member of the party.
func PartyContains(party []PartyMember, characterID uuid.UUID) bool {
	for _, member := range party {
		if member.CharacterID == characterID {
			return true
		}
	}
	return false
}

// SessionHasCombatant reports whether entityID is a combatant (player or NPC) in the session.
func SessionHasCombatant(session CombatSession, entityID uuid.UUID) bool {
	for _, c := range session.Combatants {
		if c.ID == entityID {
			return true
		}
	}
	return false
}

// CheckTurn returns an error unless it is combatantID's turn. The message names
// whose turn it actually is, so the DM can correct itself instead of guessing.
func CheckTurn(session CombatSession, combatantID uuid.UUID) error {
	if combatantID == session.CurrentTurn {
		return nil
	}
	current := combatantName(session, session.CurrentTurn)
	return fmt.Errorf("it is not %s's turn — it is %s's turn (combatant_id %v). Resolve or end %s's turn first",
		combatantName(session, combatantID), current, session.CurrentTurn, current)
}

// combatantName returns the combatant's name, or its ID if it isn't in the session.
func combatantName(session CombatSession, id uuid.UUID) string {
	for _, c := range session.Combatants {
		if c.ID == id {
			return c.Name
		}
	}
	return id.String()
}
