package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

// Character creation, checked by the server: the DM sets identity (name,
// race, class, fates) through update_character; fates bring their stat
// changes with them; the starting stat and talent points are spent through
// the same tools as a level-up.

// IdentityUpdate is what update_character may set during character creation.
type IdentityUpdate struct {
	Name        *string `json:"name,omitempty"`
	Race        *string `json:"race,omitempty"`
	Class       *string `json:"class,omitempty"`
	DrivingFate *string `json:"driving_fate,omitempty"`
	BindingFate *string `json:"binding_fate,omitempty"`
}

// identityFields are the update_character arguments IdentityUpdate covers.
var identityFields = map[string]bool{
	"character_id": true, "name": true, "race": true, "class": true,
	"driving_fate": true, "binding_fate": true,
}

// CheckIdentityFields refuses update_character arguments outside identity,
// naming the tool that owns each.
func CheckIdentityFields(args map[string]json.RawMessage) error {
	var refused []string
	for k := range args {
		if !identityFields[k] {
			refused = append(refused, k)
		}
	}
	if len(refused) == 0 {
		return nil
	}
	return fmt.Errorf("update_character only sets name, race, class, driving_fate and binding_fate; it can't set %s. "+
		"Stats: spend the starting points with allocate_stat_points (fate stat changes are applied by the server). "+
		"Talents: use invest_talent_points. HP, WP and AP are derived by the server",
		strings.Join(slices.Sorted(slices.Values(refused)), ", "))
}

// ClassDomain is the fate domain a class draws from.
func ClassDomain(class string) string {
	switch strings.ToLower(class) {
	case "seer":
		return "magical"
	case "runeblade":
		return "hybrid"
	default:
		return "physical"
	}
}

// FindFate finds a fate of the given type ("driving" or "binding") in a
// domain, by ID or name (case ignored).
func FindFate(dataDir, domain, fateType, nameOrID string) (Fate, error) {
	fates, err := LoadFatesForDomain(dataDir, domain)
	if err != nil {
		return Fate{}, err
	}
	want := strings.ToLower(strings.TrimSpace(nameOrID))
	var options []string
	for _, f := range fates {
		if f.Type != fateType {
			continue
		}
		options = append(options, f.Name)
		if strings.ToLower(f.ID) == want || strings.ToLower(f.Name) == want {
			return f, nil
		}
	}
	return Fate{}, fmt.Errorf("%q is not a %s fate of the %s domain; choose one of: %s",
		nameOrID, fateType, domain, strings.Join(options, ", "))
}

// UpdateIdentity applies an identity update during character creation.
// A fate can be set once; setting it applies its stat changes. The class
// can't change once a fate is set, since the fates belong to its domain.
func UpdateIdentity(ctx context.Context, db *database.Queries, dataDir string, characterID uuid.UUID, req IdentityUpdate) (StatChangeResult, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return StatChangeResult{}, fmt.Errorf("failed to get character: %w", err)
	}
	before := c
	if req.Name != nil {
		c.Name = strings.TrimSpace(*req.Name)
	}
	if req.Race != nil {
		c.Race = strings.TrimSpace(*req.Race)
	}
	if req.Class != nil {
		class := strings.ToLower(strings.TrimSpace(*req.Class))
		if _, err := ClassBranches(dataDir, class); err != nil {
			return StatChangeResult{}, fmt.Errorf("unknown class %q; choose warrior, runeblade or seer", *req.Class)
		}
		if class != strings.ToLower(c.Class) && (c.DrivingFate != "" || c.BindingFate != "") {
			return StatChangeResult{}, fmt.Errorf("the class can't change after a fate is chosen (fates belong to the class's domain)")
		}
		c.Class = class
	}

	var changes []StatChange
	for _, f := range []struct {
		kind  string
		value *string
		slot  *string
	}{
		{"driving", req.DrivingFate, &c.DrivingFate},
		{"binding", req.BindingFate, &c.BindingFate},
	} {
		if f.value == nil {
			continue
		}
		fate, err := FindFate(dataDir, ClassDomain(c.Class), f.kind, *f.value)
		if err != nil {
			return StatChangeResult{}, err
		}
		if *f.slot != "" {
			if strings.EqualFold(*f.slot, fate.Name) {
				continue // already set: nothing to apply again
			}
			return StatChangeResult{}, fmt.Errorf("the %s fate is already %s and is locked", f.kind, *f.slot)
		}
		*f.slot = fate.Name
		changes = append(changes, addStats(&c, fate.StatChanges)...)
	}

	if err := SyncPools(&c); err != nil {
		return StatChangeResult{}, err
	}
	if err := SaveCharacter(ctx, db, c); err != nil {
		return StatChangeResult{}, err
	}
	return StatChangeResult{Before: before, After: c, Changes: changes}, nil
}

// CreationMissing lists what a character still needs before character
// creation can finish; empty when it is done.
func CreationMissing(c database.Character) []string {
	var missing []string
	if strings.TrimSpace(c.Race) == "" {
		missing = append(missing, "a race")
	}
	if c.DrivingFate == "" {
		missing = append(missing, "a driving fate")
	}
	if c.BindingFate == "" {
		missing = append(missing, "a binding fate")
	}
	if c.StatPointsAvailable > 0 {
		missing = append(missing, fmt.Sprintf("%d unspent stat point(s) (allocate_stat_points)", c.StatPointsAvailable))
	}
	var talents []TalentInvestment
	_ = json.Unmarshal(c.TalentsInvested, &talents)
	base := false
	for _, t := range talents {
		if t.Branch == "base" && t.Points > 0 {
			base = true
		}
	}
	if !base {
		missing = append(missing, "1 talent point in the base branch (invest_talent_points)")
	} else if c.TalentPointsAvailable > 0 {
		missing = append(missing, fmt.Sprintf("%d unspent talent point(s) (invest_talent_points)", c.TalentPointsAvailable))
	}
	return missing
}

// FinishCreation checks a character is complete and, if so, derives its
// pools and fills HP and WP. It returns what is missing otherwise.
func FinishCreation(ctx context.Context, db *database.Queries, characterID uuid.UUID) ([]string, error) {
	c, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return nil, fmt.Errorf("failed to get character: %w", err)
	}
	if missing := CreationMissing(c); len(missing) > 0 {
		return missing, nil
	}
	if err := SyncPools(&c); err != nil {
		return nil, err
	}
	FillPools(&c)
	return nil, SaveCharacter(ctx, db, c)
}
