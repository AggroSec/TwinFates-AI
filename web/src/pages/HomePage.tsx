import { useAuth } from '../auth/context'

// Placeholder landing page until the campaign list arrives in Phase 2.
export function HomePage() {
  const { session, logout } = useAuth()

  return (
    <main className="app-page">
      <header className="topbar">
        <span className="topbar-title">Twin Fates</span>
        <span className="topbar-user">
          <span className="topbar-username">{session?.username}</span>
          <button type="button" className="button-ghost" onClick={() => void logout()}>
            Log out
          </button>
        </span>
      </header>
      <section className="card">
        <h2>Welcome, {session?.username}</h2>
        <p>You're logged in. Campaigns and the chat window arrive in the next phase.</p>
      </section>
    </main>
  )
}
