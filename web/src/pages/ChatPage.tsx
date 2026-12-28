import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import Markdown from 'react-markdown'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { BEGIN_MESSAGE, END_TURN_MESSAGE, getMessages, listCampaigns, sendAction, stripCreationSignal } from '../api/campaigns'
import { getCharacter, getCombat, getStatusEffects, vitalsFor } from '../api/characters'
import { streamCombatTurn } from '../api/combat'
import { SessionExpiredError } from '../api/client'
import type { Campaign, Character, CombatSession, HistoryMessage, StatusEffect } from '../api/types'
import { CharacterPanel } from '../components/CharacterPanel'
import { CombatPanel } from '../components/CombatPanel'
import { TopBar } from '../components/TopBar'
import { errorMessage } from '../components/errors'
import type { ChatLocationState } from './NewCampaignPage'
import { scrollAnchor, scrollTopFor } from './chatScroll'

interface ChatLine {
  key: string
  role: 'user' | 'assistant' | 'system'
  content: string
  combat?: boolean
}

type Mode = { kind: 'creation' } | { kind: 'narrative' } | { kind: 'combat'; combatId: string }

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
  // character sheet; bumping sheetTick refetches it after each reply, since tools may have changed it
  const [sheet, setSheet] = useState<{ character: Character; effects: StatusEffect[]; combat: CombatSession | null } | null>(null)
  const [sheetError, setSheetError] = useState<string | null>(null)
  const [sheetTick, setSheetTick] = useState(0)
  // set when the server says a fight ended, for the short summary card
  const [fightOver, setFightOver] = useState<{ rounds: number | null } | null>(null)
  const lastRound = useRef<number | null>(null)

  const openingSent = useRef(false)
  const logRef = useRef<HTMLDivElement>(null)

  // Target and mode are passed in rather than read from state, so turns can be
  // started from the load callback and chained (creation → "let's begin").
  const deliver = useCallback(async function deliver(
    target: Campaign,
    mode: Mode,
    text: string,
    retry = false,
  ): Promise<void> {
    const characterId = target.party[0]?.character_id
    if (!characterId) {
      setSendError({ message: 'This campaign has no character.', text })
      return
    }
    if (!retry) setLines((prev) => [...prev, { key: nextKey(), role: 'user', content: text }])
    setSendError(null)
    setSending(true)
    try {
      if (mode.kind === 'combat') {
        await playCombatTurn(target, characterId, mode.combatId, text)
        return
      }

      const resp = await sendAction({
        campaign_id: target.campaign_id,
        character_id: characterId,
        message: text,
        ...(mode.kind === 'creation' ? { character_creation: true } : {}),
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
        setFightOver(null)
        added.push({ key: nextKey(), role: 'system', content: '⚔ Combat has begun!' })
      }
      setLines((prev) => [...prev, ...added])

      // Creation ends on the DM's wrap-up; nudge the story so the player
      // doesn't have to type "let's begin" to get the opening scene.
      if (complete && mode.kind === 'creation') {
        setSending(false)
        await deliver(target, { kind: 'narrative' }, BEGIN_MESSAGE)
      }
    } catch (err) {
      if (!(err instanceof SessionExpiredError)) setSendError({ message: errorMessage(err), text })
    } finally {
      setSending(false)
      setSheetTick((t) => t + 1)
    }
  }, [])

  // One streamed combat turn. Failures drop back to narrative mode, like the CLI's
  // run_narrative_loop: after a broken stream the combat_id can't be trusted.
  async function playCombatTurn(target: Campaign, characterId: string, combatId: string, text: string) {
    const { meta, error } = await streamCombatTurn(
      { campaign_id: target.campaign_id, character_id: characterId, combat_id: combatId, message: text },
      (narration) => setLines((prev) => [...prev, { key: nextKey(), role: 'assistant', content: narration, combat: true }]),
    ).catch((err: unknown) => {
      if (err instanceof SessionExpiredError) throw err
      return { meta: null, error: errorMessage(err) }
    })

    if (error || !meta) {
      setCombatId(null)
      setDraft((d) => d || text)
      setLines((prev) => [
        ...prev,
        {
          key: nextKey(),
          role: 'system',
          content: `${error ?? 'Something went wrong.'} Returning to narrative mode; your action is back in the box to try again.`,
        },
      ])
      return
    }
    if (meta.combat_ended || !meta.combat_id) {
      setCombatId(null)
      setFightOver({ rounds: lastRound.current })
      setLines((prev) => [...prev, { key: nextKey(), role: 'system', content: 'Combat has ended.' }])
    } else {
      setCombatId(meta.combat_id)
    }
  }

  const mode: Mode = !creationDone
    ? { kind: 'creation' }
    : combatId
      ? { kind: 'combat', combatId }
      : { kind: 'narrative' }

  const send = (text: string, retry = false) => {
    if (campaign) void deliver(campaign, mode, text, retry)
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
          void deliver(found, { kind: 'creation' }, opening)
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

  const characterId = campaign?.party[0]?.character_id
  useEffect(() => {
    if (!characterId) return
    let cancelled = false
    Promise.all([
      getCharacter(characterId),
      getStatusEffects(characterId),
      // a finished fight 404s here; the sheet then just shows the character row
      combatId ? getCombat(combatId).catch(() => null) : Promise.resolve(null),
    ])
      .then(([character, effects, combat]) => {
        if (cancelled) return
        setSheet({ character, effects, combat })
        if (combat) lastRound.current = combat.round
        setSheetError(null)
      })
      .catch((err: unknown) => {
        if (cancelled || err instanceof SessionExpiredError) return
        setSheetError(`Couldn't update your character: ${errorMessage(err)}`)
      })
    return () => {
      cancelled = true
    }
  }, [characterId, combatId, sheetTick])

  // Show the start of the newest reply rather than its end (see chatScroll.ts).
  // Jump straight there on load; glide only for new messages.
  const scrolledOnce = useRef(false)
  useEffect(() => {
    const log = logRef.current
    if (!log || lines.length === 0) return
    const key = scrollAnchor(lines)
    const anchor = key ? log.querySelector<HTMLElement>(`[data-line="${CSS.escape(key)}"]`) : null
    const top = scrollTopFor(log.scrollHeight - log.clientHeight, anchor ? anchor.offsetTop : null)
    log.scrollTo?.({ top, behavior: scrolledOnce.current ? 'smooth' : 'auto' })
    scrolledOnce.current = true
  }, [lines, sending, sendError])

  const inCombat = mode.kind === 'combat'
  // only trust a snapshot of the fight we're in (it lags a moment when one starts)
  const liveCombat = inCombat && sheet?.combat?.id === combatId ? sheet.combat : null
  const canSend = !!campaign && !sending && draft.trim() !== ''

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
        {inCombat && !liveCombat && <p className="mode-banner combat">⚔ In combat: describe your action.</p>}
      </div>

      {campaign && (
        <div className="side">
          {liveCombat && sheet && (
            <CombatPanel
              combat={liveCombat}
              playerId={sheet.character.id}
              playerEffects={sheet.effects.filter((e) => e.is_active)}
            />
          )}
          {!inCombat && fightOver && (
            <div className="combat-over" role="status">
              <span>
                ⚔ The fight is over{fightOver.rounds ? ` after ${fightOver.rounds} round${fightOver.rounds === 1 ? '' : 's'}` : ''}.
              </span>
              <button type="button" className="button-ghost" onClick={() => setFightOver(null)}>
                Dismiss
              </button>
            </div>
          )}
          <CharacterPanel
            character={sheet?.character ?? null}
            vitals={sheet ? vitalsFor(sheet.character, sheet.effects, liveCombat) : null}
            error={sheetError}
          />
        </div>
      )}

      <div className="chat-log" aria-live="polite" ref={logRef}>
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
            {inCombat ? 'The DM is resolving your turn' : 'The DM is thinking'}<span className="dots" aria-hidden="true" />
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
      </div>

      {campaign && (
        <form className="composer" onSubmit={submit}>
          <textarea
            aria-label="Your message"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKeyDown}
            rows={2}
            enterKeyHint="send"
            placeholder={inCombat ? 'Your move…' : creationDone ? 'What do you do?' : 'Answer the DM…'}
            disabled={sending}
          />
          <div className="composer-actions">
            {inCombat && (
              // a shortcut only: the turn never ends on its own (0-AP skills can still cost WP)
              <button
                type="button"
                className="button-ghost end-turn"
                disabled={sending}
                onClick={() => send(END_TURN_MESSAGE)}
              >
                End turn
              </button>
            )}
            <button type="submit" disabled={!canSend}>
              Send
            </button>
          </div>
        </form>
      )}
    </main>
  )
}

function ChatBubble({ line }: { line: ChatLine }) {
  // data-line lets the scroll logic find a line by key
  if (line.role === 'system')
    return (
      <p className="chat-system" data-line={line.key}>
        {line.content}
      </p>
    )
  if (line.role === 'user')
    return (
      <div className="bubble bubble-user" data-line={line.key}>
        {line.content}
      </div>
    )
  return (
    <div className={`bubble bubble-dm${line.combat ? ' bubble-combat' : ''}`} data-line={line.key}>
      <Markdown>{line.content}</Markdown>
    </div>
  )
}
