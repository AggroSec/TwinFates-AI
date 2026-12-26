/** "defensive_stance" → "Defensive stance" */
export function formatName(raw: string): string {
  const spaced = raw.replace(/_/g, ' ')
  return spaced.charAt(0).toUpperCase() + spaced.slice(1)
}
