package ai

type Parameters struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required"`
}

type Property struct {
	Type        string              `json:"type"`
	Description string              `json:"description,omitempty"`
	Items       *Property           `json:"items,omitempty"` // For array types
	Properties  map[string]Property `json:"properties,omitempty"`
}

type GameMode string

const (
	ModeNarrative         GameMode = "narrative"
	ModeCombat            GameMode = "combat"
	ModeCharacterCreation GameMode = "character_creation"
)

var narrativeTools = map[string]bool{
	"start_combat": true, "request_roll": true, "apply_damage": true,
	"apply_heal": true, "apply_status_effect": true, "remove_status_effect": true,
	"action_failed": true, "award_xp": true, "give_item": true,
	"equip_item": true, "rest": true, "get_character": true, "get_skills": true,
	"allocate_stat_points": true, "invest_talent_points": true, "apply_story_change": true,
}

var combatTools = map[string]bool{
	"end_combat": true, "skip_turn": true, "apply_damage": true,
	"request_roll": true, "validate_action": true, "apply_status_effect": true,
	"get_combat_state": true, "action_failed": true, "award_xp": true,
	"apply_heal": true, "get_character": true, "get_skills": true,
	"remove_status_effect": true, "equip_item": true, "end_turn": true,
	"narrate_combat": true,
}

var characterCreationTools = map[string]bool{
	"update_character": true, "give_item": true, "equip_item": true,
	"allocate_stat_points": true, "invest_talent_points": true, "get_skills": true,
}

func GetToolDefinitions(mode GameMode) []Tool {
	var allowed map[string]bool
	switch mode {
	case ModeCombat:
		allowed = combatTools
	case ModeCharacterCreation:
		allowed = characterCreationTools
	default:
		allowed = narrativeTools
	}

	var filtered []Tool
	for _, tool := range allTools() {
		if allowed[tool.Function.Name] {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

func allTools() []Tool {
	return []Tool{
		{
			Type: "function",
			Function: Function{
				Name:        "end_combat",
				Description: "Used to end a combat. Combat can be ended either by one side being wiped out, or by special narrative circumstances. Players can also attempt a check to flee from the battle.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat to end.",
						},
						"outcome": {
							Type:        "string",
							Description: "The outcome of the combat (e.g. 'retreat', 'surrender', 'narrative'). Can also give a small sentence so the players know why the combat ended.",
						},
					},
					Required: []string{"combat_id", "outcome"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "skip_turn",
				Description: "Used to skip a combatant's turn. Used for special narrative circumstances or if the combatant is incapacitated via status effects. You interpret the status effects but an example would be a status effect of paralyzed or stunned",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat.",
						},
						"entity": {
							Type:        "string",
							Description: "The id of the combatant whose turn it is.",
						},
						"reason": {
							Type:        "string",
							Description: "The reason for the turn skip. This is just for the players to understand why they lost their turn.",
						},
					},
					Required: []string{"combat_id", "entity"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "apply_damage",
				Description: "Used to apply HP damage or WP damage to a combatant. Used strictly for lowering one of these values. In combat, you call this specifically after getting the results of any rolls, modifiers, etc. so you can calculate the damage amount and then call this function to apply it. You can also use this outside of combat for narrative purposes, but it's primarily designed for combat. If combat is active, this is not optional. NPCs do not take narrative damage, you keep track of that yourself.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"entity": {
							Type:        "string",
							Description: "The id of the character/NPC to apply damage to.",
						},
						"amount": {
							Type:        "integer",
							Description: "The amount of damage to apply.",
						},
						"type": {
							Type:        "string",
							Description: "The type of damage to apply (e.g. 'hp', 'wp').",
						},
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat this damage applies to. Only optional for narrative purposes, if combat is active, supply the id.",
						},
						"source": {
							Type:        "string",
							Description: "The source of the damage (e.g. 'goblin attack', 'fireball spell'). This is just for logging purposes to understand where the damage came from.",
						},
						"consume": {
							Type:        "array",
							Description: "Status effects this hit uses up, removed by the server together with the damage (every stack of each named effect). Use it whenever a skill says an effect detonates, triggers or is consumed on this hit: e.g. a Runeblade's runes on the attacker, a Ward on the target. Without force, the effect must be on that combatant or the whole call is rejected and nothing is applied; count the stacks in the combat state before calculating the damage. Set force=true for skills that still hit without the effect (finishers that grow with stacks): all stacks are used up, zero included. The result says how many stacks were used up.",
							Items: &Property{
								Type: "object",
								Properties: map[string]Property{
									"combatant_id": {Type: "string", Description: "Who carries the effect (the attacker for their own buffs, the target for effects on them)."},
									"effect":       {Type: "string", Description: "The effect name as shown in the combat state, e.g. 'etched_rune'."},
									"force":        {Type: "boolean", Description: "Use up every stack there is, even none. Only for skills that work without the effect."},
									"amount":       {Type: "integer", Description: "For effects with a value (a shield): how much of this hit the effect absorbs. Drains its value instead of removing it; the server removes it at 0 and rejects absorbing more than its value. Pass the rest of the hit as this call's amount."},
								},
							},
						},
					},
					Required: []string{"entity", "amount", "type"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "request_roll",
				Description: "Used to request a dice roll for a specific action or ability.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"sides": {
							Type:        "integer",
							Description: "The number of sides on the die to roll.",
						},
						"count": {
							Type:        "integer",
							Description: "The number of dice to roll.",
						},
					},
					Required: []string{"sides", "count"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "validate_action",
				Description: "Used to validate a player's skill/ability before it is executed in combat. supply the cost and server will validate if the player has the resources to perform the action and return a boolean or error. This is used to prevent players from performing actions they don't have the resources for and to help guide them towards valid actions. Will also deduct the resources if the action is valid so you don't have to worry about that part. For the associated cost, if there is none present just put 0 for the cost and it will validate based on the action alone. (e.g. 0 HP, 0 WP, 2 AP is an ability that just costs AP). you will also need to validate an NPCs actions through this. Only the combatant whose turn it currently is can act; the server rejects actions from anyone else. For NPC combatants, continue taking actions until AP reaches 0. Always end NPC turn with at least a basic attack if no other action is available. call end_turn when the player says their turn is over, and when the NPCs exhaust their ap",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"action": {
							Type:        "string",
							Description: "The action to validate.",
						},
						"hp_cost": {
							Type:        "integer",
							Description: "The HP cost of the action.",
						},
						"wp_cost": {
							Type:        "integer",
							Description: "The WP cost of the action.",
						},
						"ap_cost": {
							Type:        "integer",
							Description: "The AP cost of the action.",
						},
						"combatant_id": {
							Type:        "string",
							Description: "The ID of the combatant performing the action. This is used to validate the action against the correct combatant's resources.",
						},
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat this action is being performed in. This is used to validate the action against the correct combatant's resources.",
						},
					},
					Required: []string{"action", "combatant_id", "combat_id", "hp_cost", "wp_cost", "ap_cost"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "apply_status_effect",
				Description: "Used to apply a status effect to a combatant.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"combatant_id": {
							Type:        "string",
							Description: "The ID of the combatant to apply the status effect to.",
						},
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat this is being applied in. This is used to apply the status effect to the correct combatant in the correct combat. This is optional so that this tool allows for narrative calls. For narrative purposes do not call this on an NPC, only call on an NPC during combat, and always supply this if there is a combat.",
						},
						"effect": {
							Type:        "string",
							Description: "The status effect to apply.",
						},
						"duration": {
							Type:        "integer",
							Description: "At least 1. The server counts it down by 1 at the start of each of the affected combatant's turns and removes the effect when it reaches 0. So 1 lasts until the start of their next turn (a stance or parry). An effect that acts during its owner's own turns (damage each turn, lost AP) needs N+1 to act on N of them. Use 9999 for an effect that lasts until it's used or removed.",
						},
						"persists": {
							Type:        "boolean",
							Description: "Whether the status effect persists outside of combat. This is for effects like poison that can last after combat ends or for narrative purposes.persistent effects will carry over to the next combat, non persistent effects will be removed after combat ends. Persistent effects will still expire and be removed if duration runs out, they just won't be automatically removed at the end of combat like non-persistent effects.",
						},
						"instruction": {
							Type:        "string",
							Description: "Set instructions here for yourself on what the status effect does, so you can recall when viewing the status effects for the combatant. For a player character use the description and instructions of the skill used, for NPCs if you make up a status effect leave yourself instructions.",
						},
						"value": {
							Type:        "integer",
							Description: "Optional number the effect carries, such as a shield's points. Shown in the combat state; drained with consume amount in apply_damage.",
						},
					},
					Required: []string{"combatant_id", "effect", "duration", "persists", "instruction"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "start_combat",
				Description: "Used to start a new combat. returns the full combat session details.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"npcs": {
							Type:        "array",
							Description: "Array of NPC combatants entering combat. Each NPC should include name, hp, max_hp, and all six stats (strength, dexterity, fortitude, willpower, alacrity, wisdom).",
							Items: &Property{
								Type: "object",
							},
						},
					},
					Required: []string{"npcs"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "get_combat_state",
				Description: "Used to get the current state of an ongoing combat. returns the full combat session details.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"combat_id": {
							Type:        "string",
							Description: "The ID of the combat to get the state of.",
						},
					},
					Required: []string{"combat_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "action_failed",
				Description: "Used to indicate that a player's action has failed validation.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character whose action failed.",
						},
						"reason": {
							Type:        "string",
							Description: "The reason why the action failed.",
						},
					},
					Required: []string{"character_id", "reason"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "award_xp",
				Description: "Awards XP to a character after combat or a significant narrative event. Returns level up information and instructions if the character has leveled up. If leveled_up is true in the response, follow the level_up_instructions exactly.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to award XP to.",
						},
						"amount": {
							Type:        "integer",
							Description: "The amount of XP to award.",
						},
					},
					Required: []string{"character_id", "amount"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "apply_heal",
				Description: "Used to increase HP or WP for a combatant. Used strictly for raising one of these values. In combat, you call this specifically after getting the results of any rolls, modifiers, etc. so you can calculate the heal amount and then call this function to apply it. You can also use this outside of combat for narrative purposes, but it's primarily designed for combat. Include the combat_id argument if there is an active combat - NPCs specifically only heal in combat, keep up with the narrative yourself for when there is a combat initiated.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"entity": {
							Type:        "string",
							Description: "The id of the character/NPC to apply the heal to.",
						},
						"amount": {
							Type:        "integer",
							Description: "The amount of healing to apply.",
						},
						"type": {
							Type:        "string",
							Description: "The type of healing to apply (e.g. 'hp', 'wp').",
						},
						"combat_id": {
							Type:        "string",
							Description: "ID of the active combat if applicable.",
						},
						"source": {
							Type:        "string",
							Description: "The source of the healing (e.g. 'healing potion', 'medic skill'). This is just for logging purposes to understand where the healing came from.",
						},
					},
					Required: []string{"entity", "amount", "type"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "get_character",
				Description: "Used to retrieve information about a specific character. Returns the full character sheet details for the ID supplied.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to retrieve.",
						},
					},
					Required: []string{"character_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "get_skills",
				Description: "Returns the full skill tree for the character's class, organized by branch. Each skill includes its status: 'unlocked' (already invested and usable), 'available' (meets level requirement and character has talent points to spend), or 'locked' (level requirement not yet met). Use during combat to check available skills, during narrative to answer player questions about their abilities, and during level up to present the full picture of current and future options to the player.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character whose skills to retrieve.",
						},
						"talent_points": {
							Type:        "integer",
							Description: "The number of talent points available to invest. This is zero if they are not leveling up, 1 otherwise. Not an options argument as the function requires a number to get info.",
						},
					},
					Required: []string{"character_id", "talent_points"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "remove_status_effect",
				Description: "Removes a status effect before its duration runs out: a cleanse, or an effect used up without dealing damage (e.g. Foresight making an attack miss). Give effect to remove every stack of that name, or status_id (from the ids in the combat state) to remove one stack. When an effect is used up by a hit, pass it in apply_damage's consume instead, so it goes with the damage. Removing an effect that isn't there is rejected with the combatant's actual effects.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character from whom to remove the status effect.",
						},
						"status_id": {
							Type:        "string",
							Description: "The ID of one stack to remove (listed under ids in the combat state). Give this or effect, not both.",
						},
						"effect": {
							Type:        "string",
							Description: "An effect name, e.g. 'foresight': removes every active stack of it. Give this or status_id, not both.",
						},
						"combat_id": {
							Type:        "string",
							Description: "ID of the combat this applies to. This is optional, and used strictly for removing an effect from an NPC.",
						},
					},
					Required: []string{"character_id", "status_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "equip_item",
				Description: "Used to equip an item on a character. This is used for when a character wants to use an item that they have in their inventory. If used during combat, validate the action first for a cost of 1 AP, then supply the combat ID. Combat ID is optional otherwise. Do NOT update the stats yourself, the stats will be updated by the system when the item is equipped.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to equip the item on.",
						},
						"item_id": {
							Type:        "string",
							Description: "The ID of the item to equip.",
						},
						"slot": {
							Type:        "string",
							Description: "The slot to equip the item in (e.g. 'head', 'body', 'legs', 'weapon'). This is used to determine where the item is equipped and what bonuses it provides.",
						},
						"combat_id": {
							Type:        "string",
							Description: "Optional argument, use when in combat, so that character is updated correctly during combat.",
						},
					},
					Required: []string{"character_id", "item_id", "slot"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "rest",
				Description: "Used to rest and recover health and willpower. This is used for when a character wants to rest to recover HP and WP. cannot be used during combat, removes all status effects (good and bad). If they have something that is supposed to be a lifetime effect, reapply it after resting. short rest recovers a portion of HP and WP. Long rest fully recovers them both. Narratively time passes with either and effects time sensitive items, use your judgement on allowing a rest before calling this tool.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to rest.",
						},
						"rest_type": {
							Type:        "string",
							Description: "The type of rest to take (e.g. 'short', 'long'). This is used to determine how much HP and WP the character recovers.",
						},
						"location": {
							Type:        "string",
							Description: "The location where the character is resting. This is just for narrative purposes to add flavor to the resting action.",
						},
					},
					Required: []string{"character_id", "rest_type"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "update_character",
				Description: "Character creation only: save the character's name, race, class and fates. Stats, talents, HP, WP and AP can't be set here. Setting a fate applies its stat changes automatically (never add them yourself); a fate is locked once set, and the class can't change after a fate is chosen. All fields but character_id are optional.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to update.",
						},
						"name": {
							Type:        "string",
							Description: "The name of the character.",
						},
						"race": {
							Type:        "string",
							Description: "The race of the character (flavour only).",
						},
						"class": {
							Type:        "string",
							Description: "The class: warrior, runeblade or seer.",
						},
						"driving_fate": {
							Type:        "string",
							Description: "The driving fate's name, exactly as listed in the FATES REFERENCE.",
						},
						"binding_fate": {
							Type:        "string",
							Description: "The binding fate's name, exactly as listed in the FATES REFERENCE.",
						},
					},
					Required: []string{"character_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "allocate_stat_points",
				Description: "Spend the character's unspent stat points (from character creation or a level-up) the way the player chose. Give the points to ADD to each stat, never the new totals; leave out stats that get none. The server checks the total against the points available, adds them to the base stats and updates HP and WP. Not available during a fight.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character.",
						},
						"strength": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
						"dexterity": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
						"fortitude": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
						"willpower": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
						"alacrity": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
						"wisdom": {
							Type:        "integer",
							Description: "Points to add (0 or more).",
						},
					},
					Required: []string{"character_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "invest_talent_points",
				Description: "Invest the character's unspent talent points in one branch of their class, as the player chose. The server checks the points and the branch, and returns the skills that unlocked. Call once per branch. Not available during a fight.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character.",
						},
						"branch": {
							Type:        "string",
							Description: "The branch name, as get_skills lists it (e.g. base).",
						},
						"points": {
							Type:        "integer",
							Description: "How many points to invest in this branch.",
						},
					},
					Required: []string{"character_id", "branch", "points"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "apply_story_change",
				Description: "A permanent change to a character's base stats as a consequence of the story: a curse from a wronged witch, a shrine's blessing, a lasting wound. Give the amount to add (negative to lower) for each stat that changes, at most 2 up or down per stat per call; call again for a bigger consequence. The reason is shown to the player. HP and WP follow automatically. For effects that wear off, use apply_status_effect instead. Not available during a fight.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character.",
						},
						"reason": {
							Type:        "string",
							Description: "A short in-world reason, e.g. 'Hexed by the Marsh Witch'.",
						},
						"strength": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
						"dexterity": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
						"fortitude": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
						"willpower": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
						"alacrity": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
						"wisdom": {
							Type:        "integer",
							Description: "Change, from -2 to +2.",
						},
					},
					Required: []string{"character_id", "reason"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "end_turn",
				Description: "Call this to advance the combat to the next combatant's turn. MUST be called when the player declares their turn is over, and MUST be called after all NPC actions are fully resolved. Do not narrate turn advancement — always call this tool. Returns the updated combat state including the next combatant's refreshed AP.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"combat_id": {
							Type:        "string",
							Description: "The ID of the active combat.",
						},
						"combatant_id": {
							Type:        "string",
							Description: "The ID of the combatant whose turn is ending. This must be the combatant whose turn it currently is; the server rejects anyone else.",
						},
					},
					Required: []string{"combat_id", "combatant_id"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "give_item",
				Description: "Used to give an item to a character. You create all loot/items to fit the game system through this tool. This is used for when a character acquires a new item, whether through looting, purchasing, or as a quest reward. do not update the characters stats yourself, they will get the stats when the items are equipped.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"character_id": {
							Type:        "string",
							Description: "The ID of the character to give the item to.",
						},
						"item": {
							Type:        "object",
							Description: "The item to give to the character. This should include all relevant details about the item, such as name, stats, etc. description is up to you narratively, but make sure to include all the relevant mechanical details in the item properties so the player can reference them when deciding what to do with the item.",
							Properties: map[string]Property{
								"name": {
									Type:        "string",
									Description: "The name of the item.",
								},
								"id": {
									Type:        "string",
									Description: "The ID of the item. create a unique ID for the item so it can be referenced later, especially if it's going to be equipped and provide bonuses or have an active ability that can be used in combat.",
								},
								"type": {
									Type:        "string",
									Description: "The type of the item (e.g. 'weapon', 'armor', 'consumable'). This is used to determine how the item can be used and what bonuses it provides.",
								},
								"armor_type": {
									Type:        "string",
									Description: "The type of armor (e.g. 'light', 'medium', 'heavy', 'none'). This is used to determine the armor's properties and how it affects the character.",
								},
								"base_defense": {
									Type:        "integer",
									Description: "The base defense provided by the item. This is used to calculate the character's total defense when the item is equipped.",
								},
								"ap_cost": {
									Type:        "integer",
									Description: "The action points cost to use the item.",
								},
								"strength": {
									Type:        "integer",
									Description: "The strength bonus provided by the item.",
								},
								"dexterity": {
									Type:        "integer",
									Description: "The dexterity bonus provided by the item.",
								},
								"fortitude": {
									Type:        "integer",
									Description: "The fortitude bonus provided by the item.",
								},
								"willpower": {
									Type:        "integer",
									Description: "The willpower bonus provided by the item.",
								},
								"alacrity": {
									Type:        "integer",
									Description: "The alacrity bonus provided by the item.",
								},
								"wisdom": {
									Type:        "integer",
									Description: "The wisdom bonus provided by the item.",
								},
							},
						},
					},
					Required: []string{"character_id", "item"},
				},
			},
		},
		{
			Type: "function",
			Function: Function{
				Name:        "narrate_combat",
				Description: "Use this tool to narrate combat events to the player in real time. Call this after EVERY individual action resolves — hits, misses, status effects, NPC decisions. Do not wait until the end of the turn to narrate. Each action gets its own narrate call immediately after it resolves. ALWAYS call narrate_combat to describe the outcome of combat before calling end_combat — victory narration, death scene, surrender, whatever fits. Never call end_combat without narrating the ending first.",
				Parameters: Parameters{
					Type: "object",
					Properties: map[string]Property{
						"message": {
							Type:        "string",
							Description: "The narrative text to display to the player.",
						},
					},
					Required: []string{"message"},
				},
			},
		},
	}
}
