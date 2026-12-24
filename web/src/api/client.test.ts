import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, request, SessionExpiredError } from './client'
import { loadSession, saveSession } from './session'

const session = { token: 'old-jwt', refreshToken: 'refresh-1', userId: 'u1', username: 'alice' }

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => vi.unstubAllGlobals())

const authHeader = (call: number) =>
  (fetchMock.mock.calls[call][1] as RequestInit).headers as Record<string, string>

describe('request', () => {
  it('sends the bearer token and returns JSON', async () => {
    saveSession(session)
    fetchMock.mockResolvedValueOnce(json(200, [{ id: 1 }]))

    await expect(request('/campaigns')).resolves.toEqual([{ id: 1 }])
    expect(authHeader(0).Authorization).toBe('Bearer old-jwt')
  })

  it('refreshes once on 401 and retries with the new token', async () => {
    saveSession(session)
    fetchMock
      .mockResolvedValueOnce(json(401, { error: 'unauthorized' }))
      .mockResolvedValueOnce(json(200, { jwt: 'new-jwt' }))
      .mockResolvedValueOnce(json(200, { ok: true }))

    await expect(request('/campaigns')).resolves.toEqual({ ok: true })
    expect(fetchMock.mock.calls[1][0]).toBe('/auth/refresh')
    expect(authHeader(2).Authorization).toBe('Bearer new-jwt')
    expect(loadSession()?.token).toBe('new-jwt')
  })

  it('clears the session when the refresh is rejected', async () => {
    saveSession(session)
    fetchMock
      .mockResolvedValueOnce(json(401, { error: 'unauthorized' }))
      .mockResolvedValueOnce(json(401, { error: 'refresh token expired' }))

    await expect(request('/campaigns')).rejects.toBeInstanceOf(SessionExpiredError)
    expect(loadSession()).toBeNull()
  })

  it('shares one refresh between concurrent 401s', async () => {
    saveSession(session)
    fetchMock.mockImplementation(async (path: string, init: RequestInit) => {
      if (path === '/auth/refresh') return json(200, { jwt: 'new-jwt' })
      const auth = (init.headers as Record<string, string>).Authorization
      return auth === 'Bearer new-jwt' ? json(200, { path }) : json(401, { error: 'unauthorized' })
    })

    await Promise.all([request('/a'), request('/b'), request('/c')])
    const refreshes = fetchMock.mock.calls.filter(([path]) => path === '/auth/refresh')
    expect(refreshes).toHaveLength(1)
  })

  it('does not try to refresh unauthenticated calls (e.g. a wrong password)', async () => {
    fetchMock.mockResolvedValueOnce(json(401, { error: 'invalid credentials' }))

    const err = await request<never>('/auth/login', { method: 'POST', body: {}, auth: false }).catch((e: ApiError) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).not.toBeInstanceOf(SessionExpiredError)
    expect(err.message).toBe('invalid credentials')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('surfaces the server error message', async () => {
    saveSession(session)
    fetchMock.mockResolvedValueOnce(json(409, { error: 'username already taken' }))

    await expect(request('/x')).rejects.toMatchObject({ status: 409, message: 'username already taken' })
  })

  it('throws SessionExpiredError with no session, without calling the server', async () => {
    await expect(request('/campaigns')).rejects.toBeInstanceOf(SessionExpiredError)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
