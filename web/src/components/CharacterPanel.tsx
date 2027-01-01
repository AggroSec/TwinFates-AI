import { useId, useState, type ReactNode } from 'react'
import type { Vitals } from '../api/characters'
import { effectDetail, formatName } from './format'
import { Meter } from './Meter'
import type { Character, EquippedSlots, Item } from '../api/types'

// Shows only what the server sent: no game numbers are worked out here.

interface CharacterPanelProps {
  character: Character | null
  vitals: Vitals | null
  error: string | null
}

const STATS: Array<{ key: keyof Pick<Character, 'strength' | 'dexterity' | 'fortitude' | 'willpower' | 'alacrity' | 'wisdom'>; label: string; short: string }> = [
  { key: 'strength', label: 'Strength', short: 'STR' },
  { key: 'dexterity', label: 'Dexterity', short: 'DEX' },
  { key: 'fortitude', label: 'Fortitude', short: 'FOR' },
  { key: 'willpower', label: 'Willpower', short: 'WIL' },
  { key: 'alacrity', label: 'Alacrity', short: 'ALA' },
  { key: 'wisdom', label: 'Wisdom', short: 'WIS' },
]

const SLOTS: Array<{ key: keyof EquippedSlots; label: string }> = [
  { key: 'weapon', label: 'Weapon' },
  { key: 'offhand', label: 'Off-hand' },
  { key: 'head', label: 'Head' },
  { key: 'chest', label: 'Chest' },
  { key: 'hands', label: 'Hands' },
  { key: 'legs', label: 'Legs' },
  { key: 'accessory_1', label: 'Accessory' },
  { key: 'accessory_2', label: 'Accessory' },
]

// Phones only: the player can shrink the sheet to one line so it doesn't take
// space from the story. Remembered between visits.
const COLLAPSED_KEY = 'twinfates.sheetCollapsed'

function loadCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

export function CharacterPanel({ character, vitals, error }: CharacterPanelProps) {
  const [open, setOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(loadCollapsed)
  const detailsId = useId()

  function toggleCollapsed() {
    const next = !collapsed
    setCollapsed(next)
    setOpen(false)
    try {
      localStorage.setItem(COLLAPSED_KEY, next ? '1' : '0')
    } catch {
      // storage unavailable: the choice just won't be remembered
    }
  }

  if (!character || !vitals) {
    return (
      <aside className="sheet" aria-label="Character sheet">
        <p className={error ? 'sheet-error' : 'muted sheet-loading'}>{error ?? 'Loading your character…'}</p>
      </aside>
    )
  }

  const inventory = character.inventory ?? []
  const byId = new Map(inventory.map((item) => [item.id, item]))
  const equippedIds = new Set(Object.values(character.equipped_slots ?? {}).filter(Boolean))
  const subtitle = [character.race, character.class].filter(Boolean).join(' ')

  return (
    <aside className={`sheet${open ? ' open' : ''}${collapsed ? ' collapsed' : ''}`} aria-label="Character sheet">
      <div className="sheet-summary">
        <div className="sheet-identity">
          <span className="sheet-name">{character.name}</span>
          <span className="sheet-sub">
            Level {character.level}
            {subtitle && ` · ${subtitle}`}
          </span>
        </div>
        <button
          type="button"
          className="button-ghost sheet-toggle"
          aria-expanded={open}
          aria-controls={detailsId}
          onClick={() => setOpen((o) => !o)}
        >
          {open ? 'Hide sheet' : 'Sheet'}
        </button>
        <button
          type="button"
          className="button-ghost sheet-collapse"
          aria-pressed={collapsed}
          aria-label={collapsed ? 'Show stats' : 'Minimize stats'}
          title={collapsed ? 'Show stats' : 'Minimize stats'}
          onClick={toggleCollapsed}
        >
          {collapsed ? 'Show' : '–'}
        </button>
      </div>

      <div className="meters">
        <Meter label="HP" value={vitals.hp} max={vitals.maxHp} tone="hp" />
        <Meter label="WP" value={vitals.wp} max={vitals.maxWp} tone="wp" />
        <Meter
          label="AP"
          value={vitals.ap}
          max={vitals.maxAp}
          tone="ap"
          // overcap_ap is the most AP that can be banked between turns, not bonus AP
          note={vitals.overcapAp > vitals.maxAp ? `bank ${vitals.overcapAp}` : undefined}
          noteTitle="Most AP you can bank between turns"
        />
      </div>
      {error && <p className="sheet-error">{error}</p>}

      <div className="sheet-details" id={detailsId}>
        <Section title="Experience">
          <Meter label="XP" value={character.experience} max={character.next_level_xp} tone="xp" />
          {character.stat_points_available > 0 && (
            <p className="sheet-note">
              {character.stat_points_available} stat point{character.stat_points_available === 1 ? '' : 's'} to spend
            </p>
          )}
          {character.talent_points_available > 0 && (
            <p className="sheet-note">
              {character.talent_points_available} talent point{character.talent_points_available === 1 ? '' : 's'} to spend
            </p>
          )}
        </Section>

        {(character.driving_fate || character.binding_fate) && (
          <Section title="Fates">
            <dl className="sheet-pairs">
              {character.driving_fate && (
                <>
                  <dt>Driving</dt>
                  <dd>{character.driving_fate}</dd>
                </>
              )}
              {character.binding_fate && (
                <>
                  <dt>Binding</dt>
                  <dd>{character.binding_fate}</dd>
                </>
              )}
            </dl>
          </Section>
        )}

        <Section title="Stats">
          <dl className="stat-grid">
            {STATS.map((s) => (
              <div key={s.key} className="stat">
                <dt title={s.label}>{s.short}</dt>
                <dd>{character[s.key]}</dd>
              </div>
            ))}
          </dl>
        </Section>

        <Section title="Status effects">
          {vitals.effects.length === 0 ? (
            <p className="muted sheet-empty">None</p>
          ) : (
            <ul className="sheet-list">
              {vitals.effects.map((e) => (
                <li key={e.id} title={e.instruction}>
                  <span>{formatName(e.effect)}</span>
                  <span className="muted">{effectDetail(e)}</span>
                </li>
              ))}
            </ul>
          )}
        </Section>

        <Section title="Equipped">
          <dl className="sheet-pairs">
            {SLOTS.filter((slot) => character.equipped_slots?.[slot.key]).map((slot) => {
              const item = byId.get(character.equipped_slots[slot.key])
              return (
                <div key={slot.key} className="sheet-pair">
                  <dt>{slot.label}</dt>
                  <dd>{item?.name ?? 'Unknown item'}</dd>
                </div>
              )
            })}
          </dl>
          {equippedIds.size === 0 && <p className="muted sheet-empty">Nothing equipped</p>}
        </Section>

        <Section title="Inventory">
          {inventory.length === 0 ? (
            <p className="muted sheet-empty">Empty</p>
          ) : (
            <ul className="sheet-list">
              {inventory.map((item) => (
                <li key={item.id}>
                  <span>
                    {item.name}
                    {equippedIds.has(item.id) && <span className="tag">equipped</span>}
                  </span>
                  <span className="muted">{itemDetails(item)}</span>
                </li>
              ))}
            </ul>
          )}
        </Section>
      </div>
    </aside>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="sheet-section">
      <h3>{title}</h3>
      {children}
    </section>
  )
}

const BONUS_KEYS: Array<[keyof Item, string]> = [
  ['strength', 'STR'],
  ['dexterity', 'DEX'],
  ['fortitude', 'FOR'],
  ['willpower', 'WIL'],
  ['alacrity', 'ALA'],
  ['wisdom', 'WIS'],
]

function itemDetails(item: Item): string {
  const parts: string[] = []
  if (item.base_defense) parts.push(`${item.base_defense} DEF`)
  for (const [key, short] of BONUS_KEYS) {
    const n = item[key] as number
    if (n) parts.push(`${n > 0 ? '+' : ''}${n} ${short}`)
  }
  if (item.ap_cost) parts.push(`${item.ap_cost} AP`)
  return parts.join(' · ')
}
