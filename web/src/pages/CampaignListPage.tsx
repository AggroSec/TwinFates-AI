import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { campaignStatus, listCampaigns } from '../api/campaigns'
import { SessionExpiredError } from '../api/client'
import type { Campaign } from '../api/types'
import { TopBar } from '../components/TopBar'
import { errorMessage } from '../components/errors'

export function CampaignListPage() {
  const [campaigns, setCampaigns] = useState<Campaign[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    listCampaigns()
      .then((list) => !cancelled && setCampaigns(list))
      .catch((err: unknown) => {
        // an expired session already sends the user to the login page
        if (!cancelled && !(err instanceof SessionExpiredError)) setError(errorMessage(err))
      })
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <main className="app-page">
      <TopBar />
      <div className="page-heading">
        <h2>Your campaigns</h2>
        <Link to="/campaigns/new" className="button-link">
          New campaign
        </Link>
      </div>

      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {!error && campaigns === null && <p className="muted">Loading campaigns…</p>}
      {campaigns?.length === 0 && (
        <section className="card empty-state">
          <p>No campaigns yet. Start one and the DM will walk you through making your character.</p>
        </section>
      )}

      {campaigns && campaigns.length > 0 && (
        <ul className="campaign-list">
          {campaigns.map((c) => {
            const status = campaignStatus(c)
            return (
              <li key={c.campaign_id}>
                <Link to={`/campaigns/${c.campaign_id}`} className="card campaign-card">
                  <span className="campaign-name">{c.name}</span>
                  <span className={`badge badge-${status.tone}`}>{status.label}</span>
                  <span className="campaign-theme">{c.theme}</span>
                </Link>
              </li>
            )
          })}
        </ul>
      )}
    </main>
  )
}
