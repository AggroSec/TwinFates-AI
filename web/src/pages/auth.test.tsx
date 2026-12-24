import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from '../App'
import { saveSession } from '../api/session'
import { AuthProvider } from '../auth/AuthContext'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

let fetchMock: ReturnType<typeof vi.fn>
beforeEach(() => {
  fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => vi.unstubAllGlobals())

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const PASSPHRASE = 'correct horse battery staple'

describe('routing', () => {
  it('sends logged-out visitors to the login page', () => {
    renderAt('/')
    expect(screen.getByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('shows the home page when a session exists', () => {
    saveSession({ token: 't', refreshToken: 'r', userId: 'u', username: 'alice' })
    renderAt('/')
    expect(screen.getByRole('heading', { name: 'Welcome, alice' })).toBeInTheDocument()
  })
})

describe('register', () => {
  it('blocks passwords under 15 characters without calling the server', async () => {
    const user = userEvent.setup()
    renderAt('/register')
    await user.type(screen.getByLabelText('Username'), 'alice')
    await user.type(screen.getByLabelText('Password'), 'short pass')
    await user.type(screen.getByLabelText('Confirm password'), 'short pass')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(screen.getByRole('alert')).toHaveTextContent('at least 15 characters')
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('counts characters like the server does, not UTF-16 units', async () => {
    const user = userEvent.setup()
    renderAt('/register')
    // 14 emoji = 14 characters to Go, but 28 UTF-16 units to String.length
    await user.type(screen.getByLabelText('Password'), '🐉'.repeat(14))
    expect(screen.getByText(/14\/15/)).toBeInTheDocument()
  })

  it('blocks mismatched confirmation', async () => {
    const user = userEvent.setup()
    renderAt('/register')
    await user.type(screen.getByLabelText('Username'), 'alice')
    await user.type(screen.getByLabelText('Password'), PASSPHRASE)
    await user.type(screen.getByLabelText('Confirm password'), PASSPHRASE + '!')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(screen.getByRole('alert')).toHaveTextContent('do not match')
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('registers, logs in, and lands on the home page', async () => {
    fetchMock
      .mockResolvedValueOnce(json(201, { user_id: 'u1', username: 'alice', created_at: '' }))
      .mockResolvedValueOnce(json(200, { token: 't', user_id: 'u1', refresh_token: 'r' }))
    const user = userEvent.setup()
    renderAt('/register')
    await user.type(screen.getByLabelText('Username'), 'alice')
    await user.type(screen.getByLabelText('Password'), PASSPHRASE)
    await user.type(screen.getByLabelText('Confirm password'), PASSPHRASE)
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(await screen.findByRole('heading', { name: 'Welcome, alice' })).toBeInTheDocument()
    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual(['/auth/register', '/auth/login'])
  })

  it('shows the server error for a taken username', async () => {
    fetchMock.mockResolvedValueOnce(json(409, { error: 'username already taken' }))
    const user = userEvent.setup()
    renderAt('/register')
    await user.type(screen.getByLabelText('Username'), 'alice')
    await user.type(screen.getByLabelText('Password'), PASSPHRASE)
    await user.type(screen.getByLabelText('Confirm password'), PASSPHRASE)
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('username already taken')
  })
})

describe('login and logout', () => {
  it('shows invalid credentials', async () => {
    fetchMock.mockResolvedValueOnce(json(401, { error: 'invalid credentials' }))
    const user = userEvent.setup()
    renderAt('/login')
    await user.type(screen.getByLabelText('Username'), 'alice')
    await user.type(screen.getByLabelText('Password'), 'wrong password here')
    await user.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid credentials')
  })

  it('logout revokes the refresh token and returns to login', async () => {
    saveSession({ token: 't', refreshToken: 'refresh-xyz', userId: 'u', username: 'alice' })
    fetchMock.mockResolvedValueOnce(json(200, 'logged out successfully'))
    const user = userEvent.setup()
    renderAt('/')
    await user.click(screen.getByRole('button', { name: 'Log out' }))

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    const [path, init] = fetchMock.mock.calls[0]
    expect(path).toBe('/auth/logout')
    expect(JSON.parse(init.body)).toEqual({ refresh_token: 'refresh-xyz' })
  })
})
