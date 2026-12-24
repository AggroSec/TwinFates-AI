import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import Markdown from 'react-markdown'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { getMessages, listCampaigns, sendAction, stripCreationSignal } from '../api/campaigns'
import { SessionExpiredError } from '../api/client'
import type { Campaign, HistoryMessage } from '../api/types'
import { TopBar } from '../components/TopBar'
import { errorMessage } from '../components/errors'
import type { ChatLocationState } from './NewCampaignPage'

interface ChatLine {
  key: string
  role: 'user' | 'assistant' | 'system'
  content: string
  combat?: boolean
}

let lineCounter = 0
const nextKey = () => `local-${++lineCounter}`

function fromHistory(m: HistoryMessage): ChatLine {
  return { key: `seq-${m.sequence}`, role: m.role, content: m.content, combat: m.combat }
}

export function ChatPage() {
  const { id = '' } = useParams()
  const location = useLocation()
  const navigate = useNavigate()
  const opening = (location.state as ChatLocationState | null)?.opening

  const [campaign, setCampaign] = useState<Campaign | null>(null)
  const [lines, setLines] = useState<ChatLine[]>([])
  const [loadError, setLoadError] = useState<string | null>(null)
  const [creationDone, setCreationDone] = useState(false)
  const [combatId, setCombatId] = useState<string | null>(null)
  const [draft, setDraft] = useState('')
  const [sending, setSending] = useState(false)
  // the failed message is kept so Retry can resend it
  const [sendError, setSendError] = useState<{ message: string; text: string } | null>(null)

  const openingSent = useRef(false)
  const endRef = useRef<HTMLDivElement>(null)

  // target and mode are passed in so the opening message can be sent straight
  // from the load callback, before the campaign state has rendered
  const deliver = useCallback(async (target: Campaign, creation: boolean, text: string, retry = false) => {
    const characterId = target.party[0]?.character_id
    if (!characterId) {
      setSendError({ message: 'This campaign has no character.', text })
      return
    }
    if (!retry) setLines((prev) => [...prev, { key: nextKey(), role: 'user', content: text }])
    setSendError(null)
    setSending(true)
    try {
      const resp = await sendAction({
        campaign_id: target.campaign_id,
        character_id: characterId,
        message: text,
        ...(creation ? { character_creation: true } : {}),
      })
      const { text: reply, complete } = stripCreationSignal(resp.message)
      const added: ChatLine[] = []
      if (reply) added.push({ key: nextKey(), role: 'assistant', content: reply })
      if (complete) {
        setCreationDone(true)
        added.push({ key: nextKey(), role: 'system', content: 'Character creation complete. Your adventure begins.' })
      }
      if (resp.combat_id) {
        setCombatId(resp.combat_id)
        added.push({ key: nextKey(), role: 'system', content: '⚔ Combat has begun!' })
      }
      setLines((prev) => [...prev, ...added])
    } catch (err) {
      if (!(err instanceof SessionExpiredError)) setSendError({ message: errorMessage(err), text })
    } finally {
      setSending(false)
    }
  }, [])

  const send = (text: string, retry = false) => {
    if (campaign) void deliver(campaign, !creationDone, text, retry)
  }

  useEffect(() => {
    let cancelled = false
    Promise.all([listCampaigns(), getMessages(id)])
      .then(([campaigns, history]) => {
        if (cancelled) return
        const found = campaigns.find((c) => c.campaign_id === id)
        if (!found) {
          setLoadError('Campaign not found.')
          return
        }
        setCampaign(found)
        setCreationDone(found.character_creation_complete)
        setCombatId(found.active_combat_id)
        setLines(history.map(fromHistory))

        // a brand-new campaign opens the conversation for the player, like the CLI
        if (opening && !openingSent.current && history.length === 0 && !found.character_creation_complete) {
          openingSent.current = true
          // browser history keeps location state across reloads; drop it so it's never sent twice
          navigate(location.pathname, { replace: true, state: null })
          void deliver(found, true, opening)
        }
      })
      .catch((err: unknown) => {
        if (cancelled || err instanceof SessionExpiredError) return
        // a campaign you don't own is a 404 from the server, same as a missing one
        setLoadError(errorMessage(err))
      })
    return () => {
      cancelled = true
    }
    // the opening and path are read once at load; re-running on their change would reload the chat
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, deliver])

  useEffect(() => {
    endRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'end' })
  }, [lines, sending, sendError])

  const inCombat = combatId !== null
  const canSend = !!campaign && !sending && !inCombat && draft.trim() !== ''

  function submit(e?: FormEvent) {
    e?.preventDefault()
    if (!canSend) return
    const text = draft.trim()
    setDraft('')
    send(text)
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    // Enter sends, Shift+Enter adds a line
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault()
      submit()
    }
  }

  return (
    <main className="chat-page">
      <div className="chat-top">
        <TopBar backTo="/" title={campaign?.name ?? 'Campaign'} />
        {campaign && !creationDone && <p className="mode-banner">Character creation: build your Runeblade with the DM.</p>}
      </div>

      <div className="chat-log" aria-live="polite">
        {loadError && (
          <p className="form-error" role="alert">
            {loadError}
          </p>
        )}
        {!loadError && !campaign && <p className="muted">Loading the story so far…</p>}

        {lines.map((line) => (
          <ChatBubble key={line.key} line={line} />
        ))}

        {sending && (
          <p className="thinking" role="status">
            The DM is thinking<span className="dots" aria-hidden="true" />
          </p>
        )}
        {sendError && (
          <div className="form-error chat-error" role="alert">
            <span>{sendError.message}</span>
            <button type="button" className="button-ghost" onClick={() => send(sendError.text, true)}>
              Retry
            </button>
          </div>
        )}
        <div ref={endRef} />
      </div>

      {campaign && (
        <form className="composer" onSubmit={submit}>
          {inCombat ? (
            <p className="mode-banner combat">
              You're in combat. Fighting from the web app arrives in the next update; use the CLI to finish this fight for now.
            </p>
          ) : (
            <>
              <textarea
                aria-label="Your message"
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                onKeyDown={onKeyDown}
                rows={2}
                enterKeyHint="send"
                placeholder={creationDone ? 'What do you do?' : 'Answer the DM…'}
                disabled={sending}
              />
              <button type="submit" disabled={!canSend}>
                Send
              </button>
            </>
          )}
        </form>
      )}
    </main>
  )
}

function ChatBubble({ line }: { line: ChatLine }) {
  if (line.role === 'system') return <p className="chat-system">{line.content}</p>
  if (line.role === 'user') return <div className="bubble bubble-user">{line.content}</div>
  return (
    <div className={`bubble bubble-dm${line.combat ? ' bubble-combat' : ''}`}>
      <Markdown>{line.content}</Markdown>
    </div>
  )
}
