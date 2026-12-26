# Twin Fates: web client

React + TypeScript (Vite). The Go server serves the production build at `/app/` (`internal/server/web.go`); the API stays at the root.

## Commands

| Command | What it does |
|---|---|
| `npm ci` | install dependencies (`make web-install`) |
| `npm run dev` | hot-reload dev server on `:5173`, proxying API calls to `:8080` (`make web-dev`) |
| `npm run build` | type-check and build to `dist/` (`make web-build`) |
| `npm test` | unit and component tests (vitest + Testing Library) |
| `npm run lint` | oxlint |

Point the dev proxy at another backend with `API_TARGET=http://host:8080 npm run dev`.

## Layout

```
src/
  api/        fetch wrapper (token refresh on 401), session storage, typed endpoints
  auth/       auth context + route guards
  components/ shared UI
  pages/      one file per route
```

## What works so far

Accounts, the campaign list, new campaigns, the character-creation chat, narrative play, and combat. History is restored on reload, and a fight in progress resumes.

Combat turns stream over SSE (`src/api/sse.ts`). `EventSource` can't POST, so the stream is read from a `fetch()` body. Narration shows as each piece arrives; the final `meta` event says whether the fight continues. If a turn fails, the chat drops back to narrative mode like the CLI does, and puts your action back in the box.

When character creation finishes, the app sends "I'm ready. Let's begin." for you, so the opening scene arrives without you typing anything.

The character sheet (`src/components/CharacterPanel.tsx`) sits beside the chat on wide screens. On a phone it's an HP/WP/AP strip under the top bar that opens into the full sheet: XP, fates, stats, status effects, equipment and inventory. It refetches after every DM reply, since tools may have changed the numbers. During a fight, HP/WP/AP come from `GET /combat/{id}`, because the combat session holds the live values until the fight ends. The sheet works out nothing itself: even the XP needed for the next level comes from the server (`next_level_xp`).

In a fight, the combat panel (`src/components/CombatPanel.tsx`) shows the round, whose turn the server says it is (`current_turn`), and a card for each fighter in turn order: HP/WP/AP, AC, defending, status effects, and down. On a phone it's one line that opens into the list. When the fight ends it collapses to a short summary. **End turn** sends "I end my turn." for you. It's only a shortcut: the turn never ends on its own, because skills that cost 0 AP but some WP can still be used with no AP left.

## Notes

- **The UI never calculates game numbers.** It only shows what the server returns (the Golden Rule).
- **The session (JWT + refresh token) is kept in `localStorage`** so it survives reloads. The tradeoff is that any XSS on this origin could read it. Moving to httpOnly cookies is on the security follow-up list.
- **Built for phones first:** inputs are at least 16px (stops iOS zooming in on focus), tap targets are at least 44px, and the layout respects safe-area insets.
- **The DM's replies are rendered as Markdown** with `react-markdown`, which ignores raw HTML by default, so a model reply can't inject markup or scripts.
