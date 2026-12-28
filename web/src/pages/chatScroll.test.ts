import { describe, expect, it } from 'vitest'
import { scrollAnchor, scrollTopFor } from './chatScroll'

const line = (key: string, role: 'user' | 'assistant' | 'system') => ({ key, role })

describe('scrollAnchor', () => {
  it('anchors on the first line after the player’s latest message', () => {
    const lines = [line('a', 'user'), line('b', 'assistant'), line('c', 'user'), line('d', 'assistant'), line('e', 'assistant')]
    expect(scrollAnchor(lines)).toBe('d')
  })

  it('anchors on the player’s own message while waiting for a reply', () => {
    expect(scrollAnchor([line('a', 'assistant'), line('b', 'user')])).toBe('b')
  })

  it('includes system lines, like combat starting', () => {
    expect(scrollAnchor([line('a', 'user'), line('b', 'system'), line('c', 'assistant')])).toBe('b')
  })

  it('goes to the bottom when the player hasn’t said anything yet', () => {
    expect(scrollAnchor([line('a', 'assistant')])).toBeNull()
    expect(scrollAnchor([])).toBeNull()
  })
})

describe('scrollTopFor', () => {
  it('stops at the start of a reply longer than the screen', () => {
    // bottom would be 2000, but the reply starts at 1200
    expect(scrollTopFor(2000, 1200)).toBe(1192)
  })

  it('goes to the bottom when the whole reply fits', () => {
    expect(scrollTopFor(500, 900)).toBe(500)
  })

  it('never goes negative', () => {
    expect(scrollTopFor(0, 0)).toBe(0)
  })

  it('goes to the bottom without an anchor', () => {
    expect(scrollTopFor(750, null)).toBe(750)
  })
})
