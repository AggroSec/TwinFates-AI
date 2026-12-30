package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeEffectName(t *testing.T) {
	for _, in := range []string{"etched_rune", "Etched Rune", " etched-rune ", "ETCHED_RUNE"} {
		if got := NormalizeEffectName(in); got != "etched_rune" {
			t.Errorf("NormalizeEffectName(%q) = %q, want etched_rune", in, got)
		}
	}
}

func TestGroupCountDescribeEffects(t *testing.T) {
	se := func(name string, d int) StatusEffect {
		return StatusEffect{ID: uuid.New(), Effect: name, Duration: d, IsActive: true}
	}
	effects := []StatusEffect{se("etched_rune", 10), se("ward", 3), se("etched_rune", 9), se("Etched Rune", 8)}

	groups := GroupEffects(effects)
	if len(groups) != 2 || groups[0].Effect != "etched_rune" || len(groups[0].Stacks) != 3 || groups[1].Effect != "ward" {
		t.Fatalf("GroupEffects = %+v, want etched_rune ×3 then ward ×1", groups)
	}
	if n := CountEffect(effects, "Etched Rune"); n != 3 {
		t.Errorf("CountEffect = %d, want 3", n)
	}
	if n := CountEffect(effects, "blood_rune"); n != 0 {
		t.Errorf("CountEffect of a missing effect = %d, want 0", n)
	}
	if got := DescribeEffects(effects); got != "etched_rune ×3, ward ×1" {
		t.Errorf("DescribeEffects = %q", got)
	}
	if got := DescribeEffects(nil); got != "none" {
		t.Errorf("DescribeEffects(nil) = %q, want none", got)
	}
}

func TestDrainStacks(t *testing.T) {
	shield := StatusEffect{ID: uuid.New(), Effect: "spirit_shield", Value: 7, IsActive: true}
	rune := StatusEffect{ID: uuid.New(), Effect: "etched_rune", IsActive: true}

	kept, emptied, changed, left := drainStacks([]StatusEffect{rune, shield}, "spirit_shield", 4)
	if left != 3 || len(emptied) != 0 || changed[shield.ID] != 3 || len(kept) != 2 {
		t.Fatalf("partial drain: left=%d emptied=%v changed=%v kept=%d, want 3 left, shield at 3, both kept", left, emptied, changed, len(kept))
	}

	kept, emptied, _, left = drainStacks([]StatusEffect{rune, shield}, "Spirit Shield", 7)
	if left != 0 || len(emptied) != 1 || emptied[0] != shield.ID || len(kept) != 1 || kept[0].ID != rune.ID {
		t.Fatalf("full drain: left=%d emptied=%v kept=%v, want the shield removed and the rune kept", left, emptied, kept)
	}

	if got := EffectValue([]StatusEffect{rune, shield}, "spirit_shield"); got != 7 {
		t.Errorf("EffectValue = %d, want 7", got)
	}
}
