# Backlog

Bugs, features and open questions for TwinFates, so nothing gets lost between sessions.

**How this file works**
- Every item keeps its number. New items get the next free number, and finished ones move to [Done](#done) along with their PR.
- A PR that fixes or adds an item updates this file in the same PR.
- Each bug fix is its own PR. The process is analyze, plan with example code, discuss, then implement.
- Design decisions are the owner's call. Each one is written down here with the decision.

**Current priority (2026-12-30):** get freeform combat into a decent working state. It's the base for strict mode, so work on combat comes first.

Last updated: 2027-01-01 (PR 25).

---

## Next up (in order)

| # | Item | Notes |
|---|---|---|
| 8 | Narration rules: `narrate_combat` vs final reply, repeated lines | Judge in the next playtest, with PR 23's rule against "process talk" in DM text |

## Open bugs

| # | Bug | Found | Status |
|---|---|---|---|
| 8 | `narrate_combat` is used inconsistently. Its text is often repeated in the final reply, and step text repeats ("Hit! Now rolling…"). | 2026-12-28 | After playtest |
| 18 | The DM resolved 1 of the 5 actions the player declared, then stopped. | 2026-12-30 fight review | Not analyzed |
| 19 | Rules slips: a crit added STR to lightning damage; extra dice rolls; a Lurker's damage left out STR; Arcane Parry treated as lasting one hit. Playtest 8: a Lurker rolled 1d4 = 2 but dealt 4; the DM said "HP 20/65" right after a heal to 50/65, and "WP 42/45" when it was 45/45; it called Etch Rune's Willpower modifier "WIS"; a prayer healed 15 HP with no skill or roll. | 2026-12-30 fight review, playtest 8 | Mostly strict-mode territory |
| 11 | The DM validated NPC attacks and rolled damage but never called `apply_damage`, then narrated the NPC as "stunned". | 2026-12-29 | Not analyzed; the combat log should make it visible |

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
- **Combat skills that raise or lower stats:** none exist yet. Permanent stat changes are refused during a fight because the fight keeps its own copy of stats (PR 24), so in-fight changes would be status effects or a combat-copy change. Enemy archetypes could use them too.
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
| 17 | The DM ended the player's turn without being asked | 23 | The server refuses `end_turn` and `skip_turn` on a player's turn unless the player's message says they're done ("end my turn", "I'm done", "pass", "that's all"; the End turn button's "I end my turn." counts). The permission covers one player turn per message. Known gap: the DM can't skip a stunned player's turn by itself; the player presses End turn |
| 22 | Combat modifiers ignored gear: the combat state, initiative and AC used base stats (Alphonse's talisman took WIL to 15, +3 per rune, but the DM was told +2) | 23 | The combat state lists effective stats (gear included) and modifiers from them, plus base stats for level-ups when gear changes something |
| 23 | The DM's combat reply could end on an enemy's turn without `end_turn`, leaving the player stuck on "the Lurker's turn" | 23 | When a reply ends on an enemy's turn, the server ends it (saved as an `end_turn` call and result). If the next turn is also an enemy's, the DM plays it right away. At most one lap of the turn order per message. Player turns are never ended this way |
| 24 | The summary cut could land mid-turn (playtest 8's summary ends with the priest "still standing", one message before the killing blow) | 23 | The cut moves back to just before a player message, so whole turns are folded. The existing summary isn't rewritten |
| 25 | A tab opened before a server update kept running the old web app (playtest 8: no story log lines, no "enemies act first", log lines shown as DM bubbles) | 23 | Responses carry `X-App-Version` (from the build's index.html), and the web shows a "New version, Reload" banner when it changes. It protects tabs opened from this build on |
| 26 | A rest wrote no combat log line | 23 | "Alphonse short rest · HP 20→50/65 · WP 30→45/45" |
| 27 | The DM's text alongside tool calls included "process talk" ("Let me resolve these one at a time", "I need to end its turn first"), which looks bad in production | 23 | A prompt rule: everything the DM writes is shown to the player, so no process or bookkeeping talk. Step text stays visible. Judge it in the next playtest (an env toggle to hide step text is the fallback) |
| 28 | Every player message reached the AI twice (saved to the history, then appended again) | 23 | The context builders read it from the history only |
| 14 | Level-ups and character stats were set by the DM, unchecked: no stored stat points, and `update_character` took any totals (Alphonse's STR 20 instead of 19 stays, by the owner's choice) | 24 | Stat points are stored (`stat_points_available`, migration 015): 10 at creation, 5 per level; talent points as before. The DM spends them with `allocate_stat_points` (points to add, total checked) and `invest_talent_points` (branch checked, unlocked skills listed); unspent points stay saved. Not during a fight. Max HP/WP follow level, FOR/WIL and gear; current HP/WP move by the same amount, kept within max (a living character isn't killed by it). `update_character` is gone from story and combat |
| 31 | Story consequences had no checked tool (the DM used `update_character` for them) | 24 | `apply_story_change` in story mode only: a reason is required and shown in the log, at most ±2 per stat per call (call again for more), no base stat below 1, HP/WP follow. Temporary effects stay status effects |
| 32 | Character creation wasn't checked: the DM applied fates and the 10 points itself, and invented fates were accepted ("Vengeance", "Oathbound") | 24 | `update_character` sets only name, race, class and fates, during creation only. Fates must be from the class's domain; each fate file has `stat_changes`, applied once by the server; fates lock once set, and then the class locks too. The starting points and talent go through the level-up tools. The server checks `CHARACTER_CREATION_COMPLETE` (race, both fates, all points spent, base talent) and fills HP/WP; if something is missing, it removes the signal, shows what's missing and gives the DM one more try |
| 13 | A campaign could have more than one active fight (Saltglass Road had two) | 25 | A campaign has at most one active fight: `start_combat` (and `POST /combat`) refuse a second one. A story message sent while a fight is active gets a 409 with the fight's ID; it isn't saved and costs no AI call, and the web goes back to the fight with the message back in the box. Character creation isn't blocked |
| 6 | The internal `POST /combat` created fights with no campaign | 25 | It needs `campaign_id` and fights with that campaign's party (the request's `party` is gone). A fight's returned `campaign_id` was also empty; fixed |
| 29, 30 | A level-up or gear change during a fight was undone for current HP when the fight ended (its HP copy was written back) | 25 | At the end of a fight, current HP moves with the new max (the PR 24 rule), so a mid-fight change takes effect then; the fight's copy isn't updated live. A character that can't be read is skipped rather than synced from zero stats |
| 7 | New characters defaulted to 100 HP, and current HP wasn't kept within max | 24, 25 | PR 24 derives and fills HP/WP when creation finishes and keeps them within max on every change. PR 25 caps the 5 old rows above max (migration 016), and a short rest stays within max |
