import { describe, expect, it } from 'vitest'
import { effectDetail, formatName } from './format'

describe('effectDetail', () => {
  it('shows turns left', () => {
    expect(effectDetail({ duration: 3, persists: false })).toBe('3 turns')
    expect(effectDetail({ duration: 1, persists: false })).toBe('1 turn')
  })
  it('shows lasting effects and effects that last until used', () => {
    expect(effectDetail({ duration: 5, persists: true })).toBe('lasting')
    expect(effectDetail({ duration: 9999, persists: false })).toBe('until used')
  })
  it("adds a shield's points", () => {
    expect(effectDetail({ duration: 5, persists: false, value: 7 })).toBe('5 turns · 7 pts')
    expect(effectDetail({ duration: 5, persists: false, value: 0 })).toBe('5 turns')
  })
})

it('formatName', () => {
  expect(formatName('spirit_shield')).toBe('Spirit shield')
})
