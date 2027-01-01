import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import Markdown from 'react-markdown'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import {
  BEGIN_MESSAGE,
  END_TURN_MESSAGE,
  ENEMIES_FIRST_MESSAGE,
  getMessages,
  getTurnStatus,
  listCampaigns,
  sendAction,
  replyParts,
} from '../api/campaigns'
import { getCharacter, getCombat, getStatusEffects, vitalsFor } from '../api/characters'
import { streamCombatTurn } from '../api/combat'
import { ApiError, SessionExpiredError } from '../api/client'
import type { Campaign, Character, CombatSession, HistoryMessage, StatusEffect } from '../api/types'
import { CharacterPanel } from '../components/CharacterPanel'
import { CombatPanel } from '../components/CombatPanel'
import { TopBar } from '../components/TopBar'
import { errorMessage } from '../components/errors'
import type { ChatLocationState } from './NewCampaignPage'
import { scrollAnchor, scrollTopFor } from './chatScroll'
import { TURN_POLL_MS, isConnectionLost, newestSequence, turnOutcome } from './turnRecovery'

interface ChatLine {
  key: string
  role: 'user' | 'assistant' | 'system' | 'log'
  content: string
  combat?: boolean
}

type Mode = { kind: 'creation' } | { kind: 'narrative' } | { kind: 'combat'; combatId: string }

let lineCounter = 0
const nextKey = () => `local-${++lineCounter}`

// what the player sent, as a chat line; the automatic enemies-first message is a system line
/** The server's reply to a story message sent while the campaign has a fight. */
const FIGHT_IN_PROGRESS = 'a fight is in progress'

function isFightInProgress(err: unknown): boolean {
  return err instanceof ApiError && err.status === 409 && err.message === FIGHT_IN_PROGRESS
}

function sentLine(key: string, text: string): ChatLine {
  return { key, role: text === ENEMIES_FIRST_MESSAGE ? 'system' : 'user', content: text }
}

function fromHistory(m: HistoryMessage): ChatLine {
  const key = `seq-${m.sequence}`
  if (m.role === 'user') return sentLine(key, m.content)
  return { key, role: m.role, content: m.content, combat: m.combat }
}

// a turn whose reply never arrived; afterSeq is the newest message seen before it was sent
interface LostTurn {
  text: string
  afterSeq: number
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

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
  // the failed message is kept so Retry can resend it; shown is true when it's
  // already in the chat, so Retry doesn't add it a second time
  const [sendError, setSendError] = useState<{ message: string; text: string; shown: boolean } | null>(null)
  // set when the connection dropped mid-turn; the server keeps going, so we check rather than resend
  const [lostTurn, setLostTurn] = useState<LostTurn | null>(null)
  const [checking, setChecking] = useState<'checking' | 'waiting' | null>(null)
  const knownSeq = useRef(0)
  const alive = useRef(true)
  // character sheet; bumping sheetTick refetches it after each reply, since tools may have changed it
  const [sheet, setSheet] = useState<{ character: Character; effects: StatusEffect[]; combat: CombatSession | null } | null>(null)
  const [sheetError, setSheetError] = useState<string | null>(null)
  const [sheetTick, setSheetTick] = useState(0)
  // set when the server says a fight ended, for the short summary card
  const [fightOver, setFightOver] = useState<{ rounds: number | null } | null>(null)
  const lastRound = useRef<number | null>(null)

  const openingSent = useRef(false)
  const logRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])

  const applyLoaded = useCallback((found: Campaign, history: HistoryMessage[]) => {
    setCampaign(found)
    setCreationDone(found.character_creation_complete)
    setCombatId(found.active_combat_id)
    setLines(history.map(fromHistory))
    knownSeq.current = newestSequence(history)
  }, [])

  // After a lost connection: wait for the server to finish the turn (it keeps
  // running without us), reload the chat, then report what became of it.
  const checkTurn = useCallback(
    async function checkTurn(lost: LostTurn): Promise<void> {
      setLostTurn(null)
      setSendError(null)
      setSending(true)
      setChecking('checking')
      try {
        let status = await getTurnStatus(id)
        while (status.in_progress) {
          setChecking('waiting')
          await sleep(TURN_POLL_MS)
          if (!alive.current) return
          status = await getTurnStatus(id)
        }
        const [campaigns, history] = await Promise.all([listCampaigns(), getMessages(id)])
        if (!alive.current) return
        const found = campaigns.find((c) => c.campaign_id === id)
        if (!found) {
          setLoadError('Campaign not found.')
          return
        }
        applyLoaded(found, history)
        const outcome = turnOutcome(history, lost.text, lost.afterSeq, status)
        if (outcome.kind === 'failed') setSendError({ message: outcome.message, text: lost.text, shown: true })
        if (outcome.kind === 'not-sent') {
          setSendError({ message: "Your message didn't reach the server.", text: lost.text, shown: false })
        }
      } catch (err) {
        if (err instanceof SessionExpiredError || !alive.current) return
        // still offline (the phone may be in the background): try again when the page is visible
        if (isConnectionLost(err)) setLostTurn(lost)
        else setSendError({ message: errorMessage(err), text: lost.text, shown: true })
      } finally {
        setChecking(null)
        setSending(false)
        setSheetTick((t) => t + 1)
      }
    },
    [id, applyLoaded],
  )

  // coming back to the tab is the usual way a lost turn gets picked up
  useEffect(() => {
    if (!lostTurn) return
    const onVisible = () => {
      if (document.visibilityState === 'visible') void checkTurn(lostTurn)
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [lostTurn, checkTurn])

  // One streamed combat turn. A dropped connection is checked like any lost
  // turn. A turn the server reports as failed (a timeout, a model error) leaves
  // the fight running there, so we ask whether it still is rather than guess.
  const playCombatTurn = useCallback(
    async function playCombatTurn(target: Campaign, characterId: string, combatId: string, lost: LostTurn) {
      const text = lost.text
      const result = await streamCombatTurn(
        { campaign_id: target.campaign_id, character_id: characterId, combat_id: combatId, message: text },
        (kind, piece) =>
          setLines((prev) => [
            ...prev,
            kind === 'log'
              ? { key: nextKey(), role: 'log', content: piece }
              : { key: nextKey(), role: 'assistant', content: piece, combat: true },
          ]),
      ).catch((err: unknown) => {
        if (err instanceof SessionExpiredError) throw err
        return { meta: null, error: errorMessage(err), lost: isConnectionLost(err) }
      })
      const { meta, error } = result

      if (result.lost) {
        await checkTurn(lost)
        return
      }
      if (error || !meta) {
        const active = await listCampaigns()
          .then((cs) => cs.find((c) => c.campaign_id === target.campaign_id)?.active_combat_id ?? null)
          .catch(() => null)
        setCombatId(active)
        setDraft((d) => d || text)
        setLines((prev) => [
          ...prev,
          {
            key: nextKey(),
            role: 'system',
            content: `${error ?? 'Something went wrong.'} ${
              active ? 'Your action is back in the box to try again.' : 'Returning to narrative mode; your action is back in the box to try again.'
            }`,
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
    },
    [checkTurn],
  )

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
      setSendError({ message: 'This campaign has no character.', text, shown: false })
      return
    }
    const sentKey = nextKey()
    if (!retry) setLines((prev) => [...prev, sentLine(sentKey, text)])
    const lost: LostTurn = { text, afterSeq: knownSeq.current }
    setSendError(null)
    setLostTurn(null)
    setSending(true)
    try {
      if (mode.kind === 'combat') {
        await playCombatTurn(target, characterId, mode.combatId, lost)
        return
      }

      const resp = await sendAction({
        campaign_id: target.campaign_id,
        character_id: characterId,
        message: text,
        ...(mode.kind === 'creation' ? { character_creation: true } : {}),
      })
      const { parts, complete } = replyParts(resp)
      const added: ChatLine[] = parts.map((p) => ({ key: nextKey(), role: p.kind === 'log' ? 'log' : 'assistant', content: p.text }))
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

      // A fight that starts on an enemy's turn: let the enemies act right away.
      if (resp.combat_id) {
        const fightId = resp.combat_id
        const enemiesFirst = await getCombat(fightId)
          .then((fight) => fight.current_turn !== characterId)
          .catch(() => false)
        if (enemiesFirst) {
          setSending(false)
          await deliver(target, { kind: 'combat', combatId: fightId }, ENEMIES_FIRST_MESSAGE)
        }
      }
    } catch (err) {
      if (err instanceof SessionExpiredError) return
      if (isFightInProgress(err)) {
        // the campaign has a fight this page didn't know about: go back to
        // it; the server didn't keep the message, so it goes back in the box
        const active = await listCampaigns()
          .then((cs) => cs.find((c) => c.campaign_id === target.campaign_id)?.active_combat_id ?? null)
          .catch(() => null)
        if (active) {
          setCombatId(active)
          setFightOver(null)
          setDraft((d) => d || text)
          setLines((prev) => [
            ...prev.filter((l) => l.key !== sentKey),
            { key: nextKey(), role: 'system', content: 'A fight is in progress. Back to it; your message is back in the box.' },
          ])
          return
        }
      }
      if (isConnectionLost(err)) await checkTurn(lost)
      else setSendError({ message: errorMessage(err), text, shown: true })
    } finally {
      setSending(false)
      setSheetTick((t) => t + 1)
    }
  }, [checkTurn, playCombatTurn])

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
        applyLoaded(found, history)

        // a brand-new campaign opens the conversation for the player, like the CLI
        if (opening && !openingSent.current && history.length === 0 && !found.character_creation_complete) {
          openingSent.current = true
          // browser history keeps location state across reloads; drop it so it's never sent twice
          navigate(location.pathname, { replace: true, state: null })
          void deliver(found, { kind: 'creation' }, opening)
          return
        }
        // the page was closed mid-turn (or that turn failed): find out what became of it
        const last = history.at(-1)
        if (last?.role === 'user') void checkTurn({ text: last.content, afterSeq: last.sequence - 1 })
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
  }, [id, deliver, applyLoaded, checkTurn])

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
            {checking === 'waiting'
              ? 'The DM is still finishing your turn'
              : checking
                ? 'Checking on your turn'
                : inCombat
                  ? 'The DM is resolving your turn'
                  : 'The DM is thinking'}
            <span className="dots" aria-hidden="true" />
          </p>
        )}
        {lostTurn && !sending && (
          <div className="form-error chat-error" role="alert">
            <span>Lost connection. The DM may still be finishing your turn.</span>
            <button type="button" className="button-ghost" onClick={() => void checkTurn(lostTurn)}>
              Check for reply
            </button>
          </div>
        )}
        {sendError && (
          <div className="form-error chat-error" role="alert">
            <span>{sendError.message}</span>
            <button type="button" className="button-ghost" onClick={() => send(sendError.text, sendError.shown)}>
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
  if (line.role === 'log')
    return (
      <div className="log-line" data-line={line.key}>
        {line.content.split('\n').map((l, i) => (
          <div key={i}>{l}</div>
        ))}
      </div>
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
