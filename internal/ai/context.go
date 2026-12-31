package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/config"
	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// The context builders read the player's message from the history: the
// handler saves it before building, so it isn't appended again here.
func BuildCombatContext(ctx context.Context, db *database.Queries, cfg *config.Config, campaignID uuid.UUID, characterID uuid.UUID, combatID uuid.UUID) ([]Message, error) {
	campaign, err := db.GetCampaign(ctx, campaignID)
	if err != nil {
		return []Message{}, err
	}

	character, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return []Message{}, err
	}

	var talents []game.TalentInvestment
	err = json.Unmarshal(character.TalentsInvested, &talents)
	if err != nil {
		return []Message{}, err
	}

	characterSkills, err := game.LoadSkillsForCharacter(cfg.DataDir, character.Class, talents)
	if err != nil {
		return []Message{}, err
	}

	combatSession, err := game.GetActiveCombatSession(ctx, db, combatID)
	if err != nil {
		return []Message{}, err
	}
	// players' effects live in their own table; show them alongside the NPCs'
	if err := game.AttachPlayerEffects(ctx, db, &combatSession); err != nil {
		return []Message{}, err
	}

	var msgs []Message
	msgs = append(msgs, Message{
		Role:    "system",
		Content: CombatSystemPrompt(campaign.Theme),
	})
	if campaign.NarrativeSummary != "" {
		msgs = append(msgs, Message{
			Role:    "system",
			Content: campaign.NarrativeSummary,
		})
	}
	characterContext := CreateCharacterContext(character)
	msgs = append(msgs, Message{
		Role:    "system",
		Content: characterContext,
	})
	characterSkillsContext := GetSkillsContext(characterSkills, character.ID)
	msgs = append(msgs, Message{
		Role:    "system",
		Content: characterSkillsContext,
	})
	combatState := GetCombatState(combatSession)
	msgs = append(msgs, Message{
		Role:    "system",
		Content: combatState,
	})

	unsummarizedMessages, err := db.GetMessagesAfterSequence(ctx, database.GetMessagesAfterSequenceParams{
		CampaignID: campaign.ID,
		Sequence:   campaign.SummarizedThrough,
	})
	if err != nil {
		return []Message{}, err
	}
	for _, message := range unsummarizedMessages {
		var toolCalls []ToolCall
		if message.Role != "tool" && message.ToolCalls != nil {
			err = json.Unmarshal(message.ToolCalls, &toolCalls)
			if err != nil {
				return []Message{}, err
			}
		}
		appendMsg := Message{
			Role:       message.Role,
			Content:    message.Content,
			ToolCalls:  toolCalls,
			ToolCallID: message.ToolCallID,
		}
		msgs = append(msgs, appendMsg)
	}

	return msgs, nil
}

func BuildNarrativeContext(ctx context.Context, db *database.Queries, cfg *config.Config, campaignID uuid.UUID, characterID uuid.UUID) ([]Message, error) {
	campaign, err := db.GetCampaign(ctx, campaignID)
	if err != nil {
		return []Message{}, err
	}

	character, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return []Message{}, err
	}

	var msgs []Message
	msgs = append(msgs, Message{
		Role:    "system",
		Content: NarrativeSystemPrompt(campaign.Theme),
	})
	if campaign.NarrativeSummary != "" {
		msgs = append(msgs, Message{
			Role:    "system",
			Content: campaign.NarrativeSummary,
		})
	}
	characterContext := CreateCharacterContext(character)
	msgs = append(msgs, Message{
		Role:    "system",
		Content: characterContext,
	})
	unsummarizedMessages, err := db.GetMessagesAfterSequence(ctx, database.GetMessagesAfterSequenceParams{
		CampaignID: campaign.ID,
		Sequence:   campaign.SummarizedThrough,
	})
	if err != nil {
		return []Message{}, err
	}
	for _, message := range unsummarizedMessages {
		var toolCalls []ToolCall
		if message.Role != "tool" && message.ToolCalls != nil {
			err = json.Unmarshal(message.ToolCalls, &toolCalls)
			if err != nil {
				return []Message{}, err
			}
		}
		appendMsg := Message{
			Role:       message.Role,
			Content:    message.Content,
			ToolCalls:  toolCalls,
			ToolCallID: message.ToolCallID,
		}
		msgs = append(msgs, appendMsg)
	}
	return msgs, nil
}

func BuildCharacterCreationContext(cfg *config.Config, ctx context.Context, db *database.Queries, character database.Character, campaignID uuid.UUID) ([]Message, error) {
	classReference, err := BuildClassReferenceContext(cfg.DataDir)
	if err != nil {
		return []Message{}, err
	}

	classDomain := getClassDomain(character.Class)
	fatesReference, err := BuildFatesReferenceContext(cfg.DataDir, classDomain)
	if err != nil {
		return []Message{}, err
	}

	unsummarizedMessages, err := db.GetMessagesAfterSequence(ctx, database.GetMessagesAfterSequenceParams{
		CampaignID: campaignID,
		Sequence:   0,
	})
	if err != nil {
		return []Message{}, err
	}

	var msgs []Message
	msgs = append(msgs, Message{
		Role:    "system",
		Content: CharacterCreationSystemPrompt(),
	})
	msgs = append(msgs, Message{
		Role:    "system",
		Content: CreateCharacterContext(character),
	})
	msgs = append(msgs, Message{
		Role:    "system",
		Content: classReference,
	})
	msgs = append(msgs, Message{
		Role:    "system",
		Content: fatesReference,
	})

	for _, message := range unsummarizedMessages {
		var toolCalls []ToolCall
		if message.Role != "tool" && message.ToolCalls != nil {
			err = json.Unmarshal(message.ToolCalls, &toolCalls)
			if err != nil {
				return []Message{}, err
			}
		}
		msgs = append(msgs, Message{
			Role:       message.Role,
			Content:    message.Content,
			ToolCalls:  toolCalls,
			ToolCallID: message.ToolCallID,
		})
	}

	log.Printf(" | [DEBUG] class: %s domain: %s fates context: %s", character.Class, classDomain, fatesReference[:100])
	return msgs, nil
}

func BuildClassReferenceContext(dataDir string) (string, error) {
	classes := []string{"warrior", "runeblade", "seer"}
	var sb strings.Builder
	sb.WriteString("CLASS REFERENCE\n")

	for _, class := range classes {
		data, err := game.LoadClassBranch(dataDir, class, "base")
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sb, "\n[%s] %s\n", strings.ToUpper(class), data.Description)
		sb.WriteString("Level 1 Skills:\n")
		for _, skill := range data.Skills {
			if skill.LevelRequired == 1 {
				fmt.Fprintf(&sb, "  - %s (AP: %d, WP: %d, HP: %d) — %s\n",
					skill.Name, skill.APCost, skill.WPCost, skill.HPCost, skill.Description)
			}
		}
	}

	return sb.String(), nil
}

func BuildFatesReferenceContext(dataDir, domain string) (string, error) {
	fates, err := game.LoadFatesForDomain(dataDir, domain)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "AVAILABLE FATES (%s domain)\n", strings.ToUpper(domain))
	sb.WriteString("Choose one Driving Fate and one Binding Fate. Both must be from this domain.\n\n")

	for _, fate := range fates {
		fmt.Fprintf(&sb, "[%s] %s\n  %s\n  Effect: %s\n\n",
			strings.ToUpper(fate.Type), fate.Name, fate.Description, fate.Effect)
	}

	return sb.String(), nil
}

func getClassDomain(class string) string {
	switch strings.ToLower(class) {
	case "warrior":
		return "physical"
	case "seer":
		return "magical"
	case "runeblade":
		return "hybrid"
	default:
		return "physical"
	}
}

func CreateCharacterContext(character database.Character) string {
	effStr, effDex, effFort, effWil, effAlc, effWis := game.GetEffectiveStats(character)
	return fmt.Sprintf(
		"CHARACTER SHEET\n"+
			"ID: %s\n"+
			"Name: %s | Race: %s | Class: %s | Level: %d\n"+
			"Fates — Driving: %s | Binding: %s\n"+
			"Base Stats (use these for leveling/stat distribution — NEVER add equipment bonuses when calling update_character) — STR: %d | DEX: %d | FOR: %d | WIL: %d | ALC: %d | WIS: %d\n"+
			"Effective Stats, with equipment bonuses applied (use these for combat math like AC/damage — do NOT use these when updating a character's stats) — STR: %d | DEX: %d | FOR: %d | WIL: %d | ALC: %d | WIS: %d\n"+
			"HP: %d/%d | WP: %d/%d | AP: %d (max: %d, overcap: %d)\n"+
			"XP: %d | Talent Points Available: %d\n"+
			"Effective Modifiers (use these directly for attack rolls, damage, and checks — do NOT recompute stat/5 yourself) — STR: %+d | DEX: %+d | FOR: %+d | WIL: %+d | ALC: %+d | WIS: %+d\n",
		character.ID,
		character.Name, character.Race, character.Class, character.Level,
		character.DrivingFate, character.BindingFate,
		character.Strength, character.Dexterity, character.Fortitude, character.Willpower, character.Alacrity, character.Wisdom,
		effStr, effDex, effFort, effWil, effAlc, effWis,
		character.CurrentHp, character.MaxHp,
		character.CurrentWp, character.MaxWp,
		character.ActionPoints, character.MaxAp, character.OvercapAp,
		character.Experience, character.TalentPointsAvailable,
		game.GetModifier(effStr), game.GetModifier(effDex), game.GetModifier(effFort), game.GetModifier(effWil), game.GetModifier(effAlc), game.GetModifier(effWis),
	)
}

func GetCombatState(session game.CombatSession) string {
	var sb strings.Builder

	// the DM needs this for every combat tool; without it, it has to find the
	// ID in old chat history, and with no history it can't play the turn
	fmt.Fprintf(&sb, "COMBAT STATE\nCombat ID: %s (pass this as combat_id to every combat tool)\nRound: %d | Status: %s | Current Turn: %s\nTurn Order: ",
		session.ID, session.Round, session.Status, session.CurrentTurn)

	for i, id := range session.TurnOrder {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(id.String())
	}
	sb.WriteString("\n\nCOMBATANTS\n")

	for _, c := range session.Combatants {
		alive := "alive"
		if !c.IsAlive {
			alive = "dead"
		}
		fmt.Fprintf(&sb,
			"[%s] %s (ID: %s) — %s\n"+
				"  HP: %d/%d | WP: %d/%d | AP: %d/%d (overcap: %d)\n",
			c.Type, c.Name, c.ID, alive,
			c.HP, c.MaxHP, c.WP, c.MaxWP, c.AP, c.MaxAP, c.OvercapAP,
		)
		writeCombatStats(&sb, c)
		writeStatusEffects(&sb, c.StatusEffects)
	}

	return sb.String()
}

// writeCombatStats lists a combatant's stats and modifiers. Modifiers come
// from effective stats (gear included). A combatant whose gear changes a stat
// also gets its base stats, which are what level-ups build on.
func writeCombatStats(sb *strings.Builder, c game.Combatant) {
	eff := game.EffectiveStats(c)
	if eff.Strength != c.Strength || eff.Dexterity != c.Dexterity || eff.Fortitude != c.Fortitude ||
		eff.Willpower != c.Willpower || eff.Alacrity != c.Alacrity || eff.Wisdom != c.Wisdom {
		fmt.Fprintf(sb, "  Base stats (for level-ups only, never for combat math) — STR: %d | DEX: %d | FOR: %d | WIL: %d | ALC: %d | WIS: %d\n",
			c.Strength, c.Dexterity, c.Fortitude, c.Willpower, c.Alacrity, c.Wisdom)
		sb.WriteString("  Effective stats (gear included) — ")
	} else {
		sb.WriteString("  Stats — ")
	}
	fmt.Fprintf(sb, "STR: %d | DEX: %d | FOR: %d | WIL: %d | ALC: %d | WIS: %d\n",
		eff.Strength, eff.Dexterity, eff.Fortitude, eff.Willpower, eff.Alacrity, eff.Wisdom)
	fmt.Fprintf(sb, "  Modifiers (gear included; use these directly, do NOT recompute) — STR: %+d | DEX: %+d | FOR: %+d | WIL: %+d | ALC: %+d | WIS: %+d\n",
		game.GetModifier(eff.Strength), game.GetModifier(eff.Dexterity), game.GetModifier(eff.Fortitude),
		game.GetModifier(eff.Willpower), game.GetModifier(eff.Alacrity), game.GetModifier(eff.Wisdom))
}

// writeStatusEffects lists effects grouped by name, so stacks can be counted
// at a glance, with every stack's ID for remove_status_effect.
func writeStatusEffects(sb *strings.Builder, effects []game.StatusEffect) {
	groups := game.GroupEffects(effects)
	if len(groups) == 0 {
		sb.WriteString("  Status Effects: none\n")
		return
	}
	sb.WriteString("  Status Effects:\n")
	for _, g := range groups {
		minD, maxD := g.Stacks[0].Duration, g.Stacks[0].Duration
		ids := make([]string, len(g.Stacks))
		for i, se := range g.Stacks {
			minD, maxD = min(minD, se.Duration), max(maxD, se.Duration)
			ids[i] = se.ID.String()
		}
		rounds := fmt.Sprintf("%d", minD)
		if minD != maxD {
			rounds = fmt.Sprintf("%d–%d", minD, maxD)
		}
		value := ""
		if total := game.EffectValue(g.Stacks, g.Effect); total > 0 {
			value = fmt.Sprintf(", value: %d", total)
		}
		fmt.Fprintf(sb, "    - %s ×%d (duration: %s%s)\n      instruction: %s\n      ids: %s\n",
			g.Effect, len(g.Stacks), rounds, value, g.Stacks[0].Instruction, strings.Join(ids, ", "))
	}
}

func GetSkillsContext(skills []game.Skill, characterID uuid.UUID) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Skills for CharacterID: %v\n", characterID)
	for _, skill := range skills {
		fmt.Fprintf(&sb, "Name: %v, Instructions: %v, HP cost: %v, WP cost: %v, AP cost: %v, Description: %v\n", skill.Name, skill.AIInstruction, skill.HPCost, skill.WPCost, skill.APCost, skill.Description)
	}

	return sb.String()
}

// BuildCharacterCreationSystemMessages rebuilds just the leading system-context
// block used during character creation (system prompt, character sheet, class
// reference, fates reference) by re-reading the character fresh from the DB.
// Used to refresh stale context mid-loop after a tool call (e.g. update_character
// changing class) without re-walking the full message history.
func BuildCharacterCreationSystemMessages(cfg *config.Config, characterID uuid.UUID, ctx context.Context, db *database.Queries) ([]Message, error) {
	character, err := db.GetCharacterByID(ctx, characterID)
	if err != nil {
		return nil, err
	}

	classReference, err := BuildClassReferenceContext(cfg.DataDir)
	if err != nil {
		return nil, err
	}

	classDomain := getClassDomain(character.Class)
	fatesReference, err := BuildFatesReferenceContext(cfg.DataDir, classDomain)
	if err != nil {
		return nil, err
	}

	log.Printf(" | [DEBUG] context refreshed - class: %s domain: %s fates context: %s", character.Class, classDomain, fatesReference[:100])

	return []Message{
		{Role: "system", Content: CharacterCreationSystemPrompt()},
		{Role: "system", Content: CreateCharacterContext(character)},
		{Role: "system", Content: classReference},
		{Role: "system", Content: fatesReference},
	}, nil
}
