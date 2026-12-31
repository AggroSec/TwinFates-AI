import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from '../App'
import { BEGIN_MESSAGE, ENEMIES_FIRST_MESSAGE, stripCreationSignal } from '../api/campaigns'
import { saveSession } from '../api/session'
import type { Campaign, CombatSession, HistoryMessage, TurnStatus } from '../api/types'
import { TURN_POLL_MS } from './turnRecovery'
import { AuthProvider } from '../auth/AuthContext'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const CAMPAIGN_ID = '11111111-1111-1111-1111-111111111111'
const CHARACTER_ID = '22222222-2222-2222-2222-222222222222'

function campaign(overrides: Partial<Campaign> = {}): Campaign {
  return {
    campaign_id: CAMPAIGN_ID,
    name: 'The Drowned Crown',
    status: 'active',
    party: [{ character_id: CHARACTER_ID, user_id: 'u' }],
    theme: 'A sunken city ruled by tide-priests',
    character_creation_complete: true,
    active_combat_id: null,
    ...overrides,
  }
}

interface Fake {
  campaigns: Campaign[]
  history: HistoryMessage[]
  // queued replies for POST /ai/action; a function can throw or delay
  replies: Array<() => Promise<Response>>
  // GET /campaigns/{id}/turn answers in order, the last one repeating; 'offline' throws like fetch does
  turn: Array<TurnStatus | 'offline'>
  // GET /combat/{id}; null answers 404
  combat: CombatSession | null
}

let fake: Fake
let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  saveSession({ token: 't', refreshToken: 'r', userId: 'u', username: 'alice' })
  fake = { campaigns: [campaign()], history: [], replies: [], turn: [{ in_progress: false }], combat: null }
  fetchMock = vi.fn(async (path: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    if (path === '/campaigns' && method === 'GET') return json(200, fake.campaigns)
    if (path === `/campaigns/${CAMPAIGN_ID}/messages`) return json(200, fake.history)
    if (path === `/campaigns/${CAMPAIGN_ID}/turn`) {
      const next = fake.turn.length > 1 ? fake.turn.shift()! : fake.turn[0]
      if (next === 'offline') throw new TypeError('Failed to fetch')
      return json(200, next)
    }
    if (path.startsWith('/combat/')) return fake.combat ? json(200, fake.combat) : json(404, { error: 'not found' })
    if (path === '/ai/action') {
      const next = fake.replies.shift()
      return next ? next() : json(500, { error: 'no reply queued' })
    }
    if (path === '/campaigns' && method === 'POST') {
      return json(201, { campaign_id: CAMPAIGN_ID, character_id: CHARACTER_ID, character_creation_complete: false })
    }
    return json(404, { error: 'not found' })
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => vi.unstubAllGlobals())

// a fight whose current turn is `currentTurn`
const fight = (currentTurn: string): CombatSession => ({
  id: 'combat-1',
  campaign_id: CAMPAIGN_ID,
  status: 'active',
  round: 1,
  combatants: [],
  current_turn: currentTurn,
  turn_order: [currentTurn],
})

const reply = (message: string, extra: object = {}) => () => Promise.resolve(json(200, { message, ...extra }))

// the phone drops the connection: fetch rejects, but the server finishes the
// turn anyway, so by the time we look the history has the reply
const dropped = (historyAfter?: HistoryMessage[]) => () => {
  if (historyAfter) fake.history = historyAfter
  return Promise.reject(new TypeError('Failed to fetch'))
}

// an SSE stream that sends some narration, then the connection breaks
const brokenStream = (body: string, historyAfter: HistoryMessage[]) => () => {
  const encoder = new TextEncoder()
  return Promise.resolve(
    new Response(
      new ReadableStream({
        start(controller) {
          controller.enqueue(encoder.encode(body))
          fake.history = historyAfter
          controller.error(new TypeError('network error'))
        },
      }),
      { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
    ),
  )
}

// an SSE body delivered in awkward pieces, like a real network read
const stream = (body: string) => () => {
  const encoder = new TextEncoder()
  const pieces = body.match(/[\s\S]{1,7}/g) ?? []
  return Promise.resolve(
    new Response(
      new ReadableStream({
        start(controller) {
          for (const p of pieces) controller.enqueue(encoder.encode(p))
          controller.close()
        },
      }),
      { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
    ),
  )
}

function actionBodies() {
  return fetchMock.mock.calls.filter(([path]) => path === '/ai/action').map(([, init]) => JSON.parse(init.body))
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('stripCreationSignal', () => {
  it('removes the signal and reports completion', () => {
    expect(stripCreationSignal('Welcome, Runeblade.\n\nCHARACTER_CREATION_COMPLETE')).toEqual({
      text: 'Welcome, Runeblade.',
      complete: true,
    })
    expect(stripCreationSignal('Tell me more.')).toEqual({ text: 'Tell me more.', complete: false })
  })
})

describe('campaign list', () => {
  it('shows each campaign with its status', async () => {
    fake.campaigns = [
      campaign(),
      campaign({ campaign_id: 'c2', name: 'Ashfall', character_creation_complete: false }),
      campaign({ campaign_id: 'c3', name: 'Ironvale', active_combat_id: 'x' }),
    ]
    renderAt('/')
    const drowned = await screen.findByRole('link', { name: /The Drowned Crown/ })
    expect(within(drowned).getByText('Active')).toBeInTheDocument()
    expect(within(screen.getByRole('link', { name: /Ashfall/ })).getByText('Creating character')).toBeInTheDocument()
    expect(within(screen.getByRole('link', { name: /Ironvale/ })).getByText('In combat')).toBeInTheDocument()
  })
})

describe('new campaign', () => {
  it('requires every field', async () => {
    const user = userEvent.setup()
    renderAt('/campaigns/new')
    await user.type(screen.getByLabelText('Campaign name'), 'Ashfall')
    await user.click(screen.getByRole('button', { name: 'Create and meet the DM' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Fill in all three fields')
    expect(fetchMock).not.toHaveBeenCalledWith('/campaigns', expect.objectContaining({ method: 'POST' }))
  })

  it('creates the campaign and opens character creation with the CLI greeting', async () => {
    fake.campaigns = [campaign({ character_creation_complete: false })]
    fake.replies.push(reply('Welcome, Kael. What drives you?'))
    const user = userEvent.setup()
    renderAt('/campaigns/new')
    await user.type(screen.getByLabelText('Campaign name'), 'The Drowned Crown')
    await user.type(screen.getByLabelText('Theme'), 'A sunken city')
    await user.type(screen.getByLabelText("Your character's name"), 'Kael')
    await user.click(screen.getByRole('button', { name: 'Create and meet the DM' }))

    expect(await screen.findByText('Welcome, Kael. What drives you?')).toBeInTheDocument()
    expect(screen.getByText(/Character creation:/)).toBeInTheDocument()
    expect(actionBodies()).toEqual([
      {
        campaign_id: CAMPAIGN_ID,
        character_id: CHARACTER_ID,
        message: "Hello! I'm ready to create my character. My name is Kael.",
        character_creation: true,
      },
    ])
  })
})

describe('chat', () => {
  it('loads history and renders DM markdown', async () => {
    fake.history = [
      { role: 'user', content: 'I open the door', sequence: 1 },
      { role: 'assistant', content: 'The hinges **scream**.', sequence: 2 },
    ]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByText('I open the door')).toBeInTheDocument()
    expect(screen.getByText('scream').tagName).toBe('STRONG')
  })

  it('sends a narrative turn, shows the thinking indicator, then the reply', async () => {
    let release!: () => void
    fake.replies.push(() => new Promise((resolve) => (release = () => resolve(json(200, { message: 'The tide recedes.' })))))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I wait{Enter}')

    expect(screen.getByText('I wait')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('The DM is thinking')
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()

    release()
    expect(await screen.findByText('The tide recedes.')).toBeInTheDocument()
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
    expect(actionBodies()[0]).toEqual({ campaign_id: CAMPAIGN_ID, character_id: CHARACTER_ID, message: 'I wait' })
  })

  it('shows each part of a story reply as its own bubble, in order', async () => {
    fake.replies.push(
      reply('ignored joined text', {
        messages: [
          { kind: 'text', text: 'That calls for a **Willpower check**.' },
          { kind: 'text', text: 'You rolled 14 against DC 13.' },
          { kind: 'text', text: 'The light flares. Combat begins.' },
        ],
      }),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I steady my mind{Enter}')

    const last = await screen.findByText('The light flares. Combat begins.')
    const first = screen.getByText('Willpower check').closest('.bubble')!
    const second = screen.getByText('You rolled 14 against DC 13.').closest('.bubble')!
    expect(new Set([first, second, last.closest('.bubble')]).size).toBe(3)
    expect(first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(second.compareDocumentPosition(last) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(screen.queryByText('ignored joined text')).not.toBeInTheDocument()
  })

  it('shows combat log lines from a story reply between the DM bubbles', async () => {
    fake.replies.push(
      reply('ignored', {
        messages: [
          { kind: 'text', text: 'Roll Willpower.' },
          { kind: 'log', text: '🎲 1d20: [14] = 14' },
          { kind: 'text', text: 'You hold firm.' },
        ],
      }),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I resist{Enter}')

    const after = await screen.findByText('You hold firm.')
    const log = screen.getByText('🎲 1d20: [14] = 14').closest('.log-line')!
    expect(log).not.toBeNull()
    expect(log.closest('.bubble')).toBeNull()
    const before = screen.getByText('Roll Willpower.')
    expect(before.compareDocumentPosition(log) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(log.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('shows combat log lines from history', async () => {
    fake.history = [
      { role: 'user', content: 'I swing', sequence: 1 },
      { role: 'log', content: 'Shadow Lurker −19 HP · HP 0/20\n☠ Shadow Lurker dies (enemies left: 0)', sequence: 2 },
    ]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    const line = await screen.findByText('☠ Shadow Lurker dies (enemies left: 0)')
    expect(line.closest('.log-line')).toHaveTextContent('Shadow Lurker −19 HP · HP 0/20')
  })

  it('strips the creation signal, switches to narrative, and starts the story for the player', async () => {
    fake.campaigns = [campaign({ character_creation_complete: false })]
    fake.history = [{ role: 'assistant', content: 'Choose your fates.', sequence: 1 }]
    fake.replies.push(reply('Your fates are bound.\nCHARACTER_CREATION_COMPLETE'), reply('You wake on a beach.'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'Vengeance and duty{Enter}')

    // the opening scene arrives without the player typing anything else
    expect(await screen.findByText('You wake on a beach.')).toBeInTheDocument()
    expect(screen.getByText('Your fates are bound.')).toBeInTheDocument()
    expect(screen.queryByText(/CHARACTER_CREATION_COMPLETE/)).not.toBeInTheDocument()
    expect(screen.getByText(/Character creation complete/)).toBeInTheDocument()
    expect(screen.queryByText(/Character creation:/)).not.toBeInTheDocument()
    expect(screen.getByText(BEGIN_MESSAGE)).toBeInTheDocument()

    const [first, second] = actionBodies()
    expect(first.character_creation).toBe(true)
    expect(second).toEqual({ campaign_id: CAMPAIGN_ID, character_id: CHARACTER_ID, message: BEGIN_MESSAGE })
  })

  it('shows an error with retry, and retry resends without duplicating the message', async () => {
    fake.replies.push(() => Promise.resolve(json(500, { error: 'internal server error' })), reply('Second time lucky.'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I pray{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent('internal server error')
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('Second time lucky.')).toBeInTheDocument()
    expect(screen.getAllByText('I pray')).toHaveLength(1)
    expect(actionBodies().map((b) => b.message)).toEqual(['I pray', 'I pray'])
  })

  it('switches to combat when a reply starts a fight, then streams the next turn', async () => {
    fake.replies.push(
      reply('Steel rings out!', { combat_id: 'combat-1' }),
      stream(
        'data: Round 1\\n\\nYou slash the bandit.\n\n' +
          'event: log\ndata: 🎲 1d20: [17] = 17\\nBandit −6 HP · HP 4/10\n\n' +
          'data: The bandit staggers.\n\n' +
          'event: meta\ndata: {"message":"The bandit staggers.","combat_id":"combat-1"}\n\n',
      ),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I draw my blade{Enter}')

    expect(await screen.findByText(/Combat has begun/)).toBeInTheDocument()
    expect(screen.getByText(/In combat: describe your action/)).toBeInTheDocument()

    await user.type(screen.getByLabelText('Your message'), 'I attack the bandit{Enter}')
    expect(await screen.findByText('The bandit staggers.')).toBeInTheDocument()
    // escaped newlines become real paragraphs
    expect(screen.getByText('Round 1').tagName).toBe('P')
    expect(screen.getByText('You slash the bandit.').tagName).toBe('P')
    // the log line arrives as its own muted entry, not a DM bubble
    const log = screen.getByText('Bandit −6 HP · HP 4/10').closest('.log-line')!
    expect(log).toHaveTextContent('🎲 1d20: [17] = 17')
    expect(log.closest('.bubble')).toBeNull()
    expect(screen.getByText(/In combat: describe your action/)).toBeInTheDocument()
    expect(actionBodies()[1]).toEqual({
      campaign_id: CAMPAIGN_ID,
      character_id: CHARACTER_ID,
      combat_id: 'combat-1',
      message: 'I attack the bandit',
    })
  })

  it('lets the enemies act at once when a fight starts on their turn', async () => {
    fake.combat = fight('npc-1')
    fake.replies.push(
      reply('Shadows peel off the walls!', { combat_id: 'combat-1' }),
      stream('data: The lurker lunges at you.\n\nevent: meta\ndata: {"message":"","combat_id":"combat-1"}\n\n'),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I open the crypt{Enter}')

    expect(await screen.findByText('The lurker lunges at you.')).toBeInTheDocument()
    // sent for the player, and shown as a system line rather than their bubble
    expect(screen.getByText(ENEMIES_FIRST_MESSAGE).className).toBe('chat-system')
    expect(actionBodies()[1]).toEqual({
      campaign_id: CAMPAIGN_ID,
      character_id: CHARACTER_ID,
      combat_id: 'combat-1',
      message: ENEMIES_FIRST_MESSAGE,
    })
  })

  it('waits for the player when a fight starts on their turn', async () => {
    fake.combat = fight(CHARACTER_ID)
    fake.replies.push(reply('Steel rings out!', { combat_id: 'combat-1' }))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I draw my blade{Enter}')

    expect(await screen.findByText(/Combat has begun/)).toBeInTheDocument()
    await screen.findByText(/In combat: describe your action/)
    expect(actionBodies()).toHaveLength(1)
    expect(screen.queryByText(ENEMIES_FIRST_MESSAGE)).not.toBeInTheDocument()
  })

  it('shows the enemies-first message from history as a system line', async () => {
    fake.history = [{ role: 'user', content: ENEMIES_FIRST_MESSAGE, sequence: 1 }]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect((await screen.findByText(ENEMIES_FIRST_MESSAGE)).className).toBe('chat-system')
  })

  it('returns to narrative mode when the meta says combat ended', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.replies.push(
      stream('data: The last bandit falls.\n\nevent: meta\ndata: {"message":"","combat_ended":true}\n\n'),
      reply('You catch your breath.'),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'Finish him{Enter}')

    expect(await screen.findByText('Combat has ended.')).toBeInTheDocument()
    expect(screen.queryByText(/In combat:/)).not.toBeInTheDocument()

    await user.type(screen.getByLabelText('Your message'), 'I loot the camp{Enter}')
    await screen.findByText('You catch your breath.')
    expect(actionBodies()[1].combat_id).toBeUndefined()
  })

  it('keeps the fight after a turn error when the server says it is still on', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.replies.push(stream('event: error\ndata: The DM took too long (over 5 minutes) and the turn was stopped.\n\n'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I parry{Enter}')

    expect(await screen.findByText(/took too long.*Your action is back in the box/)).toBeInTheDocument()
    expect(screen.queryByText(/Returning to narrative mode/)).not.toBeInTheDocument()
    expect(screen.getByText(/In combat: describe your action/)).toBeInTheDocument()
    expect(screen.getByLabelText('Your message')).toHaveValue('I parry')
  })

  it('drops to narrative mode on a turn error when the fight is over on the server', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.replies.push(() => {
      fake.campaigns = [campaign()]
      return stream('event: error\ndata: upstream model failed\n\n')()
    })
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I parry{Enter}')

    expect(await screen.findByText(/upstream model failed.*Returning to narrative mode/)).toBeInTheDocument()
    expect(screen.queryByText(/In combat:/)).not.toBeInTheDocument()
    expect(screen.getByLabelText('Your message')).toHaveValue('I parry')
  })

  it('checks on a combat turn whose stream closed without a meta event instead of dropping the fight', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.replies.push(() => {
      fake.history = [
        { role: 'user', content: 'I swing', sequence: 1 },
        { role: 'assistant', content: 'You swing— and the blade bites.', sequence: 3, combat: true },
      ]
      return stream('data: You swing—\n\n')()
    })
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I swing{Enter}')

    expect(await screen.findByText('You swing— and the blade bites.')).toBeInTheDocument()
    expect(screen.getByText(/In combat: describe your action/)).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(actionBodies()).toHaveLength(1)
  })

  it('recovers a combat turn whose stream broke mid-turn', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.replies.push(
      brokenStream('data: The bandit lunges—\n\n', [
        { role: 'user', content: 'I block', sequence: 1 },
        { role: 'assistant', content: 'The bandit lunges— and you turn the blow aside.', sequence: 3, combat: true },
      ]),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I block{Enter}')

    expect(await screen.findByText('The bandit lunges— and you turn the blow aside.')).toBeInTheDocument()
    expect(screen.getByText(/In combat: describe your action/)).toBeInTheDocument()
    expect(actionBodies()).toHaveLength(1)
  })

  it('shows the reply the server finished after the connection dropped, without resending', async () => {
    fake.history = [{ role: 'assistant', content: 'The gate looms.', sequence: 1 }]
    fake.replies.push(
      dropped([
        { role: 'assistant', content: 'The gate looms.', sequence: 1 },
        { role: 'user', content: 'I knock', sequence: 2 },
        { role: 'assistant', content: 'A slot in the gate slides open.', sequence: 3 },
      ]),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I knock{Enter}')

    expect(await screen.findByText('A slot in the gate slides open.')).toBeInTheDocument()
    expect(screen.getAllByText('I knock')).toHaveLength(1)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(actionBodies()).toHaveLength(1)
  })

  it('offers to check for the reply while still offline, and checks when the page is visible again', async () => {
    fake.turn = ['offline']
    fake.replies.push(
      dropped([
        { role: 'user', content: 'I knock', sequence: 1 },
        { role: 'assistant', content: 'A slot in the gate slides open.', sequence: 2 },
      ]),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I knock{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent('Lost connection. The DM may still be finishing your turn.')
    expect(screen.getByRole('button', { name: 'Check for reply' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()

    // back online and back in the tab
    fake.turn = [{ in_progress: false }]
    Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(await screen.findByText('A slot in the gate slides open.')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(actionBodies()).toHaveLength(1)
  })

  it('checks when the button is pressed', async () => {
    fake.turn = ['offline']
    fake.replies.push(
      dropped([
        { role: 'user', content: 'I knock', sequence: 1 },
        { role: 'assistant', content: 'Nobody answers.', sequence: 2 },
      ]),
    )
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I knock{Enter}')
    await screen.findByRole('button', { name: 'Check for reply' })

    fake.turn = [{ in_progress: false }]
    await user.click(screen.getByRole('button', { name: 'Check for reply' }))
    expect(await screen.findByText('Nobody answers.')).toBeInTheDocument()
  })

  it('shows a timeout the server recorded while the player was away, and retry does not duplicate the message', async () => {
    const timeout = 'The DM took too long (over 5 minutes) and the turn was stopped.'
    fake.turn = [{ in_progress: false, last_error: timeout }]
    fake.replies.push(dropped([{ role: 'user', content: 'I pray', sequence: 1 }]), reply('The gods answer.'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I pray{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent(timeout)
    fake.turn = [{ in_progress: false }]
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('The gods answer.')).toBeInTheDocument()
    expect(screen.getAllByText('I pray')).toHaveLength(1)
  })

  it('shows a timeout when the player is still connected', async () => {
    const timeout = 'The DM took too long (over 5 minutes) and the turn was stopped.'
    fake.replies.push(() => Promise.resolve(json(504, { error: timeout })))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I pray{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent(timeout)
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  it('says so when the message never reached the server, and retry puts it back in the chat', async () => {
    fake.history = [{ role: 'assistant', content: 'The gate looms.', sequence: 1 }]
    fake.replies.push(dropped(), reply('A slot slides open.'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I knock{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent("didn't reach the server")
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('A slot slides open.')).toBeInTheDocument()
    expect(screen.getAllByText('I knock')).toHaveLength(1)
  })

  it('treats a 409 (a turn already running) as a turn to wait for, not an error', async () => {
    fake.replies.push(() => {
      fake.history = [
        { role: 'user', content: 'I knock', sequence: 1 },
        { role: 'assistant', content: 'Footsteps approach.', sequence: 2 },
      ]
      return Promise.resolve(json(409, { error: 'the DM is still finishing your last turn' }))
    })
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I knock{Enter}')
    expect(await screen.findByText('Footsteps approach.')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('on load, waits for a turn still running from before the page was closed', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      fake.history = [{ role: 'user', content: 'I knock', sequence: 1 }]
      fake.turn = [{ in_progress: true }]
      renderAt(`/campaigns/${CAMPAIGN_ID}`)
      expect(await screen.findByText(/The DM is still finishing your turn/)).toBeInTheDocument()

      fake.turn = [{ in_progress: false }]
      fake.history = [
        { role: 'user', content: 'I knock', sequence: 1 },
        { role: 'assistant', content: 'Footsteps approach.', sequence: 2 },
      ]
      await act(async () => {
        await vi.advanceTimersByTimeAsync(TURN_POLL_MS)
      })
      expect(await screen.findByText('Footsteps approach.')).toBeInTheDocument()
      expect(screen.queryByRole('status')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  it('on load, reports a turn that failed while the page was closed', async () => {
    fake.history = [{ role: 'user', content: 'I knock', sequence: 1 }]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByRole('alert')).toHaveTextContent("The DM didn't reply to that turn.")
  })

  it('resumes a fight in progress on reload', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    fake.history = [{ role: 'assistant', content: 'The bandit circles you.', sequence: 4, combat: true }]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByText(/In combat: describe your action/)).toBeInTheDocument()
    expect(screen.getByText('The bandit circles you.').closest('.bubble')).toHaveClass('bubble-combat')
  })

  it('reports a campaign that is not in your list', async () => {
    fake.campaigns = []
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByRole('alert')).toHaveTextContent('Campaign not found')
  })
})
