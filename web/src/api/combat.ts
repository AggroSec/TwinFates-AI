import { requestRaw } from './client'
import { SseParser, unescapeNarration } from './sse'
import type { ActionResponse } from './types'

export interface CombatTurnRequest {
  campaign_id: string
  character_id: string
  combat_id: string
  message: string
}

export interface CombatTurnResult {
  meta: ActionResponse | null
  // set when the server sent "event: error", the meta was unreadable, or the stream broke
  error: string | null
  // the connection broke before the server finished; the turn may still be running there
  lost: boolean
}

/**
 * Plays one combat turn. Each piece is passed to onPiece as it arrives: the
 * DM's text, or a combat log line ("event: log"). The promise settles when
 * the stream closes.
 */
export async function streamCombatTurn(
  body: CombatTurnRequest,
  onPiece: (kind: 'text' | 'log', text: string) => void,
): Promise<CombatTurnResult> {
  // auth/404 rejections come back as plain JSON before streaming starts (handlerAIAction)
  const res = await requestRaw('/ai/action', { method: 'POST', body })
  if (!res.body) return { meta: null, error: 'The server sent an empty response.', lost: false }

  const parser = new SseParser()
  const decoder = new TextDecoder()
  const reader = res.body.getReader()
  const result: CombatTurnResult = { meta: null, error: null, lost: false }

  const handle = (events: ReturnType<SseParser['feed']>) => {
    for (const ev of events) {
      if (ev.event === 'error') {
        result.error = ev.data || 'The server reported an error.'
      } else if (ev.event === 'meta') {
        try {
          result.meta = JSON.parse(ev.data) as ActionResponse
        } catch {
          result.error = 'Could not read the end-of-turn update from the server.'
        }
      } else {
        const text = unescapeNarration(ev.data).trim()
        if (text) onPiece(ev.event === 'log' ? 'log' : 'text', text)
      }
    }
  }

  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      handle(parser.feed(decoder.decode(value, { stream: true })))
    }
    handle(parser.feed(decoder.decode()))
    handle(parser.flush())
  } catch {
    if (!result.error) {
      result.error = 'The connection dropped mid-turn.'
      result.lost = true
    }
  }

  // the server always ends a turn with meta or error, so a stream that just
  // stops means the connection broke, not that the turn failed
  if (!result.meta && !result.error) {
    result.error = 'The turn ended without an update from the server.'
    result.lost = true
  }
  return result
}
