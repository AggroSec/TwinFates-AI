import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import type { HistoryMessage } from '../api/types'
import { NO_REPLY_MESSAGE, isConnectionLost, newestSequence, turnOutcome } from './turnRecovery'

const idle = { in_progress: false }
const h = (role: 'user' | 'assistant', content: string, sequence: number): HistoryMessage => ({ role, content, sequence })

describe('turnOutcome', () => {
  const before = [h('user', 'I knock', 1), h('assistant', 'Nobody answers.', 2)]

  it('finds the reply after the message', () => {
    expect(turnOutcome([...before, h('user', 'I knock', 3), h('assistant', 'Footsteps.', 4)], 'I knock', 2, idle)).toEqual({
      kind: 'replied',
    })
  })

  it('reports a saved message with no reply', () => {
    expect(turnOutcome([...before, h('user', 'I knock', 3)], 'I knock', 2, idle)).toEqual({
      kind: 'failed',
      message: NO_REPLY_MESSAGE,
    })
  })

  it('does not mistake an older identical message for this one', () => {
    expect(turnOutcome(before, 'I knock', 2, idle)).toEqual({ kind: 'not-sent' })
  })

  it("prefers the server's reason, even when some narration was saved", () => {
    const history = [...before, h('user', 'I knock', 3), h('assistant', 'The door—', 4)]
    expect(turnOutcome(history, 'I knock', 2, { in_progress: false, last_error: 'timed out' })).toEqual({
      kind: 'failed',
      message: 'timed out',
    })
  })
})

describe('isConnectionLost', () => {
  it('is true for a network failure or a turn already running', () => {
    expect(isConnectionLost(new TypeError('Failed to fetch'))).toBe(true)
    expect(isConnectionLost(new ApiError(409, 'busy'))).toBe(true)
  })
  it('is false for real server errors', () => {
    expect(isConnectionLost(new ApiError(500, 'internal server error'))).toBe(false)
    expect(isConnectionLost(new ApiError(504, 'timed out'))).toBe(false)
  })
})

it('newestSequence', () => {
  expect(newestSequence([])).toBe(0)
  expect(newestSequence([h('user', 'a', 4), h('assistant', 'b', 9)])).toBe(9)
})
