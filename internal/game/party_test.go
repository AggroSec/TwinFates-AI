package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestPartyContains(t *testing.T) {
	member := uuid.New()
	party := []PartyMember{{CharacterID: member, UserID: uuid.New()}}

	tests := []struct {
		name  string
		party []PartyMember
		id    uuid.UUID
		want  bool
	}{
		{"member", party, member, true},
		{"stranger", party, uuid.New(), false},
		{"nil id", party, uuid.Nil, false},
		{"empty party", nil, member, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PartyContains(tt.party, tt.id); got != tt.want {
				t.Errorf("PartyContains() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSessionHasCombatant(t *testing.T) {
	player, npc := uuid.New(), uuid.New()
	session := CombatSession{Combatants: []Combatant{
		{ID: player, Type: "player"},
		{ID: npc, Type: "npc"},
	}}

	tests := []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"player", player, true},
		{"npc", npc, true},
		{"outsider", uuid.New(), false},
		{"nil id", uuid.Nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SessionHasCombatant(session, tt.id); got != tt.want {
				t.Errorf("SessionHasCombatant() = %v, want %v", got, tt.want)
			}
		})
	}
}
