// A labelled bar. Only the bar's width is computed; the numbers shown are the server's.

export interface MeterProps {
  label: string
  value: number
  max: number
  tone: 'hp' | 'wp' | 'ap' | 'xp'
  note?: string
  noteTitle?: string
  // accessible name when several bars share a label, e.g. "Varrick HP"
  name?: string
}

export function Meter({ label, value, max, tone, note, noteTitle, name }: MeterProps) {
  // only the bar's width is computed; the numbers shown are the server's
  const fill = max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0
  return (
    <div className="meter">
      <span className="meter-label">{label}</span>
      <div
        className={`meter-track meter-${tone}`}
        role="meter"
        aria-label={name ?? label}
        aria-valuemin={0}
        aria-valuemax={max}
        aria-valuenow={value}
      >
        <div className="meter-fill" style={{ width: `${fill}%` }} />
      </div>
      <span className="meter-value">
        {value}/{max}
        {note && (
          <span className="meter-note" title={noteTitle}>
            {' '}
            · {note}
          </span>
        )}
      </span>
    </div>
  )
}
