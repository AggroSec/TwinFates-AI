import { ApiError } from '../api/client'
import type { HistoryMessage, TurnStatus } from '../api/types'

// How often to ask the server whether a turn that lost its connection is done.
export const TURN_POLL_MS = 5000

/**
 * True when the reply never reached us but the turn may still be running on
 * the server: the connection broke (fetch throws a TypeError), or a turn
 * was already in progress (409). Either way, check instead of resending.
 */
export function isConnectionLost(err: unknown): boolean {
  return err instanceof TypeError || (err instanceof ApiError && err.status === 409)
}

export type TurnOutcome =
  | { kind: 'replied' }
  | { kind: 'failed'; message: string } // saved, but the DM never finished it
  | { kind: 'not-sent' } // the message never reached the server

export const NO_REPLY_MESSAGE = "The DM didn't reply to that turn."

/**
 * Works out what happened to a turn whose reply never arrived, once the
 * server says no turn is running. `afterSeq` is the newest sequence seen
 * before the message was sent, so an older identical message isn't mistaken
 * for this one.
 */
export function turnOutcome(history: HistoryMessage[], text: string, afterSeq: number, status: TurnStatus): TurnOutcome {
  let mine = -1
  for (let i = history.length - 1; i >= 0; i--) {
    const m = history[i]
    if (m.sequence <= afterSeq) break
    if (m.role === 'user' && m.content.trim() === text.trim()) {
      mine = i
      break
    }
  }
  if (status.last_error) return { kind: 'failed', message: status.last_error }
  if (mine === -1) return { kind: 'not-sent' }
  if (mine === history.length - 1) return { kind: 'failed', message: NO_REPLY_MESSAGE }
  return { kind: 'replied' }
}

export function newestSequence(history: HistoryMessage[]): number {
  return history.reduce((max, m) => Math.max(max, m.sequence), 0)
}
