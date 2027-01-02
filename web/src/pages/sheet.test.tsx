import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from '../App'
import { END_TURN_MESSAGE } from '../api/campaigns'
import { saveSession } from '../api/session'
import type { Campaign, Character, Combatant, CombatSession, StatusEffect } from '../api/types'
import { AuthProvider } from '../auth/AuthContext'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const CAMPAIGN_ID = '11111111-1111-1111-1111-111111111111'
const CHARACTER_ID = '22222222-2222-2222-2222-222222222222'
const COMBAT_ID = '33333333-3333-3333-3333-333333333333'

const campaign = (overrides: Partial<Campaign> = {}): Campaign => ({
  campaign_id: CAMPAIGN_ID,
  name: 'The Drowned Crown',
  status: 'active',
  party: [{ character_id: CHARACTER_ID, user_id: 'u' }],
  theme: 'A sunken city',
  character_creation_complete: true,
  active_combat_id: null,
  ...overrides,
})

const item = (id: string, name: string, extra: object = {}) => ({
  id,
  name,
  type: 'weapon',
  armor_type: 'none',
  base_defense: 0,
  ap_cost: 0,
  strength: 0,
  dexterity: 0,
  fortitude: 0,
  willpower: 0,
  alacrity: 0,
  wisdom: 0,
  ...extra,
})

const character = (overrides: Partial<Character> = {}): Character => ({
  id: CHARACTER_ID,
  user_id: 'u',
  name: 'Grias',
  race: 'Human',
  class: 'Runeblade',
  level: 1,
  experience: 40,
  next_level_xp: 100,
  driving_fate: 'Vengeance',
  binding_fate: 'Oathbound',
  strength: 15,
  dexterity: 11,
  fortitude: 10,
  willpower: 10,
  alacrity: 10,
  wisdom: 15,
  current_hp: 55,
  max_hp: 55,
  current_wp: 30,
  max_wp: 34,
  action_points: 6,
  max_ap: 6,
  overcap_ap: 0,
  talent_points_available: 0,
  stat_points_available: 0,
  talents_invested: null,
  inventory: [
    item('i1', 'Iron Cleaver', { ap_cost: 1, strength: 2 }),
    item('i2', 'Brigandine', { type: 'armor', armor_type: 'medium', base_defense: 5, fortitude: 2 }),
    item('i3', 'Rope'),
  ],
  equipped_slots: {
    head: '',
    chest: 'i2',
    legs: '',
    hands: '',
    weapon: 'i1',
    offhand: '',
    accessory_1: '',
    accessory_2: '',
  },
  ...overrides,
})

interface Fake {
  campaigns: Campaign[]
  // each GET /characters/{id} takes the next one; the last one repeats
  characters: Array<Character | 'fail'>
  effects: StatusEffect[] | null
  combat: CombatSession | null
  replies: string[]
  // SSE bodies for combat turns (POST /ai/action with a combat_id)
  streams: string[]
  // the next story message is refused: the campaign has a fight
  fightInProgress?: boolean
}

let fake: Fake
let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  saveSession({ token: 't', refreshToken: 'r', userId: 'u', username: 'alice' })
  fake = { campaigns: [campaign()], characters: [character()], effects: null, combat: null, replies: [], streams: [] }
  fetchMock = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === '/campaigns') return json(200, fake.campaigns)
    if (path === `/campaigns/${CAMPAIGN_ID}/messages`) return json(200, [])
    if (path === `/characters/${CHARACTER_ID}`) {
      const next = fake.characters.length > 1 ? fake.characters.shift()! : fake.characters[0]
      return next === 'fail' ? json(500, { error: 'internal server error' }) : json(200, next)
    }
    if (path === `/characters/${CHARACTER_ID}/status_effects`) return json(200, fake.effects)
    if (path === `/combat/${COMBAT_ID}`) return fake.combat ? json(200, fake.combat) : json(404, { error: 'not found' })
    if (path === '/ai/action') {
      const body = JSON.parse(String(init?.body ?? '{}'))
      if (body.combat_id) {
        return new Response(fake.streams.shift() ?? 'event: error\ndata: no stream queued\n\n', {
          status: 200,
          headers: { 'Content-Type': 'text/event-stream' },
        })
      }
      if (fake.fightInProgress) {
        fake.fightInProgress = false
        fake.campaigns = [campaign({ active_combat_id: COMBAT_ID })]
        return json(409, { error: 'a fight is in progress', combat_id: COMBAT_ID })
      }
      return json(200, { message: fake.replies.shift() ?? 'The DM nods.' })
    }
    return json(404, { error: 'not found' })
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => vi.unstubAllGlobals())

function renderChat() {
  return render(
    <MemoryRouter initialEntries={[`/campaigns/${CAMPAIGN_ID}`]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const meter = (label: string) => screen.getByRole('meter', { name: label })
const sheet = () => screen.getByRole('complementary', { name: 'Character sheet' })

describe('character sheet', () => {
  it('shows the server’s numbers: vitals, stats, fates, gear and effects', async () => {
    fake.effects = [
      { id: 'e1', effect: 'defensive_stance', duration: 1, persists: false, is_active: true, instruction: '+2 AC' },
      { id: 'e2', effect: 'blessed', duration: 0, persists: true, is_active: true, instruction: '' },
      { id: 'e3', effect: 'expired', duration: 0, persists: false, is_active: false, instruction: '' },
    ]
    renderChat()
    expect(await screen.findByText('Grias')).toBeInTheDocument()
    const s = sheet()
    expect(within(s).getByText(/Level 1 · Human Runeblade/)).toBeInTheDocument()

    expect(meter('HP')).toHaveAttribute('aria-valuenow', '55')
    expect(within(s).getByText('55/55')).toBeInTheDocument()
    expect(within(s).getByText('30/34')).toBeInTheDocument()
    expect(within(s).getByText('6/6')).toBeInTheDocument()
    expect(within(s).getByText('40/100')).toBeInTheDocument()

    expect(within(s).getByText('STR').nextSibling).toHaveTextContent('15')
    expect(within(s).getByText('Vengeance')).toBeInTheDocument()
    expect(within(s).getByText('Oathbound')).toBeInTheDocument()

    // equipped slots hold item ids; the sheet shows the names
    expect(within(s).getByText('Weapon').nextSibling).toHaveTextContent('Iron Cleaver')
    expect(within(s).getByText('Chest').nextSibling).toHaveTextContent('Brigandine')
    expect(within(s).getByText('5 DEF · +2 FOR')).toBeInTheDocument()
    expect(within(s).getByText('Rope')).toBeInTheDocument()

    expect(within(s).getByText('Defensive stance')).toBeInTheDocument()
    expect(within(s).getByText('1 turn')).toBeInTheDocument()
    expect(within(s).getByText('lasting')).toBeInTheDocument()
    expect(within(s).queryByText('Expired')).not.toBeInTheDocument()
  })

  it('opens and closes the full sheet on phones', async () => {
    const user = userEvent.setup()
    renderChat()
    const toggle = await screen.findByRole('button', { name: 'Sheet' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await user.click(toggle)
    expect(screen.getByRole('button', { name: 'Hide sheet' })).toHaveAttribute('aria-expanded', 'true')
    expect(sheet()).toHaveClass('open')
  })

  it('minimizes to one line on phones, and remembers it', async () => {
    const user = userEvent.setup()
    localStorage.removeItem('twinfates.sheetCollapsed')
    const { unmount } = renderChat()
    await screen.findByText('55/55')
    await user.click(screen.getByRole('button', { name: 'Minimize stats' }))
    expect(sheet()).toHaveClass('collapsed')
    expect(screen.getByRole('button', { name: 'Show stats' })).toHaveAttribute('aria-pressed', 'true')
    unmount()

    renderChat()
    await screen.findByText('55/55')
    expect(sheet()).toHaveClass('collapsed')
    await user.click(screen.getByRole('button', { name: 'Show stats' }))
    expect(sheet()).not.toHaveClass('collapsed')
    expect(localStorage.getItem('twinfates.sheetCollapsed')).toBe('0')
  })

  it('shows the AP bank limit and unspent stat and talent points', async () => {
    fake.characters = [character({ action_points: 7, max_ap: 5, overcap_ap: 8, talent_points_available: 1, stat_points_available: 5 })]
    renderChat()
    // banked AP can sit above max; overcap_ap is the ceiling, not bonus AP
    expect(await screen.findByText('7/5')).toBeInTheDocument()
    expect(screen.getByText(/bank 8/)).toBeInTheDocument()
    expect(screen.getByText('1 talent point to spend')).toBeInTheDocument()
    expect(screen.getByText('5 stat points to spend')).toBeInTheDocument()
  })

  it('refreshes after each DM reply, since tools may have changed the numbers', async () => {
    const user = userEvent.setup()
    fake.characters = [character(), character({ current_hp: 48, experience: 65 })]
    renderChat()
    await screen.findByText('55/55')
    await user.type(screen.getByLabelText('Your message'), 'I drink the strange potion')
    await user.click(screen.getByRole('button', { name: 'Send' }))
    expect(await within(sheet()).findByText('48/55')).toBeInTheDocument()
    expect(within(sheet()).getByText('65/100')).toBeInTheDocument()
  })

  it('uses the live combat numbers during a fight', async () => {
    fake.campaigns = [campaign({ active_combat_id: COMBAT_ID })]
    fake.combat = {
      id: COMBAT_ID,
      campaign_id: CAMPAIGN_ID,
      status: 'active',
      round: 2,
      current_turn: CHARACTER_ID,
      turn_order: [CHARACTER_ID],
      combatants: [
        {
          id: CHARACTER_ID,
          name: 'Grias',
          type: 'player',
          hp: 40,
          max_hp: 55,
          wp: 34,
          max_wp: 34,
          ap: 2,
          max_ap: 6,
          overcap_ap: 0,
          initiative: 11,
          ac: 15,
          is_alive: true,
          is_defending: false,
          status_effects: [],
        },
      ],
    }
    renderChat()
    expect(await within(await screen.findByRole('complementary', { name: 'Character sheet' })).findByText('40/55')).toBeInTheDocument()
    expect(within(sheet()).getByText('2/6')).toBeInTheDocument()
    expect(fetchMock.mock.calls.some(([path]) => path === `/combat/${COMBAT_ID}`)).toBe(true)
  })

  it('keeps the last good sheet and says so when a refresh fails', async () => {
    const user = userEvent.setup()
    fake.characters = [character(), 'fail']
    renderChat()
    await screen.findByText('55/55')
    await user.type(screen.getByLabelText('Your message'), 'hello')
    await user.click(screen.getByRole('button', { name: 'Send' }))
    expect(await screen.findByText(/Couldn't update your character/)).toBeInTheDocument()
    expect(within(sheet()).getByText('55/55')).toBeInTheDocument()
  })
})

const ENEMY_ID = '44444444-4444-4444-4444-444444444444'

const fighter = (overrides: Partial<Combatant>): Combatant => ({
  id: CHARACTER_ID,
  name: 'Grias',
  type: 'player',
  hp: 40,
  max_hp: 55,
  wp: 34,
  max_wp: 34,
  ap: 2,
  max_ap: 6,
  overcap_ap: 0,
  initiative: 11,
  ac: 15,
  is_alive: true,
  is_defending: false,
  status_effects: [],
  ...overrides,
})

function fight(overrides: Partial<CombatSession> = {}): CombatSession {
  return {
    id: COMBAT_ID,
    campaign_id: CAMPAIGN_ID,
    status: 'active',
    round: 2,
    current_turn: ENEMY_ID,
    turn_order: [ENEMY_ID, CHARACTER_ID],
    combatants: [
      fighter({ is_defending: true }),
      fighter({
        id: ENEMY_ID,
        name: 'Varrick',
        type: 'npc',
        hp: 24,
        max_hp: 40,
        wp: 0,
        max_wp: 0,
        ap: 3,
        max_ap: 3,
        ac: 12,
        status_effects: [
          { id: 'n1', effect: 'bleeding', duration: 2, persists: false, is_active: true, instruction: '' },
          { id: 'n2', effect: 'stale', duration: 0, persists: false, is_active: false, instruction: '' },
        ],
      }),
    ],
    ...overrides,
  }
}

const panel = () => screen.getByRole('region', { name: 'Combat' })

describe('combat panel', () => {
  beforeEach(() => {
    fake.campaigns = [campaign({ active_combat_id: COMBAT_ID })]
    fake.combat = fight()
  })

  it('shows the round, whose turn it is, and each fighter in turn order', async () => {
    fake.effects = [{ id: 'p1', effect: 'defensive_stance', duration: 1, persists: false, is_active: true, instruction: '' }]
    renderChat()
    const p = await screen.findByRole('region', { name: 'Combat' })
    expect(within(p).getByText(/Round 2/)).toBeInTheDocument()
    expect(within(p).getByText('Varrick’s turn')).toBeInTheDocument()
    // the panel replaces the generic combat banner once the fight has loaded
    expect(screen.queryByText(/In combat: describe your action/)).not.toBeInTheDocument()

    const cards = within(p).getAllByRole('listitem').filter((li) => li.classList.contains('combatant'))
    expect(cards.map((c) => c.querySelector('.combatant-name')?.firstChild?.textContent)).toEqual(['Varrick', 'Grias'])
    const [enemy, me] = cards
    expect(enemy).toHaveAttribute('aria-current', 'true')
    expect(enemy).toHaveClass('combatant-enemy')
    expect(within(enemy).getByText('AC 12')).toBeInTheDocument()
    expect(within(enemy).getByRole('meter', { name: 'Varrick HP' })).toHaveAttribute('aria-valuenow', '24')
    expect(within(enemy).queryByRole('meter', { name: 'Varrick WP' })).not.toBeInTheDocument()
    expect(within(enemy).getByText('Bleeding')).toBeInTheDocument()
    expect(within(enemy).queryByText('Stale')).not.toBeInTheDocument()

    expect(me).not.toHaveAttribute('aria-current')
    expect(within(me).getByText('you')).toBeInTheDocument()
    expect(within(me).getByText('defending')).toBeInTheDocument()
    // the player's effects come from the status-effects table
    expect(within(me).getByText('Defensive stance')).toBeInTheDocument()
  })

  it('says when it is your turn and marks fallen fighters', async () => {
    const f = fight({ current_turn: CHARACTER_ID })
    f.combatants[1].is_alive = false
    f.combatants[1].hp = 0
    fake.combat = f
    renderChat()
    expect(await screen.findByText('Your turn')).toBeInTheDocument()
    expect(within(panel()).getByText('down')).toBeInTheDocument()
  })

  it('opens the fighter list on phones', async () => {
    const user = userEvent.setup()
    renderChat()
    const toggle = await screen.findByRole('button', { name: 'Fighters' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await user.click(toggle)
    expect(panel()).toHaveClass('open')
  })

  it('End turn sends the end-turn message as a combat turn, and refreshes the fight', async () => {
    const user = userEvent.setup()
    fake.streams = ['data: Varrick steps back.\n\nevent: meta\ndata: {"message":"","combat_id":"' + COMBAT_ID + '"}\n\n']
    renderChat()
    await screen.findByRole('region', { name: 'Combat' })
    const before = fetchMock.mock.calls.filter(([path]) => path === `/combat/${COMBAT_ID}`).length
    fake.combat = fight({ round: 3, current_turn: CHARACTER_ID })
    await user.click(screen.getByRole('button', { name: 'End turn' }))

    expect(await screen.findByText('Varrick steps back.')).toBeInTheDocument()
    const sent = fetchMock.mock.calls.filter(([path]) => path === '/ai/action').map(([, init]) => JSON.parse(init.body))
    expect(sent).toEqual([{ campaign_id: CAMPAIGN_ID, character_id: CHARACTER_ID, combat_id: COMBAT_ID, message: END_TURN_MESSAGE }])
    expect(await within(panel()).findByText(/Round 3/)).toBeInTheDocument()
    expect(fetchMock.mock.calls.filter(([path]) => path === `/combat/${COMBAT_ID}`).length).toBeGreaterThan(before)
  })

  it('collapses to a short summary when the fight ends', async () => {
    const user = userEvent.setup()
    fake.streams = ['data: Varrick falls.\n\nevent: meta\ndata: {"message":"","combat_ended":true}\n\n']
    renderChat()
    await screen.findByRole('region', { name: 'Combat' })
    fake.combat = null
    await user.type(screen.getByLabelText('Your message'), 'I finish him')
    await user.click(screen.getByRole('button', { name: 'Send' }))

    expect(await screen.findByText('⚔ The fight is over after 2 rounds.')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Combat' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'End turn' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText(/The fight is over/)).not.toBeInTheDocument()
  })

  it('has no End turn button outside combat', async () => {
    fake.campaigns = [campaign()]
    renderChat()
    await screen.findByText('55/55')
    expect(screen.queryByRole('button', { name: 'End turn' })).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Combat' })).not.toBeInTheDocument()
  })

  it('goes back to a fight it did not know about when a story message is refused', async () => {
    const user = userEvent.setup()
    fake.campaigns = [campaign()]
    fake.combat = fight()
    fake.fightInProgress = true
    renderChat()
    await screen.findByText('55/55')
    await user.type(screen.getByLabelText('Your message'), 'I wander off to the tavern')
    await user.click(screen.getByRole('button', { name: 'Send' }))

    expect(await screen.findByText(/A fight is in progress. Back to it/)).toBeInTheDocument()
    expect(await screen.findByRole('region', { name: 'Combat' })).toBeInTheDocument()
    expect(screen.getByLabelText('Your message')).toHaveValue('I wander off to the tavern')
    // the refused message isn't left in the chat as if it was sent
    expect(screen.queryAllByText('I wander off to the tavern', { ignore: 'textarea' })).toHaveLength(0)
  })
})
