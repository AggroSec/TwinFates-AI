package game

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func deathSession() *CombatSession {
	return &CombatSession{Combatants: []Combatant{
		{ID: uuid.New(), Name: "Alphonse", Type: "player", HP: 10, WP: 3, IsAlive: true},
		{ID: uuid.New(), Name: "Shadow Lurker", Type: "npc", HP: 5, WP: 2, IsAlive: true},
		{ID: uuid.New(), Name: "Twisted Priest", Type: "npc", HP: 30, IsAlive: true},
	}}
}

func TestDamageKillsNPCAtZero(t *testing.T) {
	s := deathSession()
	out, err := damageCombatant(s, 1, 8, "hp")
	if err != nil {
		t.Fatal(err)
	}
	if s.Combatants[1].HP != 0 || s.Combatants[1].IsAlive || !out.Killed || out.EnemiesAlive != 1 {
		t.Errorf("lurker = %+v, outcome %+v; want HP 0, dead, 1 enemy left", s.Combatants[1], out)
	}
	if _, err := damageCombatant(s, 1, 3, "hp"); err == nil || !strings.Contains(err.Error(), "already dead") {
		t.Errorf("hitting the dead lurker: err = %v, want already dead", err)
	}
	out, _ = damageCombatant(s, 2, 30, "hp")
	if !out.Killed || out.EnemiesAlive != 0 {
		t.Errorf("last enemy: outcome %+v, want killed with 0 left", out)
	}
}

func TestDamageKillsPlayerAtZero(t *testing.T) {
	s := deathSession()
	out, _ := damageCombatant(s, 0, 50, "hp")
	if s.Combatants[0].HP != 0 || s.Combatants[0].IsAlive || !out.Killed || !out.IsPlayer || out.PartyAlive != 0 || out.EnemiesAlive != 2 {
		t.Errorf("player = %+v, outcome %+v; want HP 0, dead, no party left, 2 enemies", s.Combatants[0], out)
	}
	if _, err := damageCombatant(s, 0, 5, "hp"); err == nil {
		t.Error("hitting a dead player was accepted")
	}
}

func TestDamageWPStopsAtZero(t *testing.T) {
	s := deathSession()
	if _, err := damageCombatant(s, 0, 5, "wp"); err != nil || s.Combatants[0].WP != 0 || !s.Combatants[0].IsAlive {
		t.Errorf("WP = %d, alive %v, err %v; want WP 0 and still alive", s.Combatants[0].WP, s.Combatants[0].IsAlive, err)
	}
}

func TestSetUpNPC(t *testing.T) {
	cases := []struct {
		in          Combatant
		maxAP, ceil int
	}{
		{Combatant{AP: 2, MaxAP: 2, OvercapAP: 0}, 2, 2}, // mindless lurker: refills to 2
		{Combatant{AP: 4, MaxAP: 4, OvercapAP: 3}, 4, 7}, // priest banks up to 3 extra
		{Combatant{AP: 3}, 3, 3},                         // no max_ap given
		{Combatant{}, 1, 1},                              // nothing given
		{Combatant{MaxAP: 2, OvercapAP: -5}, 2, 2},       // negative overcap ignored
	}
	for _, c := range cases {
		npc := c.in
		npc.Type = "player" // whatever the DM sent
		setUpNPC(&npc)
		if npc.Type != "npc" || npc.MaxAP != c.maxAP || npc.OvercapAP != c.ceil {
			t.Errorf("setUpNPC(%+v) = type %q, max %d, ceiling %d; want npc, %d, %d", c.in, npc.Type, npc.MaxAP, npc.OvercapAP, c.maxAP, c.ceil)
		}
	}
}

// A lurker with no banked AP gets its full AP back each round, even in an old
// session whose ceiling was stored below its max.
func TestStartTurnRefillsNPCAP(t *testing.T) {
	id := uuid.New()
	s := &CombatSession{Round: 2, CurrentTurn: id, Combatants: []Combatant{{ID: id, Type: "npc", AP: 0, MaxAP: 2, OvercapAP: 0, IsAlive: true}}}
	StartTurn(s)
	if s.Combatants[0].AP != 2 {
		t.Errorf("AP = %d, want 2", s.Combatants[0].AP)
	}
}
