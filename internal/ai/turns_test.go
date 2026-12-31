package ai

import (
	"strings"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

func TestPlayerEndsTurn(t *testing.T) {
	ends := []string{
		"I end my turn.", // the web End turn button
		"end turn",
		"Ok I'm done",
		"I’m done for now", // curly apostrophe, as phones type it
		"I am done",
		"done",
		"Pass.",
		"I'll pass my turn",
		"Ending my turn here",
		"That's all for me",
	}
	for _, msg := range ends {
		if !PlayerEndsTurn(msg) {
			t.Errorf("PlayerEndsTurn(%q) = false, want true", msg)
		}
	}
	keeps := []string{
		"I want to etch runes 6 times",
		"I move in with a volt strike",
		"It’s still showing the lurkers turn.",
		"I pass the flask to the woman",
		"Is it my turn?",
		"I'm not done yet, I attack again",
	}
	for _, msg := range keeps {
		if PlayerEndsTurn(msg) {
			t.Errorf("PlayerEndsTurn(%q) = true, want false", msg)
		}
	}
}

// The DM ends enemy turns freely, but a player's only when the player asked.
func TestPlayerTurnEnd(t *testing.T) {
	player, npc := uuid.New(), uuid.New()
	session := game.CombatSession{Combatants: []game.Combatant{
		{ID: player, Name: "Alphonse", Type: "player"},
		{ID: npc, Name: "Shadow Lurker", Type: "npc"},
	}}

	if isPlayer, err := playerTurnEnd(session, npc, false); isPlayer || err != nil {
		t.Errorf("enemy turn: got (%v, %v), want (false, nil)", isPlayer, err)
	}
	if isPlayer, err := playerTurnEnd(session, player, true); !isPlayer || err != nil {
		t.Errorf("player asked: got (%v, %v), want (true, nil)", isPlayer, err)
	}
	isPlayer, err := playerTurnEnd(session, player, false)
	if !isPlayer || err == nil {
		t.Fatalf("player didn't ask: got (%v, %v), want a refusal", isPlayer, err)
	}
	if want := "only the player ends their own turn, and Alphonse hasn't said they're done"; !strings.Contains(err.Error(), want) {
		t.Errorf("refusal %q should say %q", err, want)
	}
}
