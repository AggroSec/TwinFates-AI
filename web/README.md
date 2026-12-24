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

Accounts, the campaign list, new campaigns, the character-creation chat and narrative play, with history restored on reload. **Combat isn't playable in the browser yet** (it streams over SSE, next phase). If a fight starts, the chat locks with a notice; finish it in the CLI for now.

## Notes

- **The UI never calculates game numbers.** It only shows what the server returns (the Golden Rule).
- **The session (JWT + refresh token) is kept in `localStorage`** so it survives reloads. The tradeoff is that any XSS on this origin could read it. Moving to httpOnly cookies is on the security follow-up list.
- **Built for phones first:** inputs are at least 16px (stops iOS zooming in on focus), tap targets are at least 44px, and the layout respects safe-area insets.
- **The DM's replies are rendered as Markdown** with `react-markdown`, which ignores raw HTML by default, so a model reply can't inject markup or scripts.
