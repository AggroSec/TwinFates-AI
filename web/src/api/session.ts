import type { Session } from './types'

// The session lives in localStorage so it survives reloads and closing the tab.
// Tradeoff: any XSS bug on this origin could read it. httpOnly cookies are the
// stronger option and are on the security follow-up list.
const STORAGE_KEY = 'twinfates.session'

type Listener = (session: Session | null) => void
const listeners = new Set<Listener>()

export function loadSession(): Session | null {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as Partial<Session>
    if (parsed.token && parsed.refreshToken && parsed.userId && parsed.username) {
      return parsed as Session
    }
  } catch {
    // fall through: corrupt entry
  }
  localStorage.removeItem(STORAGE_KEY)
  return null
}

export function saveSession(session: Session | null): void {
  if (session) {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
  } else {
    localStorage.removeItem(STORAGE_KEY)
  }
  listeners.forEach((fn) => fn(session))
}

// Lets the auth context react when the API client logs the user out (failed refresh).
export function onSessionChange(fn: Listener): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}
