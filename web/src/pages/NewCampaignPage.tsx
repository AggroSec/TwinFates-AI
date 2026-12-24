import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { createCampaign, openingMessage } from '../api/campaigns'
import { SessionExpiredError } from '../api/client'
import { TopBar } from '../components/TopBar'
import { errorMessage } from '../components/errors'

export interface ChatLocationState {
  // sent automatically once the chat opens, like the CLI's first message
  opening?: string
}

export function NewCampaignPage() {
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [theme, setTheme] = useState('')
  const [characterName, setCharacterName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    const body = { name: name.trim(), theme: theme.trim(), character_name: characterName.trim() }
    if (!body.name || !body.theme || !body.character_name) {
      setError('Fill in all three fields.')
      return
    }
    setError(null)
    setBusy(true)
    try {
      const created = await createCampaign(body)
      const state: ChatLocationState = { opening: openingMessage(body.character_name) }
      navigate(`/campaigns/${created.campaign_id}`, { state })
    } catch (err) {
      if (!(err instanceof SessionExpiredError)) setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <main className="app-page">
      <TopBar backTo="/" />
      <section className="card narrow">
        <h2>New campaign</h2>
        <form className="form" onSubmit={onSubmit} noValidate>
          <label>
            Campaign name
            <input value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" />
          </label>
          <label>
            Theme
            <textarea
              value={theme}
              onChange={(e) => setTheme(e.target.value)}
              rows={4}
              placeholder="Describe the world or setting: a drowned city ruled by tide-priests…"
            />
          </label>
          <label>
            Your character's name
            <input value={characterName} onChange={(e) => setCharacterName(e.target.value)} autoComplete="off" />
          </label>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <button type="submit" disabled={busy}>
            {busy ? 'Creating…' : 'Create and meet the DM'}
          </button>
        </form>
      </section>
    </main>
  )
}
