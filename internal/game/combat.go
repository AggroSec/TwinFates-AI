package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

// ActiveFight returns the campaign's active fight, or nil when there is none.
func ActiveFight(ctx context.Context, db *database.Queries, campaignID uuid.UUID) (*database.CombatSession, error) {
	fight, err := db.GetActiveCombatByCampaign(ctx, uuid.NullUUID{UUID: campaignID, Valid: true})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to check for an active fight: %w", err)
	}
	return &fight, nil
}

// CreateCombatSession starts a fight. A campaign has at most one active
// fight at a time: a second one is refused.
func CreateCombatSession(ctx context.Context, db *database.Queries, party []PartyMember, npcs []Combatant, campaignID *uuid.UUID) (CombatSession, error) {
	if campaignID != nil {
		fight, err := ActiveFight(ctx, db, *campaignID)
		if err != nil {
			return CombatSession{}, err
		}
		if fight != nil {
			return CombatSession{}, fmt.Errorf("a fight is already in progress in this campaign (round %d); it must end before another starts", fight.Round)
		}
	}
	var session CombatSession
	for _, member := range party {
		dbPlayer, err := db.GetCharacterByID(ctx, member.CharacterID)
		if err != nil {
			return CombatSession{}, err
		}

		// unmarshal inventory from DB
		var inventory []Item
		if len(dbPlayer.Inventory) > 0 {
			if err := json.Unmarshal(dbPlayer.Inventory, &inventory); err != nil {
				return CombatSession{}, err
			}
		}

		// unmarshal equipped slots from DB
		var equippedSlots EquippedSlots
		if dbPlayer.EquippedSlots.Valid {
			if err := json.Unmarshal(dbPlayer.EquippedSlots.RawMessage, &equippedSlots); err != nil {
				return CombatSession{}, err
			}
		}

		session.Combatants = append(session.Combatants, Combatant{
			ID:            dbPlayer.ID,
			Name:          dbPlayer.Name,
			Type:          "player",
			Level:         int(dbPlayer.Level),
			HP:            min(int(dbPlayer.CurrentHp), int(dbPlayer.MaxHp)),
			MaxHP:         int(dbPlayer.MaxHp),
			WP:            min(int(dbPlayer.CurrentWp), int(dbPlayer.MaxWp)),
			MaxWP:         int(dbPlayer.MaxWp),
			AP:            int(dbPlayer.MaxAp),
			MaxAP:         int(dbPlayer.MaxAp),
			OvercapAP:     int(dbPlayer.OvercapAp),
			Strength:      int(dbPlayer.Strength),
			Dexterity:     int(dbPlayer.Dexterity),
			Fortitude:     int(dbPlayer.Fortitude),
			Willpower:     int(dbPlayer.Willpower),
			Alacrity:      int(dbPlayer.Alacrity),
			Wisdom:        int(dbPlayer.Wisdom),
			IsAlive:       true,
			Inventory:     inventory,
			EquippedSlots: equippedSlots,
			IsDefending:   false,
		})
	}

	for _, npc := range npcs {
		npc.ID = uuid.New()
		setUpNPC(&npc)
		npc.IsAlive = true
		npc.StatusEffects = []StatusEffect{}
		npc.IsDefending = false
		npc.Level = 1
		session.Combatants = append(session.Combatants, npc)
	}

	//driving ac for each combatant
	for i, c := range session.Combatants {
		derivedAC := DeriveAC(c)
		session.Combatants[i].AC = derivedAC
	}

	session.TurnOrder, session.Combatants = RollInitiative(session.Combatants)
	session.CurrentTurn = session.TurnOrder[0]
	session.Status = "active"
	session.Round = 1

	turnOrderJSON, err := json.Marshal(session.TurnOrder)
	if err != nil {
		return CombatSession{}, err
	}

	combatantsJSON, err := json.Marshal(session.Combatants)
	if err != nil {
		return CombatSession{}, err
	}

	dbCombatSession, err := db.CreateCombatSession(ctx, database.CreateCombatSessionParams{
		CurrentTurn: session.CurrentTurn,
		TurnOrder:   turnOrderJSON,
		Combatants:  combatantsJSON,
		CampaignID:  campaignLink(campaignID),
	})
	if err != nil {
		return CombatSession{}, err
	}

	session.ID = dbCombatSession.ID
	session.CampaignID = dbCombatSession.CampaignID.UUID

	return session, nil
}

func GetActiveCombatSession(ctx context.Context, db *database.Queries, sessionID uuid.UUID) (CombatSession, error) {
	dbCombatSession, err := db.GetActiveCombatBySession(ctx, sessionID)
	if err != nil {
		return CombatSession{}, err
	}

	var session CombatSession
	err = json.Unmarshal(dbCombatSession.TurnOrder, &session.TurnOrder)
	if err != nil {
		return CombatSession{}, err
	}

	err = json.Unmarshal(dbCombatSession.Combatants, &session.Combatants)
	if err != nil {
		return CombatSession{}, err
	}

	session.ID = dbCombatSession.ID
	session.CurrentTurn = dbCombatSession.CurrentTurn
	session.Status = string(dbCombatSession.Status)
	session.Round = int(dbCombatSession.Round)
	session.CampaignID = dbCombatSession.CampaignID.UUID

	return session, nil
}

func AdvanceTurn(ctx context.Context, sessionID uuid.UUID, db *database.Queries) (CombatSession, TurnStartReport, error) {
	dbCombatSession, err := db.GetActiveCombatBySession(ctx, sessionID)
	if err != nil {
		return CombatSession{}, TurnStartReport{}, err
	}

	var session CombatSession
	err = json.Unmarshal(dbCombatSession.TurnOrder, &session.TurnOrder)
	if err != nil {
		return CombatSession{}, TurnStartReport{}, err
	}
	err = json.Unmarshal(dbCombatSession.Combatants, &session.Combatants)
	if err != nil {
		return CombatSession{}, TurnStartReport{}, err
	}

	session.ID = dbCombatSession.ID
	session.CurrentTurn = dbCombatSession.CurrentTurn
	session.Status = string(dbCombatSession.Status)
	session.Round = int(dbCombatSession.Round)
	session.CampaignID = dbCombatSession.CampaignID.UUID

	turnIndex := 0
	for i, id := range session.TurnOrder {
		if id == session.CurrentTurn {
			turnIndex = i + 1
			if turnIndex >= len(session.TurnOrder) {
				turnIndex = 0
				session.Round++
			}
			break
		}
	}
	// Skip dead combatants (bounded, in case nobody in the order is alive)
	for range session.TurnOrder {
		idx := findCombatantIndex(session.Combatants, session.TurnOrder[turnIndex])
		if idx == -1 || session.Combatants[idx].IsAlive {
			break
		}
		turnIndex++
		if turnIndex >= len(session.TurnOrder) {
			turnIndex = 0
			session.Round++
		}
	}
	session.CurrentTurn = session.TurnOrder[turnIndex]

	StartTurn(&session)

	// effects count down as their owner's turn starts: NPCs' in the session,
	// players' in the status_effects table (after the session is saved)
	report := TurnStartReport{CombatantID: session.CurrentTurn}
	idx := findCombatantIndex(session.Combatants, session.CurrentTurn)
	if idx >= 0 {
		report.Name = session.Combatants[idx].Name
		if session.Combatants[idx].Type == "npc" {
			kept, expired := tickEffects(session.Combatants[idx].StatusEffects)
			session.Combatants[idx].StatusEffects = kept
			report.Expired, report.Remaining = expired, kept
		}
	}

	if err := saveCombatState(ctx, db, &session); err != nil {
		return CombatSession{}, TurnStartReport{}, err
	}

	if idx >= 0 && session.Combatants[idx].Type == "player" {
		_, expired, err := TickStatusEffects(ctx, db, session.CurrentTurn)
		if err != nil {
			return CombatSession{}, TurnStartReport{}, err
		}
		rows, err := db.GetStatusEffectsByID(ctx, session.CurrentTurn)
		if err != nil {
			return CombatSession{}, TurnStartReport{}, err
		}
		report.Expired, report.Remaining = expired, effectsFromRows(rows)
	}

	return session, report, nil
}

// TurnStartReport says what happened to a combatant's effects as their turn began.
type TurnStartReport struct {
	CombatantID uuid.UUID
	Name        string
	Expired     []string
	Remaining   []StatusEffect
}

// String is the line the DM reads after end_turn or skip_turn.
func (r TurnStartReport) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Start of %s's turn (combatant_id %v). Status effects: ", r.Name, r.CombatantID)
	if len(r.Expired) == 0 && len(r.Remaining) == 0 {
		sb.WriteString("none.")
		return sb.String()
	}
	if len(r.Expired) > 0 {
		fmt.Fprintf(&sb, "expired and removed (do not apply them this turn): %s. ", strings.Join(r.Expired, ", "))
	}
	if len(r.Remaining) > 0 {
		parts := []string{}
		for _, g := range GroupEffects(r.Remaining) {
			parts = append(parts, fmt.Sprintf("%s ×%d (%d left)", g.Effect, len(g.Stacks), g.Stacks[0].Duration))
		}
		fmt.Fprintf(&sb, "still active (resolve their instructions now): %s.", strings.Join(parts, ", "))
	}
	return strings.TrimSpace(sb.String())
}

// ProcessAction and CheckCombatEnd are retained for internal combat loop testing.
// In production, the AI handles combat resolution via the tool system.
func ProcessAction(ctx context.Context, db *database.Queries, sessionID, actorID uuid.UUID, actionType string, target uuid.UUID) (CombatSession, error) {
	session, err := GetActiveCombatSession(ctx, db, sessionID)
	if err != nil {
		return CombatSession{}, err
	}
	actorIdx := findCombatantIndex(session.Combatants, actorID)
	if actorIdx == -1 {
		return CombatSession{}, errors.New("actor not found in combat session")
	}
	if session.CurrentTurn != actorID {
		return CombatSession{}, errors.New("not actor's turn")
	}
	if !session.Combatants[actorIdx].IsAlive {
		return CombatSession{}, errors.New("actor is not alive")
	}
	if session.Combatants[actorIdx].AP <= 0 {
		return CombatSession{}, errors.New("actor does not have enough AP")
	}
	switch actionType {
	case "attack":
		targetIdx := findCombatantIndex(session.Combatants, target)
		if targetIdx == -1 {
			return CombatSession{}, errors.New("target not found in combat session")
		}
		if !session.Combatants[targetIdx].IsAlive {
			return CombatSession{}, errors.New("target is not alive")
		}
		_, damage := DiceRoll(20, 1)
		damage += GetModifier(EffectiveStats(session.Combatants[actorIdx]).Strength)
		if session.Combatants[targetIdx].IsDefending {
			damage /= 2
		}
		session.Combatants[targetIdx].HP -= damage
		if session.Combatants[targetIdx].HP <= 0 {
			session.Combatants[targetIdx].IsAlive = false
			session.Combatants[targetIdx].HP = 0
		}
		session.Combatants[actorIdx].AP -= 1
	case "defend":
		session.Combatants[actorIdx].IsDefending = true
		session.Combatants[actorIdx].AP -= 1
	case "flee":
		_, fleeRoll := DiceRoll(20, 1)
		fleeRoll += GetModifier(EffectiveStats(session.Combatants[actorIdx]).Alacrity)
		if fleeRoll >= 15 {
			// TODO: replace with proper fled status, AI handles narrative
			session.Combatants[actorIdx].IsAlive = false
		}
		session.Combatants[actorIdx].AP -= 1
	default:
		return CombatSession{}, errors.New("invalid action type")
	}

	if outcome := CheckCombatEnd(&session); outcome != "" {
		err = saveCombatState(ctx, db, &session)
		if err != nil {
			return CombatSession{}, err
		}
		return EndCombat(ctx, db, session.ID, outcome)
	}

	err = saveCombatState(ctx, db, &session)
	if err != nil {
		return CombatSession{}, err
	}

	return session, nil
}

func EndCombat(ctx context.Context, db *database.Queries, sessionID uuid.UUID, outcome string) (CombatSession, error) {
	dbCombatSession, err := db.GetCombatSession(ctx, sessionID)
	if err != nil {
		return CombatSession{}, err
	}

	var session CombatSession
	err = json.Unmarshal(dbCombatSession.TurnOrder, &session.TurnOrder)
	if err != nil {
		return CombatSession{}, err
	}
	err = json.Unmarshal(dbCombatSession.Combatants, &session.Combatants)
	if err != nil {
		return CombatSession{}, err
	}
	session.ID = dbCombatSession.ID
	session.CurrentTurn = dbCombatSession.CurrentTurn
	session.Round = int(dbCombatSession.Round)
	session.CampaignID = dbCombatSession.CampaignID.UUID

	// Reset WP to max for all players and sync HP/WP to characters table
	for i, c := range session.Combatants {
		if c.Type == "player" {
			// reset derivations of stats
			dbChar, err := db.GetCharacterByID(ctx, c.ID)
			if err != nil {
				// without the character, deriving would use zero stats: leave it as it is
				log.Printf("failed to retrieve character %s at end of combat, not syncing it: %v", c.ID, err)
				continue
			}
			var inventory []Item
			if len(dbChar.Inventory) > 0 {
				json.Unmarshal(dbChar.Inventory, &inventory)
			}
			var equippedSlots EquippedSlots
			if dbChar.EquippedSlots.Valid {
				json.Unmarshal(dbChar.EquippedSlots.RawMessage, &equippedSlots)
			}
			derived := DeriveCharacterStats(
				int(dbChar.Strength), int(dbChar.Dexterity), int(dbChar.Fortitude),
				int(dbChar.Willpower), int(dbChar.Alacrity), int(dbChar.Wisdom),
				int(dbChar.Level), inventory, equippedSlots,
			)
			// a level-up or gear change during the fight moved max HP; current
			// HP moves with it now, as it would have outside the fight
			session.Combatants[i].HP = int(shiftPool(int32(c.HP), int32(c.MaxHP), int32(derived.MaxHP)))
			session.Combatants[i].WP = derived.MaxWP
			session.Combatants[i].MaxWP = derived.MaxWP
			session.Combatants[i].MaxHP = derived.MaxHP
			session.Combatants[i].MaxAP = derived.MaxAP
			session.Combatants[i].OvercapAP = derived.OvercapAP
			if err := db.UpdateCharacterHP(ctx, database.UpdateCharacterHPParams{
				ID:        c.ID,
				CurrentHp: int32(session.Combatants[i].HP),
			}); err != nil {
				log.Printf("failed to sync HP for character %s at end of combat: %v", c.ID, err)
			}
			if err := db.UpdateCharacterWP(ctx, database.UpdateCharacterWPParams{
				ID:        c.ID,
				CurrentWp: int32(session.Combatants[i].MaxWP),
			}); err != nil {
				log.Printf("failed to sync WP for character %s at end of combat: %v", c.ID, err)
			}
			// Purge non-persisting effects at end of combat
			if err := db.PurgeNonPersistingEffects(ctx, c.ID); err != nil {
				log.Printf("failed to purge non-persisting effects for character %s at end of combat: %v", c.ID, err)
			}
		}
	}

	err = saveCombatState(ctx, db, &session)
	if err != nil {
		return CombatSession{}, err
	}

	dbEnded, err := db.EndCombatSession(ctx, session.ID)
	if err != nil {
		return CombatSession{}, err
	}

	session.Status = string(dbEnded.Status) + " - " + outcome
	return session, nil
}

func StartTurn(session *CombatSession) {
	charID := session.CurrentTurn
	for i, c := range session.Combatants {
		if c.ID == charID {
			if c.Type == "player" {
				derived := DeriveCharacterStats(c.Strength, c.Dexterity, c.Fortitude, c.Willpower, c.Alacrity, c.Wisdom, c.Level, c.Inventory, c.EquippedSlots)
				derivedAC := DeriveAC(c)
				session.Combatants[i].MaxHP = derived.MaxHP
				c.MaxAP = derived.MaxAP
				session.Combatants[i].MaxAP = derived.MaxAP
				session.Combatants[i].MaxWP = derived.MaxWP
				session.Combatants[i].OvercapAP = derived.OvercapAP
				session.Combatants[i].AC = derivedAC
			}
			if session.Round == 1 {
				session.Combatants[i].AP = c.MaxAP
			} else {
				session.Combatants[i].AP = min(c.AP+c.MaxAP, max(c.OvercapAP, c.MaxAP))
			}
			session.Combatants[i].IsDefending = false
			buffs := GetTotalStatBuffs(session.Combatants[i])
			session.Combatants[i].WP = min(c.WP+DeriveWPRegen(c.Alacrity, buffs), session.Combatants[i].MaxWP)
			break
		}
	}
}

// setUpNPC fixes what the DM's start_combat input leaves to chance: every
// non-party combatant is an "npc" (all NPC handling checks this), and its AP
// ceiling is max AP plus the overcap_ap the DM gave, which the prompt
// describes as the extra AP it can bank (0 for mindless enemies).
func setUpNPC(npc *Combatant) {
	npc.Type = "npc"
	npc.MaxAP = max(npc.MaxAP, npc.AP, 1)
	npc.OvercapAP = npc.MaxAP + max(npc.OvercapAP, 0)
}

func RollInitiative(combatants []Combatant) ([]uuid.UUID, []Combatant) {
	type initiativeRoll struct {
		ID         uuid.UUID
		Initiative int
	}

	var rolls []initiativeRoll
	for i, c := range combatants {
		_, roll := DiceRoll(20, 1)
		roll += GetModifier(EffectiveStats(c).Dexterity)
		combatants[i].Initiative = roll
		rolls = append(rolls, initiativeRoll{
			ID:         c.ID,
			Initiative: roll,
		})
	}

	sort.Slice(rolls, func(i, j int) bool {
		return rolls[i].Initiative > rolls[j].Initiative
	})

	var turnOrder []uuid.UUID
	for _, r := range rolls {
		turnOrder = append(turnOrder, r.ID)
	}
	return turnOrder, combatants
}

func findCombatantIndex(combatants []Combatant, id uuid.UUID) int {
	for i, c := range combatants {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func CheckCombatEnd(session *CombatSession) string {
	allEnemiesDead := true
	allPlayersDead := true
	for _, c := range session.Combatants {
		if c.Type == "npc" && c.IsAlive {
			allEnemiesDead = false
		}
		if c.Type == "player" && c.IsAlive {
			allPlayersDead = false
		}
	}
	if allEnemiesDead {
		return "victory"
	}
	if allPlayersDead {
		return "defeat"
	}
	return ""
}

// helper function for updating database with new combat state
func saveCombatState(ctx context.Context, db *database.Queries, session *CombatSession) error {
	turnOrderJSON, err := json.Marshal(session.TurnOrder)
	if err != nil {
		return err
	}
	combatantsJSON, err := json.Marshal(session.Combatants)
	if err != nil {
		return err
	}
	_, err = db.UpdateCombatState(ctx, database.UpdateCombatStateParams{
		ID:          session.ID,
		CurrentTurn: session.CurrentTurn,
		TurnOrder:   turnOrderJSON,
		Combatants:  combatantsJSON,
		Round:       int32(session.Round),
	})
	return err
}

// DamageOutcome says what a hit did, so the DM can be told about a death.
type DamageOutcome struct {
	Name         string
	IsPlayer     bool
	Killed       bool // reached 0 HP and is now dead
	EnemiesAlive int  // NPCs still alive after the hit (combat only)
	PartyAlive   int  // players still alive after the hit (combat only)
}

// damageCombatant applies a hit to session.Combatants[i]. HP and WP never go
// below 0; anyone at 0 HP, player or NPC, dies and leaves the turn order
// (AdvanceTurn skips the dead). A dead combatant can't be damaged again.
func damageCombatant(session *CombatSession, i, amount int, damageType string) (DamageOutcome, error) {
	c := &session.Combatants[i]
	out := DamageOutcome{Name: c.Name, IsPlayer: c.Type == "player"}
	if !c.IsAlive {
		return out, fmt.Errorf("%s is already dead", c.Name)
	}
	switch strings.ToLower(damageType) {
	case "hp":
		c.HP = max(c.HP-amount, 0)
		if c.HP == 0 {
			c.IsAlive = false
			out.Killed = true
		}
	case "wp":
		c.WP = max(c.WP-amount, 0)
	default:
		return out, fmt.Errorf("invalid damage type: %s", damageType)
	}
	for _, other := range session.Combatants {
		switch {
		case !other.IsAlive:
		case other.Type == "player":
			out.PartyAlive++
		default:
			out.EnemiesAlive++
		}
	}
	return out, nil
}

func ApplyDamage(ctx context.Context, db *database.Queries, entity uuid.UUID, amount int, damageType, source string, combatID *uuid.UUID) (DamageOutcome, error) {
	if combatID != nil {
		combatSession, err := GetActiveCombatSession(ctx, db, *combatID)
		if err != nil {
			return DamageOutcome{}, err
		}
		i := findCombatantIndex(combatSession.Combatants, entity)
		if i == -1 {
			return DamageOutcome{}, fmt.Errorf("combatant %s is not in this combat", entity)
		}
		out, err := damageCombatant(&combatSession, i, amount, damageType)
		if err != nil {
			return out, err
		}
		if err := saveCombatState(ctx, db, &combatSession); err != nil {
			return DamageOutcome{}, err
		}
		return out, nil
	}

	character, err := db.GetCharacterByID(ctx, entity)
	if err != nil {
		return DamageOutcome{}, err
	}
	out := DamageOutcome{Name: character.Name, IsPlayer: true}
	switch strings.ToLower(damageType) {
	case "hp":
		currentHP := max(character.CurrentHp-int32(amount), 0)
		out.Killed = currentHP == 0
		err = db.UpdateCharacterHP(ctx, database.UpdateCharacterHPParams{ID: entity, CurrentHp: currentHP})
	case "wp":
		err = db.UpdateCharacterWP(ctx, database.UpdateCharacterWPParams{ID: entity, CurrentWp: max(character.CurrentWp-int32(amount), 0)})
	default:
		return DamageOutcome{}, fmt.Errorf("invalid damage type: %s", damageType)
	}
	if err != nil {
		return DamageOutcome{}, err
	}
	return out, nil
}

func ApplyHeal(ctx context.Context, db *database.Queries, entity uuid.UUID, amount int, healType, source string, combatID *uuid.UUID) error {
	if combatID != nil {
		combatSession, err := GetActiveCombatSession(ctx, db, *combatID)
		if err != nil {
			return err
		}
		for i, c := range combatSession.Combatants {
			if c.ID == entity {
				if !c.IsAlive {
					return fmt.Errorf("%s is dead and can't be healed", c.Name)
				}
				switch strings.ToLower(healType) {
				case "hp":
					combatSession.Combatants[i].HP += amount
					if combatSession.Combatants[i].HP > combatSession.Combatants[i].MaxHP {
						combatSession.Combatants[i].HP = combatSession.Combatants[i].MaxHP
					}
					if err := saveCombatState(ctx, db, &combatSession); err != nil {
						return err
					}
				case "wp":
					combatSession.Combatants[i].WP += amount
					if combatSession.Combatants[i].WP > combatSession.Combatants[i].MaxWP {
						combatSession.Combatants[i].WP = combatSession.Combatants[i].MaxWP
					}
					if err := saveCombatState(ctx, db, &combatSession); err != nil {
						return err
					}
				default:
					return fmt.Errorf("invalid damage type: %s", healType)
				}
				return nil
			}
		}
	} else {
		character, err := db.GetCharacterByID(ctx, entity)
		if err != nil {
			return err
		}
		switch strings.ToLower(healType) {
		case "hp":
			currentHP := character.CurrentHp
			currentHP += int32(amount)
			if currentHP > character.MaxHp {
				currentHP = character.MaxHp
			}
			err = db.UpdateCharacterHP(ctx, database.UpdateCharacterHPParams{
				ID:        entity,
				CurrentHp: currentHP,
			})
			if err != nil {
				return err
			}
		case "wp":
			currentWP := character.CurrentWp
			currentWP += int32(amount)
			if currentWP > character.MaxWp {
				currentWP = character.MaxWp
			}
			err = db.UpdateCharacterWP(ctx, database.UpdateCharacterWPParams{
				ID:        entity,
				CurrentWp: currentWP,
			})
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("invalid damage type: %s", healType)
		}
		return nil
	}
	return fmt.Errorf("failed to apply damage: error unknown")
}

func ValidateAction(ctx context.Context, db *database.Queries, action string, hpCost, wpCost, apCost int, combatantID, combatID uuid.UUID) (bool, error) {
	combatSession, err := GetActiveCombatSession(ctx, db, combatID)
	if err != nil {
		return false, err
	}

	valid := true
	for i, c := range combatSession.Combatants {
		if c.ID == combatantID {
			if !c.IsAlive {
				return false, fmt.Errorf("%s is dead and can't act", c.Name)
			}
			if c.HP <= hpCost || c.WP < wpCost || c.AP < apCost {
				valid = false
			} else {
				combatSession.Combatants[i].HP -= hpCost
				combatSession.Combatants[i].WP -= wpCost
				combatSession.Combatants[i].AP -= apCost
				if err := saveCombatState(ctx, db, &combatSession); err != nil {
					return false, err
				}
				break
			}
		}
	}

	if valid {
		return valid, nil
	}

	return valid, fmt.Errorf("did not pass cost check")
}

// campaignLink is the campaign_id stored on a combat session. AI-started combat
// passes its campaign; the internal /combat test endpoint passes nil. Ownership
// checks (authorizeCombat, requireCombat) reject a session with no campaign.
func campaignLink(campaignID *uuid.UUID) uuid.NullUUID {
	if campaignID == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *campaignID, Valid: true}
}
