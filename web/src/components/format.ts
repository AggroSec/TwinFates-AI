/** "defensive_stance" → "Defensive stance" */
export function formatName(raw: string): string {
  const spaced = raw.replace(/_/g, ' ')
  return spaced.charAt(0).toUpperCase() + spaced.slice(1)
}

// Skills write "until used or removed" as a very long duration (9999).
const UNTIL_REMOVED = 99

/** How long an effect lasts, plus any points it carries: "3 turns", "until used · 7 pts". */
export function effectDetail(e: { duration: number; persists: boolean; value?: number }): string {
  const time = e.duration >= UNTIL_REMOVED ? 'until used' : e.persists ? 'lasting' : `${e.duration} turn${e.duration === 1 ? '' : 's'}`
  return e.value ? `${time} · ${e.value} pts` : time
}
