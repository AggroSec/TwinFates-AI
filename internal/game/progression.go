package game

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

// Server-owned stat changes: spending earned points and permanent story
// consequences. The DM names what changes; the server checks the rules,
// applies the numbers and keeps HP/WP in step.

const (
	// CreationStatPoints and CreationTalentPoints are what a new character
	// starts with, to spend during character creation.
	CreationStatPoints   = 10
	CreationTalentPoints = 1
	// StoryChangeCap is the most one story change may move a single stat.
	StoryChangeCap = 2
	// minBaseStat is the lowest a base stat can be pushed by a story change.
	minBaseStat = 1
)

// StatDelta is an amount to add to each base stat (negative lowers it).
type StatDelta struct {
	Strength  int `json:"strength,omitempty"`
	Dexterity int `json:"dexterity,omitempty"`
	Fortitude int `json:"fortitude,omitempty"`
	Willpower int `json:"willpower,omitempty"`
	Alacrity  int `json:"alacrity,omitempty"`
	Wisdom    int `json:"wisdom,omitempty"`
}

// statField pairs a stat's short label with its value in a delta and a pointer
// to it on a character, so checks and logs can walk every stat in one order.
type statField struct {
	Label string
	Delta int
	Base  *int32
}

func (d StatDelta) fields(c *database.Character) []statField {
	return []statField{
		{"STR", d.Strength, &c.Strength},
		{"DEX", d.Dexterity, &c.Dexterity},
		{"FOR", d.Fortitude, &c.Fortitude},
		{"WIL", d.Willpower, &c.Willpower},
		{"ALC", d.Alacrity, &c.Alacrity},
		{"WIS", d.Wisdom, &c.Wisdom},
	}
}

// Total is the sum of all six amounts.
func (d StatDelta) Total() int {
	return d.Strength + d.Dexterity + d.Fortitude + d.Willpower + d.Alacrity + d.Wisdom
}

// IsZero reports whether no stat changes.
func (d StatDelta) IsZero() bool { return d == StatDelta{} }

// StatChange is one stat moved by a change, for the log line.
type StatChange struct {
	Label         string
	Before, After int
}

// StatChangeResult is a character before and after a server-owned change.
type StatChangeResult struct {
	Before, After database.Character
	Changes       []StatChange
}

// CheckAllocation validates spending earned stat points: every amount is 0
// or more, at least one point is spent, and no more than are available.
func CheckAllocation(d StatDelta, available int) error {
	var c database.Character
	for _, f := range d.fields(&c) {
		if f.Delta < 0 {
			return fmt.Errorf("stat points only add to a stat; %s is %d. Permanent losses from the story go through apply_story_change", f.Label, f.Delta)
		}
	}
	total := d.Total()
	if total < 1 {
		return fmt.Errorf("give at least one stat point")
	}
	if total > available {
		return fmt.Errorf("that spends %d stat points but only %d are available; ask the player to choose again", total, available)
	}
	return nil
}

// CheckStoryChange validates a permanent story change to a character's base
// stats: a reason, at least one stat moved, no stat moved by more than
// StoryChangeCap, and none pushed below minBaseStat.
func CheckStoryChange(c database.Character, d StatDelta, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("give the story reason for the change (it is shown to the player)")
	}
	if d.IsZero() {
		return fmt.Errorf("change at least one stat")
	}
	for _, f := range d.fields(&c) {
		if f.Delta > StoryChangeCap || f.Delta < -StoryChangeCap {
			return fmt.Errorf("one story change moves a stat by at most %d; %s is %+d. Call it again for a bigger consequence", StoryChangeCap, f.Label, f.Delta)
		}
		if f.Delta < 0 && int(*f.Base)+f.Delta < minBaseStat {
			return fmt.Errorf("%s would drop to %d; a base stat can't go below %d", f.Label, int(*f.Base)+f.Delta, minBaseStat)
		}
	}
	return nil
}

// addStats adds d to c's base stats and lists what moved.
func addStats(c *database.Character, d StatDelta) []StatChange {
	var changes []StatChange
	for _, f := range d.fields(c) {
		if f.Delta == 0 {
			continue
		}
		before := int(*f.Base)
		*f.Base += int32(f.Delta)
		changes = append(changes, StatChange{f.Label, before, int(*f.Base)})
	}
	return changes
}

// SyncPools re-derives max HP, WP, AP and overcap from the character's stats,
// level and gear. Current HP and WP move by the same amount their max moved,
// then are kept within the new max. A living character never drops to 0 this
// way: losing gear or a stat doesn't kill.
func SyncPools(c *database.Character) error {
	var inventory []Item
	if len(c.Inventory) > 0 {
		if err := json.Unmarshal(c.Inventory, &inventory); err != nil {
			return fmt.Errorf("failed to unmarshal inventory: %w", err)
		}
	}
	var slots EquippedSlots
	if c.EquippedSlots.Valid {
		if err := json.Unmarshal(c.EquippedSlots.RawMessage, &slots); err != nil {
			return fmt.Errorf("failed to unmarshal equipped slots: %w", err)
		}
	}
	derived := DeriveCharacterStats(
		int(c.Strength), int(c.Dexterity), int(c.Fortitude),
		int(c.Willpower), int(c.Alacrity), int(c.Wisdom),
		int(c.Level), inventory, slots,
	)
	c.CurrentHp = shiftPool(c.CurrentHp, c.MaxHp, int32(derived.MaxHP))
	c.CurrentWp = shiftPool(c.CurrentWp, c.MaxWp, int32(derived.MaxWP))
	c.MaxHp = int32(derived.MaxHP)
	c.MaxWp = int32(derived.MaxWP)
	c.MaxAp = int32(derived.MaxAP)
	c.OvercapAp = int32(derived.OvercapAP)
	return nil
}

// shiftPool moves current by the change from oldMax to newMax, kept within
// [1, newMax] when current was above 0, and at 0 when it was 0.
func shiftPool(current, oldMax, newMax int32) int32 {
	if current <= 0 {
		return current
	}
	return max(min(current+newMax-oldMax, newMax), 1)
}

// FillPools sets current HP and WP to their max (a finished new character).
func FillPools(c *database.Character) {
	c.CurrentHp, c.CurrentWp = c.MaxHp, c.MaxWp
}

// SaveCharacter writes every editable column of c.
func SaveCharacter(ctx context.Context, db *database.Queries, c database.Character) error {
	_, err := db.UpdateCharacter(ctx, database.UpdateCharacterParams{
		ID:                    c.ID,
		Name:                  c.Name,
		Race:                  c.Race,
		Class:                 c.Class,
		Level:                 c.Level,
		DrivingFate:           c.DrivingFate,
		BindingFate:           c.BindingFate,
		Strength:              c.Strength,
		Dexterity:             c.Dexterity,
		Fortitude:             c.Fortitude,
		Willpower:             c.Willpower,
		Alacrity:              c.Alacrity,
		Wisdom:                c.Wisdom,
		CurrentHp:             c.CurrentHp,
		MaxHp:                 c.MaxHp,
		CurrentWp:             c.CurrentWp,
		MaxWp:                 c.MaxWp,
		ActionPoints:          c.ActionPoints,
		MaxAp:                 c.MaxAp,
		OvercapAp:             c.OvercapAp,
		TalentPointsAvailable: c.TalentPointsAvailable,
		TalentsInvested:       c.TalentsInvested,
		EquippedSlots:         c.EquippedSlots,
		Inventory:             c.Inventory,
		StatPointsAvailable:   c.StatPointsAvailable,
	})
	if err != nil {
		return fmt.Errorf("failed to save character: %w", err)
	}
	return nil
}

// ResyncCharacterPools re-derives a saved character's pools (after a gear
// change) and saves them.
func ResyncCharacterPools(ctx context.Context, db *database.Queries, characterID uuid.UUID) (StatChangeResult, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return StatChangeResult{}, fmt.Errorf("failed to get character: %w", err)
	}
	before := c
	if err := SyncPools(&c); err != nil {
		return StatChangeResult{}, err
	}
	if err := SaveCharacter(ctx, db, c); err != nil {
		return StatChangeResult{}, err
	}
	return StatChangeResult{Before: before, After: c}, nil
}

// AllocateStatPoints spends earned stat points on base stats.
func AllocateStatPoints(ctx context.Context, db *database.Queries, characterID uuid.UUID, d StatDelta) (StatChangeResult, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return StatChangeResult{}, fmt.Errorf("failed to get character: %w", err)
	}
	if err := CheckAllocation(d, int(c.StatPointsAvailable)); err != nil {
		return StatChangeResult{}, err
	}
	before := c
	changes := addStats(&c, d)
	c.StatPointsAvailable -= int32(d.Total())
	if err := SyncPools(&c); err != nil {
		return StatChangeResult{}, err
	}
	if err := SaveCharacter(ctx, db, c); err != nil {
		return StatChangeResult{}, err
	}
	return StatChangeResult{Before: before, After: c, Changes: changes}, nil
}

// ApplyStoryChange applies a permanent, story-driven change to base stats.
func ApplyStoryChange(ctx context.Context, db *database.Queries, characterID uuid.UUID, d StatDelta, reason string) (StatChangeResult, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return StatChangeResult{}, fmt.Errorf("failed to get character: %w", err)
	}
	if err := CheckStoryChange(c, d, reason); err != nil {
		return StatChangeResult{}, err
	}
	before := c
	changes := addStats(&c, d)
	if err := SyncPools(&c); err != nil {
		return StatChangeResult{}, err
	}
	if err := SaveCharacter(ctx, db, c); err != nil {
		return StatChangeResult{}, err
	}
	return StatChangeResult{Before: before, After: c, Changes: changes}, nil
}

// ClassBranches lists the talent branches of a class: its data files.
func ClassBranches(dataDir, class string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dataDir, "classes", strings.ToLower(class)))
	if err != nil {
		return nil, fmt.Errorf("unknown class %q", class)
	}
	var branches []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			branches = append(branches, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	return branches, nil
}

// TalentResult is a talent investment and the skills it unlocked.
type TalentResult struct {
	Character database.Character
	Branch    string
	Points    int // points now in the branch
	Unlocked  []string
}

// InvestTalentPoints spends talent points in one branch of the character's
// class and reports the skills that became available.
func InvestTalentPoints(ctx context.Context, db *database.Queries, dataDir string, characterID uuid.UUID, branch string, points int) (TalentResult, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return TalentResult{}, fmt.Errorf("failed to get character: %w", err)
	}
	branches, err := ClassBranches(dataDir, c.Class)
	if err != nil {
		return TalentResult{}, err
	}
	branch = strings.ToLower(strings.TrimSpace(branch))
	if !slices.Contains(branches, branch) {
		return TalentResult{}, fmt.Errorf("%s has no %q branch; choose one of: %s", c.Class, branch, strings.Join(branches, ", "))
	}
	if points < 1 {
		return TalentResult{}, fmt.Errorf("invest at least one talent point")
	}
	if points > int(c.TalentPointsAvailable) {
		return TalentResult{}, fmt.Errorf("that invests %d talent points but only %d are available", points, c.TalentPointsAvailable)
	}

	var talents []TalentInvestment
	if len(c.TalentsInvested) > 0 {
		if err := json.Unmarshal(c.TalentsInvested, &talents); err != nil {
			return TalentResult{}, fmt.Errorf("failed to unmarshal talents: %w", err)
		}
	}
	talents, before, after := addTalent(talents, branch, points)

	data, err := LoadClassBranch(dataDir, c.Class, branch)
	if err != nil {
		return TalentResult{}, err
	}
	var unlocked []string
	for _, s := range data.Skills {
		if s.LevelRequired > before && s.LevelRequired <= after {
			unlocked = append(unlocked, s.Name)
		}
	}

	c.TalentsInvested, err = json.Marshal(talents)
	if err != nil {
		return TalentResult{}, fmt.Errorf("failed to marshal talents: %w", err)
	}
	c.TalentPointsAvailable -= int32(points)
	if err := SaveCharacter(ctx, db, c); err != nil {
		return TalentResult{}, err
	}
	return TalentResult{Character: c, Branch: branch, Points: after, Unlocked: unlocked}, nil
}

// addTalent adds points to a branch (creating it) and returns the branch's
// points before and after.
func addTalent(talents []TalentInvestment, branch string, points int) ([]TalentInvestment, int, int) {
	for i := range talents {
		if talents[i].Branch == branch {
			before := talents[i].Points
			talents[i].Points += points
			return talents, before, talents[i].Points
		}
	}
	return append(talents, TalentInvestment{Branch: branch, Points: points}), 0, points
}
