// Where the chat should scroll to after it changes.
//
// The anchor is the first line after the player's latest message: the start of
// the DM's reply (or of the turn's first narration). The log scrolls to the
// bottom, but never past the anchor's top, so a long reply opens at its first
// line instead of its last, and short replies still show in full.

export interface Keyed {
  key: string
  role: 'user' | 'assistant' | 'system' | 'log'
}

/** Key of the line to keep in view, or null to just go to the bottom. */
export function scrollAnchor(lines: Keyed[]): string | null {
  for (let i = lines.length - 1; i >= 0; i--) {
    if (lines[i].role === 'user') return (lines[i + 1] ?? lines[i]).key
  }
  return null
}

// a little headroom so the bubble's top edge isn't flush with the log's
const ANCHOR_MARGIN = 8

/** scrollTop for the log: the bottom, capped so the anchor's top stays visible. */
export function scrollTopFor(bottom: number, anchorTop: number | null): number {
  if (anchorTop === null) return bottom
  return Math.max(0, Math.min(bottom, anchorTop - ANCHOR_MARGIN))
}
