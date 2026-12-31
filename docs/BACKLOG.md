# Backlog

Bugs, features and open questions for TwinFates, so nothing gets lost between sessions.

**How this file works**
- Every item keeps its number. New items get the next free number, and finished ones move to [Done](#done) along with their PR.
- A PR that fixes or adds an item updates this file in the same PR.
- Each bug fix is its own PR. The process is analyze, plan with example code, discuss, then implement.
- Design decisions are the owner's call. Each one is written down here with the decision.

**Current priority (2026-12-30):** get freeform combat into a decent working state. It's the base for strict mode, so work on combat comes first.

Last updated: 2026-12-31 (PR 22).

---

## Next up (in order)

| # | Item | Notes |
|---|---|---|
| 17 | Turn ownership: the AI can't end the player's turn unless they asked | The web already has an End turn button (sends "I end my turn.") |
| 14 | Server-owned level-ups (stat points stored and applied by the server) | |
| 8 | Narration rules: `narrate_combat` vs final reply, repeated lines | Judge after a playtest, now that all DM text and the combat log show |

## Open bugs

| # | Bug | Found | Status |
|---|---|---|---|
| 17 | The DM ends the player's turn without being asked: once at 0 AP and once with 3 AP left (see the rule in `combat-end-turn-is-player-driven`: never auto-end, 0-AP WP skills exist). | 2026-12-30 fight review | Next |
| 14 | Unspent stat points aren't tracked (there's no column). The DM is trusted to hand them out through `update_character`, and at level-up it set Alphonse's STR to 20 instead of 19 because it added gear. (The owner chose to keep STR 20 for now.) | 2026-12-30 | Queued |
| 8 | `narrate_combat` is used inconsistently. Its text is often repeated in the final reply, and step text repeats ("Hit! Now rolling…"). | 2026-12-28 | After playtest |
| 18 | The DM resolved 1 of the 5 actions the player declared, then stopped. | 2026-12-30 fight review | Not analyzed |
| 19 | Rules slips: a crit added STR to lightning damage; extra dice rolls; a Lurker's damage left out STR; Arcane Parry treated as lasting one hit. | 2026-12-30 fight review | Mostly strict-mode territory |
| 11 | The DM validated NPC attacks and rolled damage but never called `apply_damage`, then narrated the NPC as "stunned". | 2026-12-29 | Not analyzed; the combat log should make it visible |
| 13 | A campaign can have more than one active fight (Saltglass Road had two). `start_combat` probably never checks for one already running. | 2026-12-30 | Not analyzed |
| 6 | The internal `POST /combat` passes a nil campaign. | 2026-12-28 | Low priority |
| 7 | New characters default to 100 HP, and current HP isn't clamped to the derived max (seen as HP 100/55). Open question: should current HP rise when max HP rises? | 2026-12-29 | **Parked** (combat first) |

## Open design questions

| # | Question | Notes |
|---|---|---|
| 20 | What does death mean after the fight? Anyone at 0 HP is dead (PR 18), but characters have no dead state, so a dead player can still carry on in the story. | Raised with PR 18 |
| 21 | Level cap: there isn't one. Trees max out around 10 talent points (about level 11). Options: a cap, stat-only levels past it, multiclass branches, or crafted classes. | |

## Features and ideas

### Combat and modes
- **Freeform stays the base mode:** story first. The AI runs skills from their `ai_instruction`, with light server guardrails.
- **Strict mode:** the AI is cut out of the rules.
  - The web UI shows skills as buttons. The player picks a skill and a target, and the server resolves it.
  - The AI only narrates the results and controls the enemies, under strict server checks.
  - The engine would be data-driven `effects` blocks in skill JSON (attack_roll, damage, consume_status…), not Go code per skill. Items need damage dice.
  - Strict-mode code must check `config.CombatLogShown(PlayStrict)`. `Server.playMode()` is currently a freeform-only stub.
- **Enemies:**
  - The AI picks a name, flavor and archetype (brute, skirmisher, caster, swarm, elite or boss). The server builds the stats from a party-level budget.
  - Generic enemy actions shared across enemies.
  - A difficulty setting per campaign (no going easy on players).
  - A bestiary that grows over time.
  - A warning when an enemy ends its turn with AP left.

### Classes and characters
- **Experimental class crafting (freeform):**
  - The DM helps design a class, and `submit_class_draft` saves it to an experimental table or folder.
  - Only its creator can use it until the owner reviews it and promotes it to `data/classes`.
  - Watch for prompt injection in skill text written by players.

### Story and memory
- **Summary chapters as rows (optional):** a `summary_chapters` table instead of one long text. It would allow a "campaign as a book" view, regenerating a single bad chapter, and retrieval per chapter.
- **Campaign as a readable story:** a far-future idea, built on summary chapters.
- **Player journaling:** a player-facing log of key moments.
- **Smarter summarization triggers:** token-aware instead of a flat 60 messages.
- **Embeddings / RAG** over the full campaign history.

### Platform
- **Multiplayer / couch co-op:** the combat engine is already party-aware.
- **Quick-test embedding** (ttyd, browser/TV).
- **Godot client** (still an option; the web client exists).
- **README:** the "A real front-end" Future Work line is out of date, since the web client shipped in PRs 2–8.
- **Licensing follow-up:** a dual license (AGPL plus a commercial license).

### Security
- Move the web token from localStorage to httpOnly cookies.
- HTTPS via `tailscale serve`.
- Breached-password screening (Have I Been Pwned) at registration.
- The security fixes from PR 1 are **not** ported to the original hand-coded repo. The owner does that by hand.

---

## Done

| # | Item | PR | Decisions |
|---|---|---|---|
| — | Security fixes | 1 | |
| — | Web frontend, Phases 0–5 and QoL | 2–8 | |
| 1 | Summaries were sometimes empty | 9 | Chapters are 1–3 paragraphs; `OPENROUTER_MAX_TOKENS=4000` |
| 9 | Summary pass had no retry on network errors | 10 | Summaries run only after story turns (on purpose) |
| 4 | `end_turn` ignored `combatant_id`; actions weren't checked against the current turn | 11 | |
| 5 | A turn now finishes when the client disconnects | 12 | A timeout is always shown and always releases the lock |
| 3 | Status effects were never used up | 13 | Surges are used up on a hit only; Runic Overload; effects have a value (Spirit Shield) |
| 12 | Status effects never counted down or cleared | 14 | Count down at the start of the owner's turn; duration < 1 is rejected; 9999 means until used |
| 10 | The combat state didn't include the fight's ID | 15 | |
| 2 | XP gave only one level per award | 16 | Zero and negative awards are allowed; levels never drop |
| C1–C3 | Enemies weren't set up properly by `start_combat` (type, AP) and didn't die at 0 HP | 17 | NPC `overcap_ap` is extra AP; healing the dead is rejected |
| — | Players die at 0 HP too | 18 | Anyone at 0 HP is dead, in freeform and strict |
| 16 | The DM's text written alongside tool calls was hidden | 19 | One regular bubble per part |
| — | Server-written combat log | 20 | No log for old fights; refused calls shown; story-mode checks shown; `COMBAT_LOG_FREEFORM` (on in dev, off in prod) and `COMBAT_LOG_STRICT` (on) |
| 15 | Combat started in the middle of a story turn kept going there (enemies played with story tools) | 22 | The story turn ends after `start_combat`: the text sent with it is the opening, or with no text, one more request with tools off. Later calls in that batch aren't run (shown as refused). When an enemy goes first, the web sends "(The enemies act first.)" (shown as a system line) to start the first combat turn |
