import { useId, useState } from 'react'
import type { Combatant, CombatSession, StatusEffect } from '../api/types'
import { effectDetail, formatName } from './format'
import { Meter } from './Meter'

// Live fight state from GET /combat/{id}. Like the sheet, it only shows what
// the server sent; whose turn it is comes from current_turn, never guessed.

interface CombatPanelProps {
  combat: CombatSession
  playerId: string
  // player effects live in the status-effects table, not on the combatant
  playerEffects: StatusEffect[]
}

export function CombatPanel({ combat, playerId, playerEffects }: CombatPanelProps) {
  const [open, setOpen] = useState(false)
  const listId = useId()

  const byId = new Map(combat.combatants.map((c) => [c.id, c]))
  // turn_order is the source of truth for order; anyone missing from it goes last
  const ordered = [
    ...combat.turn_order.map((id) => byId.get(id)).filter((c): c is Combatant => !!c),
    ...combat.combatants.filter((c) => !combat.turn_order.includes(c.id)),
  ]
  const current = byId.get(combat.current_turn)
  const turnLabel = !current ? 'Turn unknown' : current.id === playerId ? 'Your turn' : `${current.name}’s turn`

  return (
    <section className={`combat-panel${open ? ' open' : ''}`} aria-label="Combat">
      <div className="combat-summary">
        <p className="combat-status">
          <span aria-hidden="true">⚔ </span>Round {combat.round} · <strong>{turnLabel}</strong>
        </p>
        <button
          type="button"
          className="button-ghost combat-toggle"
          aria-expanded={open}
          aria-controls={listId}
          onClick={() => setOpen((o) => !o)}
        >
          {open ? 'Hide' : 'Fighters'}
        </button>
      </div>

      <ol className="combatants" id={listId}>
        {ordered.map((c) => (
          <CombatantCard
            key={c.id}
            c={c}
            isPlayer={c.id === playerId}
            isCurrent={c.id === combat.current_turn}
            effects={c.id === playerId ? playerEffects : (c.status_effects ?? []).filter((e) => e.is_active)}
          />
        ))}
      </ol>
    </section>
  )
}

interface CardProps {
  c: Combatant
  isPlayer: boolean
  isCurrent: boolean
  effects: StatusEffect[]
}

function CombatantCard({ c, isPlayer, isCurrent, effects }: CardProps) {
  const side = c.type === 'npc' ? 'enemy' : 'ally'
  const classes = ['combatant', `combatant-${side}`, isCurrent && 'current', !c.is_alive && 'down'].filter(Boolean).join(' ')
  return (
    <li className={classes} aria-current={isCurrent ? 'true' : undefined}>
      <div className="combatant-head">
        <span className="combatant-name">
          {c.name}
          {isPlayer && <span className="tag">you</span>}
        </span>
        <span className="combatant-tags">
          {isCurrent && <span className="tag tag-turn">turn</span>}
          {c.is_defending && <span className="tag tag-defend">defending</span>}
          {!c.is_alive && <span className="tag tag-down">down</span>}
          <span className="combatant-ac" title="Armor class">
            AC {c.ac}
          </span>
        </span>
      </div>
      <div className="meters">
        <Meter label="HP" name={`${c.name} HP`} value={c.hp} max={c.max_hp} tone="hp" />
        {c.max_wp > 0 && <Meter label="WP" name={`${c.name} WP`} value={c.wp} max={c.max_wp} tone="wp" />}
        <Meter label="AP" name={`${c.name} AP`} value={c.ap} max={c.max_ap} tone="ap" />
      </div>
      {effects.length > 0 && (
        <ul className="effect-chips">
          {effects.map((e) => (
            <li key={e.id} title={e.instruction}>
              {formatName(e.effect)}
              <span className="muted"> {effectDetail(e)}</span>
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}
