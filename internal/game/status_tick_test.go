package game

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTickEffects(t *testing.T) {
	se := func(name string, d int) StatusEffect {
		return StatusEffect{ID: uuid.New(), Effect: name, Duration: d, IsActive: true}
	}
	kept, expired := tickEffects([]StatusEffect{se("defensive_stance", 1), se("burning", 4), se("exhausted", 9999), se("ember_blessing", 0)})

	if strings.Join(expired, ",") != "defensive_stance,ember_blessing" {
		t.Errorf("expired = %v, want defensive_stance (1→0) and ember_blessing (0, never valid)", expired)
	}
	if len(kept) != 2 || kept[0].Effect != "burning" || kept[0].Duration != 3 || kept[1].Duration != 9998 {
		t.Errorf("kept = %+v, want burning at 3 and exhausted at 9998", kept)
	}
}

// A duration-4 Burning on a target deals damage on 3 of its turns: each turn
// start counts it down, and it expires at the fourth.
func TestBurningCoversThreeTurns(t *testing.T) {
	effects := []StatusEffect{{ID: uuid.New(), Effect: "burning", Duration: 4, IsActive: true}}
	turnsActive := 0
	for turn := 1; turn <= 5; turn++ {
		var expired []string
		effects, expired = tickEffects(effects)
		if len(effects) == 1 {
			turnsActive++
		}
		if len(expired) == 1 && turn != 4 {
			t.Fatalf("expired at turn %d, want turn 4", turn)
		}
	}
	if turnsActive != 3 {
		t.Errorf("active on %d turns, want 3", turnsActive)
	}
}

func TestTurnStartReport(t *testing.T) {
	id := uuid.New()
	r := TurnStartReport{CombatantID: id, Name: "Shadow Lurker", Expired: []string{"defensive_stance"},
		Remaining: []StatusEffect{{Effect: "burning", Duration: 2}, {Effect: "burning", Duration: 2}}}
	got := r.String()
	for _, want := range []string{"Start of Shadow Lurker's turn", "expired and removed (do not apply them this turn): defensive_stance", "burning ×2 (2 left)"} {
		if !strings.Contains(got, want) {
			t.Errorf("report %q is missing %q", got, want)
		}
	}
	if got := (TurnStartReport{CombatantID: id, Name: "Alphonse"}).String(); !strings.HasSuffix(got, "Status effects: none.") {
		t.Errorf("empty report = %q", got)
	}
}

func TestApplyStatusEffectRejectsDurationBelowOne(t *testing.T) {
	for _, d := range []int{0, -1} {
		// rejected before the database is touched, so a nil db is fine
		if _, err := ApplyStatusEffect(context.Background(), nil, uuid.New(), "ember_blessing", d, false, "", 0, nil); err == nil || !strings.Contains(err.Error(), "9999") {
			t.Errorf("duration %d: err = %v, want a rejection that mentions 9999", d, err)
		}
	}
}
