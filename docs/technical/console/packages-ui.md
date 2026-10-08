---
title: packages/ui (@forge-qa/ui)
ticket: U-015
audience: technical
related: [U-020, U-001, U-016, U-018, E-006]
updated: 2026-10-06
---
# packages/ui (`@forge-qa/ui`)

The design system of the Forge Console. It owns the brand tokens (light and dark), 20 primitives vendored from shadcn on Base UI, the patterns every screen reuses (shell, tables, status chips, evidence viewer, editors, charts), and TanStack Form bindings. Page tickets import components from here and pass every user-facing string as a prop, so no page keeps its own copy of a button or a table and a later extension can mount the same components.

`ui` sits low in the dependency graph of `FORGEQA/spec/FRONTEND.md` section 4: it may import `@forge-qa/platform` and nothing else internal. It knows nothing about contracts, transport or auth.

## How it works

```mermaid
flowchart LR
  tokens["tokens.css + tokens.ts<br/>light and dark variables"] --> theme["@theme in tokens.css<br/>Tailwind v4 utilities"]
  theme --> prim["primitives<br/>Base UI + shadcn markup"]
  prim --> pat["patterns<br/>shell, table, chip, viewers"]
  prim --> forms["forms<br/>TanStack Form + Zod"]
  portal["PortalContainerProvider"] -.-> prim
  pat --> app["apps/web/console"]
  forms --> app
  gallery["gallery<br/>every component, every fixture"] --> tests["Vitest, axe, Playwright"]
  pat --> gallery
```

### Tokens

`src/tokens/tokens.css` declares one CSS variable per semantic token (`--fqa-background`, `--fqa-pass`, ...) for light (`:root`, `:host`) and dark (`.dark`, `:host(.dark)`), then exposes them to Tailwind with `@theme inline` (`bg-card`, `text-pass`, `border-control`). `src/tokens/tokens.ts` exports the same values for code that needs them (Monaco themes, charts). A test fails when the two drift.

| Token group | Values |
|---|---|
| Brand | ink `#182A2E`, paper `#F7FAFA`, teal `#0B6E6E`, ground `#0E1719`, mint `#43B3AD`, line `#D5DEDE`, fail `#8B2E2E`, risk `#9A6212` |
| Status | pass, fail, risk, awaiting, kicked-back, untested, info; each has a light and a dark value |
| Fonts | IBM Plex Sans and IBM Plex Mono, served from `@fontsource` (`fonts.css`), never a CDN |

Every text pair, every status colour on its own tint and every control border is checked against WCAG contrast (4.5:1 text, 3:1 control borders) in both themes by `tests/components/tokens.test.ts`. No token is purple or neon: the screen designs show a purple for "awaiting", the brand rules forbid it, so awaiting is a slate blue and every status also has its own icon and word.

To use the tokens, the app stylesheet imports the Tailwind preset first and then the package:

```css
@import "@forge-qa/tailwind-config/preset.css";
@import "@forge-qa/ui/fonts.css";
@import "@forge-qa/ui/tokens.css";
```

`tokens.css` carries `@source` for the package's own components, so Tailwind finds their classes. Dark mode is the `dark` class on any ancestor, or on the shadow host.

### Primitives

`src/primitives/*.tsx` are vendored from shadcn/ui 4.21.3 (Base UI variant) and adapted to the tokens. Each file starts with a header naming the upstream version; an upstream update is a reviewed pull request, never a silent edit. A test fails if a primitive loses its header.

button, input, label, select, checkbox, radio, switch, dialog, drawer, popover, tooltip, menu, tabs, toast, badge, card, table, skeleton, separator, scroll-area.

Notes for authors:

- Base UI has no Drawer part: `Drawer` is a `Dialog` docked to an edge.
- Base UI renders checkbox, radio and switch as role elements, not native inputs, so a wrapping `<label>` does not name them. Use `ControlLabel` (`<ControlLabel><Checkbox /> Nightly</ControlLabel>`) or `aria-label`.
- Toast close buttons are forced reachable (`aria-hidden={false}`): Base UI hides them from assistive technology until hover while leaving them in the tab order.

### Portals and shadow roots

```mermaid
sequenceDiagram
  participant App as extension or console mount
  participant P as PortalContainerProvider
  participant D as Dialog, Menu, Popover, Tooltip, Select, Toast
  App->>P: container = element inside the shadow root
  D->>P: usePortalProps()
  P-->>D: { container }
  D->>App: popup renders inside the container
  Note over D: focus guards and focus trap live in the same tree
```

Floating primitives never hard-code `document.body`. With no provider they fall back to the body; with `<PortalContainerProvider container={el}>` every dialog, drawer, menu, popover, select, tooltip and toast mounts inside `el`. The gallery section "Dialog in a shadow root" shows the intended setup, including copying the document styles into the shadow root.

### Patterns

| Pattern | Notes |
|---|---|
| `app-shell`, `side-nav`, `project-switcher`, `page-header` | `AppShell` has a skip link, one banner and one main landmark. `SideNav` takes groups and a `renderLink` so the app can plug its router's Link in; a link must set `aria-current="page"`. `ProjectSwitcher` is props only. |
| `data-table` | TanStack Table v9. Columns are `{ id, header, accessor, cell?, sortable?, align? }`. Sorting is ascending first. `onExportCsv(csv, rows)` receives the CSV of the visible order; a cell starting with `=`, `+`, `-` or `@` is neutralised. Without rows it renders the empty state. |
| `status-chip` | pass, fail, risk, kicked_back, awaiting, untested. Text label plus icon, never colour alone. Colours come from `--fqa-*` variables. |
| `stage-timeline`, `ac-matrix`, `cost-bar`, `countdown` | Run detail pieces. `CostBar` is a `meter`; `Countdown` takes an injectable clock and is a `timer`. |
| `evidence-viewer` | Tabs for the junit tree, a video with WebVTT chapters, a log excerpt and a two-column transcript. `parseJunitXml` and `parseWebVtt` live in `@forge-qa/ui/patterns/evidence-parsers`. A failing case is a disclosure; choosing a chapter sets `video.currentTime`. |
| `json-view`, `markdown` | `JsonView` masks listed keys. `Markdown` drops raw HTML, scripts, handlers and `javascript:` URLs (react-markdown with rehype-sanitize). |
| `code-editor`, `diff-editor` | Monaco, loaded by a dynamic `import()` on first mount, with loading and error states. A `loader` prop replaces Monaco in tests. Pages never import `monaco-editor`. |
| `chart` | Recharts behind one prop shape. The drawing is hidden from assistive technology; the same numbers are a visually hidden table. Series differ by dash pattern as well as colour. |
| `empty-state`, `error-state`, `forbidden`, `not-found-in-project`, `loading` | The required page states. `ErrorState` is `role="alert"` with Retry; `Loading` is a polite live status. |

### Forms

`forms/*-field.tsx` bind one TanStack Form field to a labelled control: `TextField`, `SelectField`, `MultiField`, `YamlField`, `SecretField`. `forms/validators` has the Zod helpers `requiredText`, `yamlText` (reports the YAML line) and `oneOfMany`; messages are passed in so they can be translated.

- Errors show after the field is touched or a submit was tried, linked with `aria-describedby`. Register the schema for `onChange` **and** `onBlur`, otherwise an untouched empty field is never validated.
- `SecretField` is write-only: a stored secret shows a label and a Replace button, the value never reaches the DOM, and Cancel clears what was typed.

## Interfaces

Subpath exports only; there is no barrel and no root export.

| Import | Contents |
|---|---|
| `@forge-qa/ui/tokens`, `/tokens.css`, `/fonts.css` | TS tokens, CSS variables and Tailwind theme, font faces |
| `@forge-qa/ui/portal` | `PortalContainerProvider`, `usePortalContainer`, `usePortalProps` |
| `@forge-qa/ui/primitives/<name>` | one file per primitive |
| `@forge-qa/ui/patterns/<name>` | one file per pattern, plus `evidence-parsers` and `csv` |
| `@forge-qa/ui/forms/<name>` | field bindings, plus `validators` |

Packages expose source, which the console's Vite compiles with the React Compiler.

## Data

None. Props in, DOM out. The gallery fixtures (`src/fixtures`) are hand-written JSON-shaped data; they do not use production data.

## Configuration

No configuration keys. The gallery port is 4173 (`vite.config.ts`).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Monaco chunk fails to load | `CodeEditor` and `DiffEditor` show an alert with the caller's `errorLabel`; the next mount retries | Alert text instead of a blank box |
| Malformed JUnit XML | `parseJunitXml` throws `junit: malformed XML`; the caller decides what to show | Error from the page, not a crash in the viewer |
| Unparseable WebVTT cue | The cue is skipped | Fewer chapters |
| Markdown with scripts | Dropped by the sanitiser | Text without the script |
| A screen changes a status colour | The visual test fails with a pixel diff | Red CI until baselines are updated |

## Observability

The package logs nothing and sends no telemetry. Components receive no tokens, secrets or e-mail addresses; `SecretField` never renders a stored value.

## Run and test locally

```bash
pnpm install
pnpm --filter @forge-qa/ui exec playwright install --with-deps chromium   # once per machine
pnpm --filter @forge-qa/ui gallery                                         # http://127.0.0.1:4173
pnpm --filter @forge-qa/ui test lint typecheck                             # the ticket's command
```

`test` runs Vitest (components, jsdom axe, portal) and then Playwright (visual baselines, axe in Chromium with colour contrast, shadow-root focus trap, real video seeking). `test lint typecheck` are step names for `scripts/run.mjs`: `pnpm` would otherwise hand them to Playwright as test filters. Node 22.22 or newer is required (jsdom 30).

Gallery URLs: `?section=<module>` shows one component (`status-chip`, `data-table`, ...), `?theme=dark` switches theme.

### Accessibility checks

Two layers run on the same fixtures (`src/fixtures/catalog.tsx`), light and dark:

1. `tests/a11y/a11y.test.tsx` runs axe-core in jsdom over every primitive and pattern, and again with the popup open. jsdom has no layout, so colour contrast is not evaluated there.
2. `tests/visual/a11y.spec.ts` runs the same rules in Chromium on the gallery with colour contrast on, closed and with each popup opened.

Both fail on serious or critical violations. The one exclusion is Base UI's unnamed focus sentinel spans (`[data-base-ui-focus-guard]`), which axe reports as unnamed buttons; they are library internals.

### Visual baselines

Screenshots live in `tests/visual/__screenshots__/` and are taken by Chromium on Linux with the bundled fonts. A change to a StatusChip colour (or any pixel of a baselined section) fails `pnpm --filter @forge-qa/ui test` with a diff image until the baseline is regenerated:

```bash
pnpm --filter @forge-qa/ui test:visual:update
```

Review the changed PNGs in the pull request before merging. The negative test in `tests/visual/status-chip.spec.ts` proves the comparison detects a changed colour and never rewrites a baseline itself.
