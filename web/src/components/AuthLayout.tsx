import type { ReactNode } from 'react'

// Shared frame for the login and register pages.
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="auth-page">
      <header className="brand">
        <img src={`${import.meta.env.BASE_URL}favicon.svg`} alt="" className="brand-mark" />
        <div>
          <h1 className="brand-title">Twin Fates</h1>
          <p className="brand-subtitle">Ironweave System · AI Dungeon Master</p>
        </div>
      </header>
      <section className="card">
        <h2>{title}</h2>
        {children}
      </section>
    </main>
  )
}
