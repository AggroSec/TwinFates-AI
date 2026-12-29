package game

import (
	"strings"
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

func TestCheckTurn(t *testing.T) {
	grias, varrick := uuid.New(), uuid.New()
	session := CombatSession{
		CurrentTurn: varrick,
		Combatants: []Combatant{
			{ID: grias, Name: "Grias"},
			{ID: varrick, Name: "Varrick"},
		},
	}

	if err := CheckTurn(session, varrick); err != nil {
		t.Errorf("current combatant was rejected: %v", err)
	}

	err := CheckTurn(session, grias)
	if err == nil {
		t.Fatal("expected an error for the combatant whose turn it isn't")
	}
	for _, want := range []string{"not Grias's turn", "it is Varrick's turn", varrick.String(), "end Varrick's turn first"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q is missing %q", err, want)
		}
	}

	if err := CheckTurn(session, uuid.Nil); err == nil {
		t.Error("a missing combatant_id (uuid.Nil) should be rejected")
	}

	stranger := uuid.New()
	err = CheckTurn(session, stranger)
	if err == nil || !strings.Contains(err.Error(), "not "+stranger.String()+"'s turn") {
		t.Errorf("an unknown combatant should be rejected and shown by ID, got %v", err)
	}
}
