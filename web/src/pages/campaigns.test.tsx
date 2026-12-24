import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from '../App'
import { stripCreationSignal } from '../api/campaigns'
import { saveSession } from '../api/session'
import type { Campaign, HistoryMessage } from '../api/types'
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
}

let fake: Fake
let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  saveSession({ token: 't', refreshToken: 'r', userId: 'u', username: 'alice' })
  fake = { campaigns: [campaign()], history: [], replies: [] }
  fetchMock = vi.fn(async (path: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    if (path === '/campaigns' && method === 'GET') return json(200, fake.campaigns)
    if (path === `/campaigns/${CAMPAIGN_ID}/messages`) return json(200, fake.history)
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

const reply = (message: string, extra: object = {}) => () => Promise.resolve(json(200, { message, ...extra }))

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

  it('strips the creation signal and switches to narrative mode', async () => {
    fake.campaigns = [campaign({ character_creation_complete: false })]
    fake.history = [{ role: 'assistant', content: 'Choose your fates.', sequence: 1 }]
    fake.replies.push(reply('Your fates are bound.\nCHARACTER_CREATION_COMPLETE'), reply('You wake on a beach.'))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'Vengeance and duty{Enter}')

    expect(await screen.findByText('Your fates are bound.')).toBeInTheDocument()
    expect(screen.queryByText(/CHARACTER_CREATION_COMPLETE/)).not.toBeInTheDocument()
    expect(screen.getByText(/Character creation complete/)).toBeInTheDocument()
    expect(screen.queryByText(/Character creation:/)).not.toBeInTheDocument()

    await user.type(screen.getByLabelText('Your message'), 'I look around{Enter}')
    await screen.findByText('You wake on a beach.')
    const [first, second] = actionBodies()
    expect(first.character_creation).toBe(true)
    expect(second.character_creation).toBeUndefined()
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

  it('locks the input when combat starts', async () => {
    fake.replies.push(reply('Steel rings out!', { combat_id: 'combat-1' }))
    const user = userEvent.setup()
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    await user.type(await screen.findByLabelText('Your message'), 'I draw my blade{Enter}')

    expect(await screen.findByText(/Combat has begun/)).toBeInTheDocument()
    expect(screen.queryByLabelText('Your message')).not.toBeInTheDocument()
    expect(screen.getByText(/You're in combat/)).toBeInTheDocument()
  })

  it('resumes into the combat notice when a fight is already active', async () => {
    fake.campaigns = [campaign({ active_combat_id: 'combat-1' })]
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByText(/You're in combat/)).toBeInTheDocument()
  })

  it('reports a campaign that is not in your list', async () => {
    fake.campaigns = []
    renderAt(`/campaigns/${CAMPAIGN_ID}`)
    expect(await screen.findByRole('alert')).toHaveTextContent('Campaign not found')
  })
})
