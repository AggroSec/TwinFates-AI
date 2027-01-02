package game

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/database"
)

const testDataDir = "../../data"

func TestCheckAllocation(t *testing.T) {
	cases := []struct {
		name      string
		d         StatDelta
		available int
		wantErr   string
	}{
		{"valid split", StatDelta{Strength: 3, Fortitude: 2}, 5, ""},
		{"part of the points", StatDelta{Wisdom: 1}, 5, ""},
		{"overspend", StatDelta{Strength: 6}, 5, "only 5 are available"},
		{"nothing", StatDelta{}, 5, "at least one"},
		{"negative", StatDelta{Strength: 6, Dexterity: -1}, 5, "only add"},
		{"none left", StatDelta{Strength: 1}, 0, "only 0 are available"},
	}
	for _, c := range cases {
		err := CheckAllocation(c.d, c.available)
		checkErr(t, c.name, err, c.wantErr)
	}
}

func TestCheckStoryChange(t *testing.T) {
	char := database.Character{Strength: 12, Dexterity: 10, Fortitude: 10, Willpower: 10, Alacrity: 10, Wisdom: 2}
	cases := []struct {
		name    string
		d       StatDelta
		reason  string
		wantErr string
	}{
		{"curse", StatDelta{Wisdom: -1}, "Hexed by the Marsh Witch", ""},
		{"blessing at the cap", StatDelta{Fortitude: 2, Willpower: -2}, "Shrine", ""},
		{"no reason", StatDelta{Wisdom: -1}, "  ", "reason"},
		{"no change", StatDelta{}, "Witch", "at least one"},
		{"over the cap", StatDelta{Strength: 3}, "Witch", "at most 2"},
		{"under the cap", StatDelta{Strength: -3}, "Witch", "at most 2"},
		{"below the floor", StatDelta{Wisdom: -2}, "Witch", "can't go below 1"},
	}
	for _, c := range cases {
		checkErr(t, c.name, CheckStoryChange(char, c.d, c.reason), c.wantErr)
	}
}

func checkErr(t *testing.T, name string, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: error %v, want it to contain %q", name, err, want)
	}
}

func TestShiftPool(t *testing.T) {
	cases := []struct{ current, oldMax, newMax, want int32 }{
		{40, 60, 65, 45},  // max up: current up by the same
		{60, 60, 55, 55},  // max down: current down, within max
		{3, 60, 50, 1},    // a living character isn't killed by losing max
		{0, 60, 65, 0},    // a dead one stays dead
		{100, 56, 56, 56}, // over max (old default rows) is capped
	}
	for _, c := range cases {
		if got := shiftPool(c.current, c.oldMax, c.newMax); got != c.want {
			t.Errorf("shiftPool(%d, %d, %d) = %d, want %d", c.current, c.oldMax, c.newMax, got, c.want)
		}
	}
}

func TestSyncPoolsFollowsStatsAndGear(t *testing.T) {
	inv, _ := json.Marshal([]Item{{ID: "ring", Fortitude: 5}})
	slots, _ := json.Marshal(EquippedSlots{Accessory1: "ring"})
	c := database.Character{Level: 3, Fortitude: 10, Willpower: 10, Dexterity: 10, Wisdom: 10, Inventory: inv}
	c.EquippedSlots.RawMessage, c.EquippedSlots.Valid = slots, true
	c.MaxHp, c.CurrentHp = int32(DeriveMaxHP(10, 3, Item{})), 30
	c.MaxWp, c.CurrentWp = int32(DeriveMaxWP(10, 3, Item{})), 20
	if err := SyncPools(&c); err != nil {
		t.Fatal(err)
	}
	wantMax := int32(DeriveMaxHP(10, 3, Item{Fortitude: 5}))
	if c.MaxHp != wantMax || c.CurrentHp != 30+wantMax-int32(DeriveMaxHP(10, 3, Item{})) {
		t.Errorf("HP %d/%d, want current raised with max %d", c.CurrentHp, c.MaxHp, wantMax)
	}
	if c.CurrentWp != 20 {
		t.Errorf("WP moved to %d with no WP change", c.CurrentWp)
	}
}

func TestAddTalent(t *testing.T) {
	talents, before, after := addTalent([]TalentInvestment{{Branch: "base", Points: 1}}, "lightning", 1)
	if before != 0 || after != 1 || len(talents) != 2 {
		t.Errorf("new branch: %v %d→%d", talents, before, after)
	}
	talents, before, after = addTalent(talents, "lightning", 2)
	if before != 1 || after != 3 || talents[1].Points != 3 {
		t.Errorf("existing branch: %v %d→%d", talents, before, after)
	}
}

func TestClassBranches(t *testing.T) {
	branches, err := ClassBranches(testDataDir, "Runeblade")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(branches, ",") != "base,blood,lightning" {
		t.Errorf("branches %v", branches)
	}
	if _, err := ClassBranches(testDataDir, "bard"); err == nil {
		t.Error("unknown class accepted")
	}
}

// Every fate's stat_changes must say what its effect text says.
func TestFateStatChangesMatchEffect(t *testing.T) {
	fates, err := LoadAllFates(testDataDir)
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{"STR": "Strength", "DEX": "Dexterity", "FOR": "Fortitude", "WIL": "Willpower", "ALC": "Alacrity", "WIS": "Wisdom"}
	for _, f := range fates {
		if f.StatChanges.IsZero() {
			t.Errorf("%s has no stat_changes", f.ID)
		}
		var c database.Character
		for _, field := range f.StatChanges.fields(&c) {
			if field.Delta == 0 {
				continue
			}
			want := labels[field.Label]
			text := fmt.Sprintf("%+d %s", field.Delta, want)
			if !strings.Contains(f.Effect, text) {
				t.Errorf("%s: effect %q doesn't say %q", f.ID, f.Effect, text)
			}
		}
	}
}

func TestFindFate(t *testing.T) {
	f, err := FindFate(testDataDir, "hybrid", "driving", "marked by war")
	if err != nil || f.Name != "Marked by War" {
		t.Fatalf("by name: %v %v", f.Name, err)
	}
	if f, err := FindFate(testDataDir, "hybrid", "binding", "hollow_victory"); err != nil || f.Name != "Hollow Victory" {
		t.Errorf("by id: %v %v", f.Name, err)
	}
	if _, err := FindFate(testDataDir, "hybrid", "binding", "Marked by War"); err == nil {
		t.Error("a driving fate was accepted as binding")
	}
	if _, err := FindFate(testDataDir, "hybrid", "driving", "Ironborn"); err == nil || !strings.Contains(err.Error(), "Thread Walker") {
		t.Errorf("another domain's fate: %v", err)
	}
	if _, err := FindFate(testDataDir, "hybrid", "driving", "Vengeance"); err == nil {
		t.Error("an invented fate was accepted")
	}
}

func TestCheckIdentityFields(t *testing.T) {
	ok := map[string]json.RawMessage{"character_id": nil, "race": nil, "driving_fate": nil}
	if err := CheckIdentityFields(ok); err != nil {
		t.Errorf("identity refused: %v", err)
	}
	bad := map[string]json.RawMessage{"character_id": nil, "strength": nil, "current_hp": nil}
	err := CheckIdentityFields(bad)
	if err == nil || !strings.Contains(err.Error(), "current_hp, strength") || !strings.Contains(err.Error(), "allocate_stat_points") {
		t.Errorf("stats accepted or unclear: %v", err)
	}
}

func TestCreationMissing(t *testing.T) {
	base, _ := json.Marshal([]TalentInvestment{{Branch: "base", Points: 1}})
	done := database.Character{Race: "Elf", DrivingFate: "Marked by War", BindingFate: "Hollow Victory", TalentsInvested: base}
	if m := CreationMissing(done); len(m) != 0 {
		t.Errorf("complete character missing %v", m)
	}
	fresh := database.Character{StatPointsAvailable: 10, TalentPointsAvailable: 1, TalentsInvested: []byte("[]")}
	m := strings.Join(CreationMissing(fresh), "; ")
	for _, want := range []string{"a race", "a driving fate", "a binding fate", "10 unspent stat point", "base branch"} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %q in %q", want, m)
		}
	}
}

func TestShortRestPool(t *testing.T) {
	cases := []struct{ current, maxPool, want int32 }{
		{20, 60, 40},  // half of what's missing
		{60, 60, 60},  // full stays full
		{100, 56, 56}, // over max (old rows) is brought within max
		{59, 60, 59},  // half of 1 rounds down
	}
	for _, c := range cases {
		if got := shortRestPool(c.current, c.maxPool); got != c.want {
			t.Errorf("shortRestPool(%d, %d) = %d, want %d", c.current, c.maxPool, got, c.want)
		}
	}
}
