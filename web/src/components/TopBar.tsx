import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '../auth/context'

interface TopBarProps {
  // shown instead of the app name, e.g. the campaign title in the chat view
  title?: ReactNode
  backTo?: string
}

export function TopBar({ title, backTo }: TopBarProps) {
  const { session, logout } = useAuth()

  return (
    <header className="topbar">
      <span className="topbar-left">
        {backTo && (
          <Link to={backTo} className="topbar-back" aria-label="Back to campaigns">
            ‹
          </Link>
        )}
        <span className="topbar-title">{title ?? 'Twin Fates'}</span>
      </span>
      <span className="topbar-user">
        <span className="topbar-username">{session?.username}</span>
        <button type="button" className="button-ghost" onClick={() => void logout()}>
          Log out
        </button>
      </span>
    </header>
  )
}
