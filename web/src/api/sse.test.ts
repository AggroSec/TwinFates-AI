import { describe, expect, it } from 'vitest'
import { SseParser, unescapeNarration } from './sse'

describe('SseParser', () => {
  it('parses data, meta and error events', () => {
    const p = new SseParser()
    const events = p.feed(
      'data: The goblin lunges.\n\nevent: meta\ndata: {"message":"x","combat_id":"c1"}\n\nevent: error\ndata: boom\n\n',
    )
    expect(events).toEqual([
      { event: 'message', data: 'The goblin lunges.' },
      { event: 'meta', data: '{"message":"x","combat_id":"c1"}' },
      { event: 'error', data: 'boom' },
    ])
  })

  it('reassembles events split across reads, even mid-line', () => {
    const p = new SseParser()
    const input = 'data: Steel rings\\nout.\n\nevent: meta\ndata: {"combat_ended":true}\n\n'
    const out = []
    for (const piece of input.match(/.{1,3}/gs)!) out.push(...p.feed(piece))
    expect(out).toEqual([
      { event: 'message', data: 'Steel rings\\nout.' },
      { event: 'meta', data: '{"combat_ended":true}' },
    ])
  })

  it('resets the event name after each event', () => {
    const p = new SseParser()
    expect(p.feed('event: meta\ndata: {}\n\ndata: next\n\n')[1]).toEqual({ event: 'message', data: 'next' })
  })

  it('handles CRLF, comments, and a final event without a trailing blank line', () => {
    const p = new SseParser()
    expect(p.feed(': keep-alive\r\n\r\ndata: one\r\n\r\ndata: two')).toEqual([{ event: 'message', data: 'one' }])
    expect(p.flush()).toEqual([{ event: 'message', data: 'two' }])
  })

  it('keeps only the single space after the colon', () => {
    expect(new SseParser().feed('data:   indented\n\n')[0].data).toBe('  indented')
  })
})

describe('unescapeNarration', () => {
  it('turns the escaped newlines back into real ones', () => {
    expect(unescapeNarration('Round 1\\n\\nYou strike.')).toBe('Round 1\n\nYou strike.')
  })
})
