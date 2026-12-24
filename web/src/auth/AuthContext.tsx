import { useEffect, useState, type ReactNode } from 'react'
import * as authApi from '../api/auth'
import { loadSession, onSessionChange } from '../api/session'
import type { Session } from '../api/types'
import { AuthContext, type AuthState } from './context'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(loadSession)

  // The API client clears the session on a failed refresh; follow it here,
  // which sends protected pages back to login.
  useEffect(() => onSessionChange(setSession), [])

  const value: AuthState = {
    session,
    login: async (username, password) => {
      await authApi.login(username, password)
    },
    register: async (username, password) => {
      await authApi.register(username, password)
    },
    logout: authApi.logout,
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
