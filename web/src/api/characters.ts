import { request } from './client'
import type { Character, CombatSession, StatusEffect } from './types'

export function getCharacter(characterId: string): Promise<Character> {
  return request<Character>(`/characters/${encodeURIComponent(characterId)}`)
}

// the server sends null rather than [] when there are none
export async function getStatusEffects(characterId: string): Promise<StatusEffect[]> {
  const effects = await request<StatusEffect[] | null>(`/characters/${encodeURIComponent(characterId)}/status_effects`)
  return effects ?? []
}

export function getCombat(combatId: string): Promise<CombatSession> {
  return request<CombatSession>(`/combat/${encodeURIComponent(combatId)}`)
}

/**
 * The numbers the sheet shows. In a fight the combat session holds the live
 * HP/WP/AP (the character row catches up when combat ends). Player status
 * effects always live in the status-effects table, in or out of combat
 * (game.ApplyStatusEffect only keeps NPC effects on the combatant).
 */
export interface Vitals {
  hp: number
  maxHp: number
  wp: number
  maxWp: number
  ap: number
  maxAp: number
  overcapAp: number
  effects: StatusEffect[]
  inCombat: boolean
}

export function vitalsFor(character: Character, effects: StatusEffect[], combat: CombatSession | null): Vitals {
  const live = combat?.combatants.find((c) => c.id === character.id)
  const active = effects.filter((e) => e.is_active)
  if (live) {
    return {
      hp: live.hp,
      maxHp: live.max_hp,
      wp: live.wp,
      maxWp: live.max_wp,
      ap: live.ap,
      maxAp: live.max_ap,
      overcapAp: live.overcap_ap,
      effects: active,
      inCombat: true,
    }
  }
  return {
    hp: character.current_hp,
    maxHp: character.max_hp,
    wp: character.current_wp,
    maxWp: character.max_wp,
    ap: character.action_points,
    maxAp: character.max_ap,
    overcapAp: character.overcap_ap,
    effects: active,
    inCombat: false,
  }
}
