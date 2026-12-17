# Design

<!-- impeccable:design-schema 1 -->

## World

Railway signal-box / interlocking instrumentation. "Route anywhere" is a
literal signal box routing trains onto tracks; routes send events to
destinations the same way. Red/amber/green are the real block-signal
semantics, reused directly for delivery status (dead_letter / retrying /
succeeded) — never decorative.

## Tokens

Defined in `apps/web/src/app.css` as CSS custom properties.

- **Ground**: `--iron-0/1/2/3` — near-black oxidized iron, darkest at the
  page body, lightest on raised panels.
- **Ink**: `--ivory` (primary text), `--ivory-dim` (secondary), `--muted`
  (tertiary/labels).
- **Accent**: `--brass` / `--brass-bright` / `--brass-dim` — carries nav
  selection, primary buttons, kickers, focus rings. Committed color
  strategy: brass owns the accent role everywhere, never shared with
  another hue outside the signal lamps.
- **Signal lamps**: `--signal-green/amber/red` (+ `-dim` fill pairs) — used
  only for status, via the `.lamp` component. Never used as arbitrary UI
  color.
- **Type**: `--font-display` (Oxanium — kickers, headings, buttons, nav),
  `--font-body` (Archivo — paragraphs, inputs), `--font-mono` (JetBrains
  Mono — ids, payloads, code).
- **Radius**: `--radius` (3px, tight/mechanical) and `--radius-lg` (6px,
  panels).

## Components

- `.panel` / `.card` — instrument plate: gradient iron fill, hairline
  border, inset top highlight + drop shadow (`--shadow-plate`).
- `.kicker` — stenciled plate label: brass, uppercase, tracked, with a lit
  dot marker.
- `button` / `.btn` — a thrown lever: brass gradient fill, uppercase
  display type. `.ghost` and `.danger` variants; `.small` for inline
  table actions.
- `.lamp` — signal/status pill, four states (`green` / `amber` / `red` /
  `grey`), each a filled dot + tinted background. This is the only place
  status color appears.
- `.stat-grid` / `.stat` — instrument tiles for dashboard numbers.
- `.empty` — dashed-border plate for empty states.
- Tables use uppercase tracked headers and hover-highlighted rows, no
  heavy borders — reads like a block-instrument register.

## Surfaces

- **Persuade** — `/` (landing). Full commitment: animated signal board
  demo in the hero, tunnel diagram, connector chip grid. Brass/signal
  palette at full saturation.
- **Operate** — everything under the authenticated shell
  (`src/routes/(app)/`): overview, sources, destinations, routes,
  workflows, events & deliveries, tunnel agents, API keys, billing,
  settings. Same tokens, calmer composition — precision over spectacle,
  per the Operate mode's register. Sidebar nav with org/environment
  switcher is the one piece of chrome every Operate page shares.
- Auth pages (`/login`, `/signup`, `/accept-invite`) sit in the
  `(marketing)` route group — same world, centered single-card layout.

## Known follow-ups

- Fonts are self-hosted in `apps/web/static/fonts/` (variable woff2, latin +
  latin-ext; OFL notices in `fonts/OFL.txt`; three latin weights preloaded in
  `+layout.svelte`). No third-party font requests.
- No dark/light mode toggle — the iron world is the only theme. Revisit if
  a light mode is ever requested; nothing here assumes it.
