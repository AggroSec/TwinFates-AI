package game

import "github.com/google/uuid"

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
