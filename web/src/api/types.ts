// Shapes returned by the Go API (internal/server/handler_auth.go).

export interface RegisterResponse {
  user_id: string
  username: string
  created_at: string
}

export interface LoginResponse {
  token: string
  user_id: string
  refresh_token: string
}

export interface RefreshResponse {
  jwt: string
}

export interface ErrorResponse {
  error: string
}

// What the browser keeps between visits.
export interface Session {
  token: string
  refreshToken: string
  userId: string
  username: string
}

// internal/server/handler_campaign.go
export interface PartyMember {
  character_id: string
  user_id: string
}

export interface Campaign {
  campaign_id: string
  name: string
  status: string
  party: PartyMember[]
  theme: string
  character_creation_complete: boolean
  active_combat_id: string | null
}

export interface NewCampaignRequest {
  name: string
  theme: string
  character_name: string
}

export interface NewCampaignResponse {
  campaign_id: string
  character_id: string
  character_creation_complete: boolean
}

// internal/server/handler_messages.go
// one piece of a story reply (internal/server/handler_ai.go replyPart)
export interface ReplyPart {
  kind: 'text' | 'log'
  text: string
}

export interface HistoryMessage {
  role: 'user' | 'assistant' | 'log' // log: the server's combat log (dice, damage, turns)
  content: string
  sequence: number
  combat?: boolean
}

// internal/server/handler_ai.go (actionRequest / actionResponse)
export interface ActionRequest {
  campaign_id: string
  character_id: string
  message: string
  character_creation?: boolean
}

export interface ActionResponse {
  message: string // every part joined
  messages?: ReplyPart[] // story turns: each part in order, DM text and combat log lines
  combat_id?: string
  combat_ended?: boolean
}

// GET /campaigns/{id}/turn (internal/server/turns.go)
export interface TurnStatus {
  in_progress: boolean
  last_error?: string
}

// internal/game/structs.go + character.go (GetCharacterInfo). Stats are
// effective values (equipment bonuses already applied by the server).
export interface Item {
  id: string
  name: string
  type: string
  armor_type: string
  base_defense: number
  ap_cost: number
  strength: number
  dexterity: number
  fortitude: number
  willpower: number
  alacrity: number
  wisdom: number
}

// each slot holds an inventory item id, or "" when empty
export interface EquippedSlots {
  head: string
  chest: string
  legs: string
  hands: string
  weapon: string
  offhand: string
  accessory_1: string
  accessory_2: string
}

export interface TalentInvestment {
  branch: string
  points: number
}

export interface Character {
  id: string
  user_id: string
  name: string
  race: string
  class: string
  level: number
  experience: number
  next_level_xp: number
  driving_fate: string
  binding_fate: string
  strength: number
  dexterity: number
  fortitude: number
  willpower: number
  alacrity: number
  wisdom: number
  current_hp: number
  max_hp: number
  current_wp: number
  max_wp: number
  action_points: number
  max_ap: number
  overcap_ap: number
  talent_points_available: number
  stat_points_available: number
  talents_invested: TalentInvestment[] | null
  inventory: Item[] | null
  equipped_slots: EquippedSlots
}

// internal/game/status_effects.go (StatusEffectResponse) and the lighter
// StatusEffect kept on combatants during a fight
export interface StatusEffect {
  id: string
  effect: string
  duration: number
  persists: boolean
  is_active: boolean
  instruction: string
  // points the effect carries, such as a Spirit Shield's; absent or 0 otherwise
  value?: number
}

// internal/game/structs.go (CombatSession / Combatant), GET /combat/{id}
export interface Combatant {
  id: string
  name: string
  type: string
  level?: number
  hp: number
  max_hp: number
  wp: number
  max_wp: number
  ap: number
  max_ap: number
  overcap_ap: number
  initiative: number
  ac: number
  is_alive: boolean
  is_defending: boolean
  status_effects: StatusEffect[] | null
}

export interface CombatSession {
  id: string
  campaign_id: string
  status: string
  round: number
  combatants: Combatant[]
  current_turn: string
  turn_order: string[]
}
