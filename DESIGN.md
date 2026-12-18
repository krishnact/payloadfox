---
name: PayloadFox
description: Universal event gateway drawn as a telephone exchange on cream diagram paper — numbered columns, black keyline ink, red-pencil selected paths.
colors:
  diagram-paper: "#ece3cd"
  raised-plate: "#f6f0df"
  recessed-paper: "#e4dabf"
  well-paper: "#d8cca9"
  form-field: "#fbf7ea"
  hairline: "#cfc3a0"
  keyline: "#a89a72"
  ink: "#1c1d1b"
  ink-dim: "#45463f"
  muted-ink: "#5e5d52"
  red-pencil: "#a83427"
  red-pencil-bright: "#c23b2e"
  red-wash: "#ecd4cd"
  blue-ink: "#2b5fa3"
  blue-wash: "#d7e0ee"
  stamp-green: "#276b43"
  stamp-green-wash: "#d8e6d9"
  stamp-amber: "#7d5a0d"
  stamp-amber-wash: "#efe0bd"
  stamp-grey: "#5e5d52"
  stamp-grey-wash: "#e2dcc8"
typography:
  display:
    fontFamily: "'Oswald', 'Arial Narrow', ui-sans-serif, sans-serif"
    fontSize: "27px"
    fontWeight: 600
    lineHeight: 1.1
    letterSpacing: "0.015em"
  body:
    fontFamily: "'Archivo', ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
  label:
    fontFamily: "'Courier Prime', 'Courier New', monospace"
    fontSize: "11px"
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: "0.12em"
  mono:
    fontFamily: "'JetBrains Mono', ui-monospace, 'SFMono-Regular', monospace"
    fontSize: "13.5px"
    fontWeight: 400
    lineHeight: 1.5
rounded:
  sm: "2px"
  md: "4px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "20px"
  xxl: "28px"
components:
  button:
    backgroundColor: "{colors.raised-plate}"
    textColor: "{colors.ink}"
    typography: "{typography.display}"
    rounded: "{rounded.sm}"
    padding: "10px 16px"
  button-primary:
    backgroundColor: "{colors.red-pencil-bright}"
    textColor: "{colors.raised-plate}"
    typography: "{typography.display}"
    rounded: "{rounded.sm}"
    padding: "10px 16px"
  button-ghost:
    backgroundColor: "{colors.raised-plate}"
    textColor: "{colors.ink-dim}"
    typography: "{typography.display}"
    rounded: "{rounded.sm}"
    padding: "10px 16px"
  button-danger:
    backgroundColor: "{colors.raised-plate}"
    textColor: "{colors.red-pencil}"
    typography: "{typography.display}"
    rounded: "{rounded.sm}"
    padding: "10px 16px"
  input:
    backgroundColor: "{colors.form-field}"
    textColor: "{colors.ink}"
    typography: "{typography.mono}"
    rounded: "{rounded.sm}"
    padding: "9px 11px"
  panel:
    backgroundColor: "{colors.raised-plate}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    padding: "18px 20px"
  status-lamp:
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "3px 8px"
  stat-tile:
    backgroundColor: "{colors.raised-plate}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "14px 16px 12px"
---

# Design System: PayloadFox

## Overview

**Creative North Star: "The Telephone Exchange Drawing"**

PayloadFox is drawn as a working number-block diagram of a telephone exchange: one webhook seizes a trunk and rings each real destination in sequence. The interface is a plant drawing on cream diagram paper — numbered columns, black keyline ink, red-pencil marks on the selected path, blue ink for the private tunnel track — not a dark developer console and not a glossy SaaS dashboard. Every plate is a printed docket pinned to the sheet; the marketing page is the full plate, the authenticated dashboard is the same sheet calmer and indexed.

**Key Characteristics:**
- Warm cream diagram-paper ground with a faint 56px vertical column rule under every surface.
- Black keyline ink for text, borders, and plate outlines; no gradients, glass, or glow.
- Red pencil is the one mark of selection and the one primary action; blue ink is reserved for tunnel/private lines and links.
- Typewriter labels and id codes frame condensed placard headlines and Archivo body text.
- Stepped, crossbar-timed motion — a single red pulse travels along a printed path, never floats or bounces.

## Colors

The palette is a two-ink drafting set on four cuts of cream paper, plus rubber-stamp status inks.

### Neutral
- **Diagram Paper** (`{colors.diagram-paper}`): The page ground for every route and the outer sheet margin.
- **Raised Plate** (`{colors.raised-plate}`): Panels, cards, stat tiles, the top margin strip, and the marketing rail.
- **Recessed Paper** (`{colors.recessed-paper}`): Row hover, table stripes, and quiet secondary fills.
- **Well Paper** (`{colors.well-paper}`): Inline code chips, badges, and recessed wells.
- **Form Field** (`{colors.form-field}`): Inputs, textareas, selects, code samples, and the workflow canvas — the whitest cut so inputs read as writable.
- **Hairline** (`{colors.hairline}`) and **Keyline** (`{colors.keyline}`): Internal rules and the outer keyline of every plate, respectively.
- **Ink** (`{colors.ink}`), **Ink Dim** (`{colors.ink-dim}`), **Muted Ink** (`{colors.muted-ink}`): Headings and primary text, secondary text, and typewriter labels/captions.

### Primary
- **Red Pencil** (`{colors.red-pencil}`) and **Red Pencil Bright** (`{colors.red-pencil-bright}`): Plate captions, margin annotations, the selected table row, the primary button fill, and the moving pulse on the hero ladder. **Red Wash** (`{colors.red-wash}`) is its focus ring and dead-letter tint.
- **Blue Ink** (`{colors.blue-ink}`) and **Blue Wash** (`{colors.blue-wash}`): Only the private/tunnel track, the workflow switch node, links, and the private-track diagram. Never decoration.

### Status Stamps
- **Stamp Green** (`{colors.stamp-green}` / `{colors.stamp-green-wash}`): delivered, succeeded, routed, ready, up.
- **Stamp Amber** (`{colors.stamp-amber}` / `{colors.stamp-amber-wash}`): pending, inflight, retrying, and selected-row wash.
- **Stamp Red** (`{colors.red-pencil}` / `{colors.red-wash}`): dead_letter, failed, expired, error.
- **Stamp Grey** (`{colors.stamp-grey}` / `{colors.stamp-grey-wash}`): received, processing, cancelled, inert states.

**The One Red Pencil Rule.** Red is the selected path and the single primary action on a surface; at most one filled red button belongs in view. If a second filled red control appears, one is wrong.

**The Stamped Word Rule.** Status is always the literal operator word (`DELIVERED`, `RETRYING`, `DEAD LETTER`, `INFLIGHT`, `RECEIVED`) inside a square-cornered bordered chip with a solid square mark — never a glowing dot, never icon-only.

**The Blue Is Private Rule.** Blue ink appears only where the product is telling the tunnel / private-network story (the landing's private-track plate, the tunnel hero tail, links, workflow switch state). It never competes with red for action.

## Typography

**Display / Body / Label / Mono Fonts:** Oswald for uppercase park-placard headings, buttons, and meter numerals; Archivo for running paragraphs and controls; Courier Prime for typewriter plate captions, margin annotations, table headers, and form labels; JetBrains Mono for ids, payloads, dates, and code.

### Hierarchy
- **Hero Display** (Oswald 600, `clamp(40px, 4.6vw, 62px)`, line-height 1.02, uppercase): Landing headline only.
- **Page Display** (Oswald 600, 27px, uppercase, 0.015em): Dashboard page titles and landing section headings (`clamp(26px, 3vw, 38px)`).
- **Plate Heading** (Oswald 600, 19px): Sub-sections inside panels; `strong` panel headers switch to Courier Prime 12px uppercase.
- **Annotation / Caption** (Courier Prime 700, 11px, 0.12em, uppercase, muted): Margin notes set beside a section heading or in the top-right corner of an auth card; `h3` subheads use Courier Prime 700, 14px, 0.09em, red.
- **Body** (Archivo 400, 15px, line-height 1.55, max 62ch for `.lead`): Paragraphs and descriptions.
- **Label / Table Header** (Courier Prime 700, 11px, 0.10em–0.12em, uppercase, muted): Form labels, table headers, rail group labels.
- **Mono / Id** (JetBrains Mono 400, 13.5px): Inputs, event types, subjects, endpoint keys, code blocks, dates.

## Layout

- **Print-margin sheet:** The marketing layout frames the page as a full-bleed sheet inside hairline top/bottom margin strips (brand + language toggle + auth links at the top; tagline + `© 2026 · EXCHANGE 7742` at the bottom). The top strip and footer share the sheet's side rules.
- **Dashboard shell:** A 236px cream rail on the left with a 2px ink keyline (organization, environment select, grouped nav, user footer with log-out), plus a horizontal "Sheet NN · Section" docket strip across the top of the deck showing the active environment as a red-dot tag. The deck is capped at 1080px with `clamp(20px, 3vw, 44px)` gutters.
- **Hero split:** Two-column asymmetric grid (1.05fr title block / 1fr ladder plate) on desktop, stacking title → actions → ladder under 880px; the hero ladder plate uses fixed grid columns (`4 × 1fr` wire tracks, 14px node, 166px destination, 130px lamp) with one label per real group — `INBOUND`, `SELECTED PATH`, `RING` — and narrows to `10px 114px 102px` fixed tracks on phones so destination names stack above their connector and lamps stay 11px.
- **Section heads:** Section headings pair with a right-aligned typewriter margin note (`how`, `tunnel`, `connectors`, Overview `Signal board`); auth cards carry the note in the top-right corner (`SIGNAL CLEAR`, `NEW BOARD`, `PRIVATE LINE`) and hide it below 560px so it never collides with the title. No eyebrow labels sit above headings.
- **Grid & rhythm:** 4/8/12/16px spacing steps inside plates, 16px gap between dashboard panels, 28–44px deck gutters; section breaks on the landing use full-width 1.5px ink rules instead of soft shadows.
- **Responsive:** Marketing nav collapses to brand + compact EN/ID + CTA under 640px; dashboard rail becomes a top band under 860px; events split columns stack under 960px.

## Elevation & Depth

The system is flat print with one shallow plate shadow; depth comes from paper cuts, not blur.

**Shadow Vocabulary**
- **Plate shadow** (`0 1px 2px rgba(28,29,27,0.10), 0 4px 14px rgba(28,29,27,0.06)`): Every `.panel`, `.card`, and `.stat` tile. The stat tile adds an inset 3px ink top rule (`inset 0 3px 0 var(--ink)`) instead of a border so square cells read like register dockets.
- **Focus ring** (`0 0 0 3px var(--red-wash)` on inputs; `2px solid var(--red-bright)` outline with 2px offset on buttons): The only glow-like effect allowed, and it is red pencil, not light.

**The Paper Cut Rule.** Rest states are strokes + paper fill + shallow plate shadow; hover darkens to recessed paper (`--paper-2`). No dark-mode inversion, no translucent glass layers, no gradient fills on components.

## Shapes

- **Corners:** Near-square — `2px` on buttons, inputs, chips, lamps, and stat tiles; `4px` on panels and cards. No pill radii except circular attempt-log nodes (24px circles) on the events call-log.
- **Borders:** 1px hairline/keyline around plates; 1.5px ink on buttons and lamp chips; 2px ink bottom border on table headers and the rail; 2px ink on select bottom border; 3px inset top rule on stat tiles.
- **Line language:** Printed wires in the hero ladder are 1.5px static strokes — ink for normal tracks, red for the selected destination, blue dashed for the tunnel tail — with a node ring that lights red when the call reaches it. Corner ticks, dotted empty-state borders, and numbered directory cells (01–16) repeat the drawing-sheet grammar.
- **No rounded pill soup, no glass cards, no cut-corner polygons.**

## Components

- **Buttons — the red pencil key.** Oswald 600, 13px uppercase, 0.05em tracking, `10px 16px` padding, 2px radius, 1.5px ink border, raised-paper fill. Hover steps to recessed paper; active drops 1px; focus shows a 2px red outline. `.primary` is filled red-bright with raised-paper text and the only filled-red action on a screen (used for `Log in`, `Create workspace`, hero `Start a board`); `.ghost` drops the ink border to keyline and uses ink-dim text for secondary/table actions; `.danger` is transparent with red border/text; `.small` shrinks to `6px 11px` / 11px for table rows. Disabled is 45% opacity.
- **Margin Annotation / Plate Caption.** Courier Prime 11px 700 uppercase muted in the right margin of a section heading row, or absolutely placed in the top-right corner of an auth card. Panel `strong` headers use the same typewriter family in ink. Words never sit above a heading as an eyebrow.
- **Panels & Cards.** Raised paper, 1px keyline border, 4px radius, plate shadow, `18px 20px` padding. They are printed dockets, not floating cards; contents use internal hairlines and Courier Prime headers.
- **Inputs & Selects.** Form-field cream fill, 1px keyline with a 2px bottom edge, 2px radius, JetBrains Mono 13.5px, `9px 11px` padding. Focus turns the border ink and adds a 3px red-wash ring. Selects draw a custom ink chevron from two 45° gradients and reserve 30px right padding. Labels are Courier Prime 11px uppercase muted.
- **Status Lamps.** Inline-flex Courier Prime 700 11px uppercase chips, `3px 8px`, 2px radius, 1.5px currentColor border, solid 6px square mark (`::before`) plus tinted wash. `.green` / `.amber` / `.red` / `.grey` only map to the status table at the top of the events page; never used as generic UI chrome.
- **Tables — the toll register.** Full-width, 13.5px, no outer border; Courier Prime 11px uppercase muted headers with a 2px ink bottom rule; rows separated by 1px hairline; `tabular-nums`; hover fills recessed paper; selected row fills amber wash; monospace ids/dates; row actions are `.ghost.small` / `.primary.small` buttons.
- **Stat Tiles — meter dockets.** Correct-width `auto-fit minmax(170px, 1fr)` grid; raised-paper squares with 1px keyline, inset 3px ink top rule, plate shadow, and a CSS counter printing `01…NN` in JetBrains Mono at the top-right. Values are Oswald 32px uppercase; labels are Courier Prime 10.5px uppercase muted.
- **Hero Call-Progress Ladder (signature).** A raised-paper plate headed `SIGNAL BOARD` with a `synthetic traffic` stamp; four fan-out destination rows (`payments-api · HTTP`, `warehouse-sync · KAFKA`, `on-call-slack · SLACK`, `internal-billing · TUNNEL`) wired across printed column rules, labeled by real group — `INBOUND` over the four wire tracks, `SELECTED PATH` over node + destination, `RING` over the status lamps. A 42px red trail with a 9px dot steps along the selected trunk via `steps(26, end)` and the reached destination's node hits `steps(1, end)`; the busy row retries, and the tunnel row takes the dashed blue tail to `your network`. On phones, each destination stacks its id over the connector type at 11px with the full lamp chip visible. Reduced-motion keeps the printed wires and removes travel.
- **Tunnel Plates.** `cloud router → outbound TLS · mTLS stream → your network` box drawn in blue ink with dashed border and blue underline labels; service aliases `billing-internal`, `db-primary`, and `arbitrary tcp — refused` as the proof list.
- **Connector Directory.** 16 numbered cells (`01 HTTP` … `16 Google Pub/Sub`) in a 6-column responsive grid of raised-paper squares with small red numbers and ink names — the index plate for the exchange.
- **Routing Board (Overview signature).** The dashboard home draws the live path from real data: `SOURCE` column (source name + type), a printed ink wire with arrowhead and a stepping red trail, `ROUTE` column (name + mode · destination count), second wire, and `DESTINATIONS` column (name + connector type, green square when enabled, grey when off). Head-note counts read `Sources N → Routes N → Destinations N`; the three columns stack with vertical wires under 760px.
- **Events Register & Attempt Call-Log.** Two-column split panel: Events toll register (mono type/subject, stamp status, nowrap tabular timestamp) and Deliveries table; selecting a delivery reveals Attempt history with circular numbered nodes linked from each node to the next only (the line ends at the last attempt), `#`/Response/Latency columns squeezed to `1%` and the Error column taking the freed width.

## Interactive Patterns

- **Source methods & auth editors** — checkbox chips for HTTP methods (empty = any method), segmented auth presets (none, header secret, Bearer, Basic), provider signature presets (none, HMAC, Midtrans), and a method switchable sample request with copy buttons.
- **Destination product picker** — searchable, category-filtered grid of connector cards with brand-toned icon badges; each product renders its schema fields (text, password, select, checkbox, textarea, tunnel-service picker) plus collapsible advanced sections (auth, headers KV, retries, payload transform ops).
- **Condition & transform builders** — every operator is a labeled select with a plain-language hint (`equals — Exact match`, `is one of — Comma-separated list`), free-text paths get datalist suggestions, and transform rows swap inputs based on the chosen op instead of exposing JSON.
- **Live routing board** — animated dashed wires and a red stepping pulse connect source cards through bus lines to route cards and destination rails; every card expands in place to show metadata and a `Configure →` link, and unconnected sources/destinations are called out.
- **Workflow graph canvas** — dotted field, draggable node cards with input/output ports, drag-from-port bezier connections with arrowheads, fan-out/fan-in edges, branch ports on Switch cards, palette drag/drop, zoom/fit/pan, click-to-select node/edge inspector, and keyboard `Delete`/`Esc`.
- **Workflow live test** — a compact live bar above the canvas (event type, subject, payload popover, `Run live test`) streams the dry-run trace through the graph: active edges turn blue, animate dash + spark, each node steps through running (pulsing ring) → ok/filtered/skipped/failed badge with a data peek, and the inspector exposes Config / Data tabs with copyable input, output and delivery lists. The trace strip below the canvas lists each step and jumps to its data.
- **Dropdowns** — every select in the app uses the design-system `SelectMenu` (compact, keyboard navigable, paper plate trigger with 2px keyline bottom and check-marked menu) or `SearchSelect` when filtering is needed; native `<select>` chrome is not used in the dashboard.
- **Theme & copy affordances** — single theme toggle with sun/moon icon, copy buttons that flip to a green check for 1.6s, and inline status flashes that auto-clear after ~2.6s.

## Do's and Don'ts

### Do:
- **Do** keep the ground cream diagram paper with the 56px vertical column rule visible under every route.
- **Do** put the red pencil on exactly one primary action per surface and use red-bright (`#c23b2e`) fill for it.
- **Do** set status words in uppercase Courier Prime inside a bordered lamp chip, using literal values (`delivered`, `retrying`, `dead_letter`, `inflight`).
- **Do** frame panels with 1px keyline borders, 4px corners, raised paper, and the shallow plate shadow.
- **Do** use Oswald uppercase for headings/buttons/values, Archivo for body, Courier Prime for labels/table headers, JetBrains Mono for ids/code/inputs.
- **Do** keep blue ink exclusively for the tunnel/private track and links.
- **Do** keep the landing and dashboard at equal commitment: the landing runs the full animated plate; the dashboard draws the live routing board on Overview, uses register dockets, the "Sheet NN" strip, and the events call-log while staying calm enough to operate.
- **Do** keep the marketing top strip's `Log in` link visible on phones beside the compact `Get started` button.
- **Do** keep both themes legible: use semantic tokens (`--paper-*`, `--ink*`, `--red*`, `--blue*`, `--field`) instead of hard-coded hexes in components, and use `--on-accent` for text on filled red buttons.
- **Do** make product configs interactive (pickers, checkboxes, selects, drag ordering) rather than raw JSON textareas; keep JSON only for raw sample payloads and service-account key paste.

### Don't:
- **Don't** introduce dark surfaces, neon glows, gradients, glassmorphism, or drop shadows deeper than the shallow plate shadow (`0 1px 2px rgba(28,29,27,0.10), 0 4px 14px rgba(28,29,27,0.06)`).
- **Don't** round corners past 4px or use pill-shaped buttons/chips.
- **Don't** stack typewriter eyebrow labels above headings; put the words beside the heading or in the card corner.
- **Don't** paint a side-stripe accent on code samples or panels; use a full keyline border and an inset top rule instead.
- **Don't** use red for decoration or a second filled red button on the same screen.
- **Don't** use status colors (green/amber/red/grey) as arbitrary UI accents — they belong only to `.lamp` and the attempt call-log nodes.
- **Don't** soften motion into eased bobbing; the hero pulse and ring use stepped (`steps()`) timing and respect `prefers-reduced-motion`.
- **Don't** add third-party font or icon requests; fonts are self-hosted in `apps/web/static/fonts/` and marks are drawn in CSS/SVG.
- **Don't** leave a data table or form as the only representation of a pipeline: draw the flow (Overview board, Routes flow strip, Workflow canvas).
- **Don't** fall back to native `<select>` elements; use `SelectMenu` / `SearchSelect` so dropdown menus keep the paper-plate, keyline and red-pencil active styling.
