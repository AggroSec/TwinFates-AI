import { request } from './client'
import { loadSession, saveSession } from './session'
import type { LoginResponse, RegisterResponse, Session } from './types'

// Must match MinPasswordLength in internal/server/handler_auth.go.
export const MIN_PASSWORD_LENGTH = 15

export async function login(username: string, password: string): Promise<Session> {
  const data = await request<LoginResponse>('/auth/login', {
    method: 'POST',
    body: { username, password },
    auth: false,
  })
  const session: Session = {
    token: data.token,
    refreshToken: data.refresh_token,
    userId: data.user_id,
    username,
  }
  saveSession(session)
  return session
}

// Registers, then logs straight in (the CLI does the same).
export async function register(username: string, password: string): Promise<Session> {
  await request<RegisterResponse>('/auth/register', {
    method: 'POST',
    body: { username, password },
    auth: false,
  })
  return login(username, password)
}

// Revokes the refresh token server-side, then forgets the session locally
// even if the server call fails (e.g. offline), so logout always works.
export async function logout(): Promise<void> {
  const session = loadSession()
  try {
    if (session) {
      await request('/auth/logout', {
        method: 'POST',
        body: { refresh_token: session.refreshToken },
        auth: false,
      })
    }
  } finally {
    saveSession(null)
  }
}
