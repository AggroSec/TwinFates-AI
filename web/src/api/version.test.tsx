import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { UpdateBanner } from '../components/UpdateBanner'
import { request } from './client'
import { saveSession } from './session'
import { APP_VERSION_HEADER, newVersionAvailable, resetAppVersionForTests } from './version'

const withVersion = (version: string | null) =>
  new Response('[]', {
    status: 200,
    headers: { 'Content-Type': 'application/json', ...(version ? { [APP_VERSION_HEADER]: version } : {}) },
  })

let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  resetAppVersionForTests()
  fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  saveSession({ token: 'jwt', refreshToken: 'r', userId: 'u1', username: 'alice' })
})
afterEach(() => vi.unstubAllGlobals())

describe('new web build detection', () => {
  it('stays quiet while the server keeps the version the tab loaded with', async () => {
    fetchMock.mockResolvedValueOnce(withVersion('aaa')).mockResolvedValueOnce(withVersion('aaa'))
    await request('/campaigns')
    await request('/campaigns')
    expect(newVersionAvailable()).toBe(false)
  })

  it('ignores responses without a version (a server with no web build)', async () => {
    fetchMock.mockResolvedValueOnce(withVersion(null)).mockResolvedValueOnce(withVersion('aaa'))
    await request('/campaigns')
    await request('/campaigns')
    expect(newVersionAvailable()).toBe(false)
  })

  it('shows the reload banner once the server has a newer build', async () => {
    const reload = vi.fn()
    vi.stubGlobal('location', { ...window.location, reload })
    render(<UpdateBanner />)
    fetchMock.mockResolvedValueOnce(withVersion('aaa')).mockResolvedValueOnce(withVersion('bbb'))

    await act(() => request('/campaigns'))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()

    await act(() => request('/campaigns'))
    expect(screen.getByRole('status')).toHaveTextContent('A new version of the app is available.')
    await userEvent.click(screen.getByRole('button', { name: 'Reload' }))
    expect(reload).toHaveBeenCalled()
  })
})
