import { loadSession, saveSession } from './session'
import type { ErrorResponse, RefreshResponse } from './types'
import { noteAppVersion } from './version'

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// Thrown when there's no usable session: never logged in, or refresh failed.
// Same role as SessionExpiredError in the CLI (cli/dm_ai.py).
export class SessionExpiredError extends ApiError {
  constructor() {
    super(401, 'Your session has expired. Please log in again.')
    this.name = 'SessionExpiredError'
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  body?: unknown
  auth?: boolean
}

// Several requests can 401 at once when the access token expires; they all
// wait on one refresh instead of each spending the refresh token.
let refreshInFlight: Promise<boolean> | null = null

async function refreshAccessToken(): Promise<boolean> {
  refreshInFlight ??= (async () => {
    const session = loadSession()
    if (!session) return false
    try {
      const res = await fetch('/auth/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: session.refreshToken }),
      })
      if (!res.ok) return false
      const data = (await res.json()) as RefreshResponse
      saveSession({ ...session, token: data.jwt })
      return true
    } catch {
      return false
    }
  })().finally(() => {
    refreshInFlight = null
  })
  return refreshInFlight
}

async function send(path: string, { method = 'GET', body, auth = true }: RequestOptions): Promise<Response> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (auth) {
    const session = loadSession()
    if (!session) throw new SessionExpiredError()
    headers.Authorization = `Bearer ${session.token}`
  }
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  noteAppVersion(res)
  return res
}

async function errorFrom(res: Response): Promise<ApiError> {
  let message = `Request failed (${res.status})`
  try {
    const data = (await res.json()) as Partial<ErrorResponse>
    if (data.error) message = data.error
  } catch {
    // non-JSON error body; keep the generic message
  }
  return new ApiError(res.status, message)
}

/**
 * Sends a request and returns the successful Response, unread.
 * On a 401 for an authenticated call it refreshes the access token once and
 * retries; if that fails the session is cleared and SessionExpiredError thrown.
 * Any other non-2xx status is thrown as an ApiError.
 */
export async function requestRaw(path: string, options: RequestOptions = {}): Promise<Response> {
  const auth = options.auth ?? true
  let res = await send(path, options)

  if (res.status === 401 && auth) {
    if (await refreshAccessToken()) {
      res = await send(path, options)
    }
    if (res.status === 401) {
      saveSession(null)
      throw new SessionExpiredError()
    }
  }

  if (!res.ok) throw await errorFrom(res)
  return res
}

/** Calls the API and returns the parsed JSON body (see requestRaw for auth handling). */
export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const res = await requestRaw(path, options)
  return (await res.json()) as T
}
