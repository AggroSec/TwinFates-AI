import { request } from './client'
import type {
  ActionRequest,
  ActionResponse,
  Campaign,
  HistoryMessage,
  NewCampaignRequest,
  NewCampaignResponse,
  ReplyPart,
  TurnStatus,
} from './types'

// Must match game.CreationCompleteSignal (internal/game/character.go).
export const CREATION_COMPLETE_SIGNAL = 'CHARACTER_CREATION_COMPLETE'

export function listCampaigns(): Promise<Campaign[]> {
  return request<Campaign[]>('/campaigns')
}

export function createCampaign(body: NewCampaignRequest): Promise<NewCampaignResponse> {
  return request<NewCampaignResponse>('/campaigns', { method: 'POST', body })
}

export function getMessages(campaignId: string): Promise<HistoryMessage[]> {
  return request<HistoryMessage[]>(`/campaigns/${encodeURIComponent(campaignId)}/messages`)
}

// Whether the campaign's last turn is still running, and why it failed if it did.
// Checked after a lost connection instead of resending; never calls the AI.
export function getTurnStatus(campaignId: string): Promise<TurnStatus> {
  return request<TurnStatus>(`/campaigns/${encodeURIComponent(campaignId)}/turn`)
}

// Narrative and character-creation turns only; combat streams over SSE (Phase 3).
export function sendAction(body: ActionRequest): Promise<ActionResponse> {
  return request<ActionResponse>('/ai/action', { method: 'POST', body })
}

// Same opening line the CLI sends after creating a campaign (cmd_new_campaign).
export function openingMessage(characterName: string): string {
  return `Hello! I'm ready to create my character. My name is ${characterName}.`
}

/** Removes the creation-complete signal and reports whether it was there. */
export function stripCreationSignal(text: string): { text: string; complete: boolean } {
  if (!text.includes(CREATION_COMPLETE_SIGNAL)) return { text, complete: false }
  return { text: text.split(CREATION_COMPLETE_SIGNAL).join('').trim(), complete: true }
}

/**
 * The parts of a story reply in order: DM text (one bubble each, with the
 * creation-complete signal removed) and combat log lines. Falls back to the
 * joined message from an older server.
 */
export function replyParts(resp: ActionResponse): { parts: ReplyPart[]; complete: boolean } {
  let complete = false
  const parts: ReplyPart[] = []
  for (const part of resp.messages ?? [{ kind: 'text', text: resp.message }]) {
    if (part.kind === 'log') {
      if (part.text.trim()) parts.push(part)
      continue
    }
    const { text, complete: found } = stripCreationSignal(part.text)
    complete ||= found
    if (text.trim()) parts.push({ kind: 'text', text })
  }
  return { parts, complete }
}

export function campaignStatus(c: Campaign): { label: string; tone: 'pending' | 'combat' | 'active' } {
  if (!c.character_creation_complete) return { label: 'Creating character', tone: 'pending' }
  if (c.active_combat_id) return { label: 'In combat', tone: 'combat' }
  return { label: 'Active', tone: 'active' }
}

// Sent for the player once character creation completes, so the story opens
// without them having to type something like "let's begin".
export const BEGIN_MESSAGE = "I'm ready. Let's begin."

// Sent by the End turn button in combat. The DM ends the turn only when the
// player says so: with 0 AP left, skills that cost only WP may still be usable.
export const END_TURN_MESSAGE = 'I end my turn.'

// Sent for the player when a fight starts on an enemy's turn, so the enemies
// act without the player having to type. Shown as a system line, not a bubble.
export const ENEMIES_FIRST_MESSAGE = '(The enemies act first.)'
