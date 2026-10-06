Build the BUILD_MAP for this project: an interactive build-map tracker for our Cursor Cloud Agent build, published as an artifact and saved as `<PACK>/plan/BUILD_MAP.html` in the build pack.

## Inputs (use what is in this conversation; ask only for what is truly missing)

- **Tickets:** the ticket JSON for this project (`tickets/*-tickets.json`). Each ticket needs `tempId`, `summary`, `priority`, `why`, `acceptanceCriteria[]`, `blockedByTempIds[]` and `technicalDetails.services[]`. The services are lock folders, written repo-root-relative, e.g. `pkg/lib/foo`.
- **UI tickets:** the screen files they build to (`ui/screens/<id>-<slug>.png` + `screens.json` with `{id, slug, route, title, tickets[]}`), if screens exist.
- **Team:** people and their home lanes (which ticket areas each owns). Default: Shawn = platform, skills, install, quality · Dev 1 = API, connectors, console · Dev 2 = worker, voice. Rename lanes to fit this project.
- **Agent windows per person:** default 6.
- **Merge windows:** default 08:30, 13:00, 17:00 on a 08:00–17:00 working clock.
- **Repo and pack folder:** the project's own repo and its spec-pack folder `<PACK>/` (e.g. `FORGEQA/`); code lives outside it.

If the FORGE-QA pack is attached, reuse its generators instead of rewriting them. They are `FORGEQA/tools/ticket-gen/gen_plan.py`, `gen_map.py`, `next.py` and `make_all.py`. Adapt the constants (people, lanes, agents per person, windows, sizes, gate membership) and the ticket-group mapping.

## Step 1 — Schedule model (Python, `tools/ticket-gen/gen_plan.py` → `plan/schedule.json`)

1. **Graph.** Blockers come from `blockedByTempIds`. Fail on unknown ids and cycles.
   - Lock folders overlap when one equals the other or is a sub-folder of it.
   - Report every pair of tickets that could run at the same time (neither is an ancestor of the other) and whose locks overlap. Fix these by narrowing a lock or adding a true dependency.
2. **Size.** Give each ticket S, M, L or XL = 4 / 7 / 11 / 16 working hours. That covers the agent run plus review fixes until the PR is green.
   - Derive the size from AC count, the word count of `what` and the lock count: score = ACs + words/60 + 0.3 × locks, with thresholds at the 20th, 50th and 80th percentiles.
   - Allow per-ticket overrides, e.g. E2E and interface/contract tickets.
3. **Priority.** Priority = remaining critical path in hours: `rank(i) = hours(i) + max(rank(child))`.
4. **Simulation.** Merge windows only.
   - At each window, merge every PR that is green, then start ready tickets in priority order.
   - A ticket is ready when all its blockers are merged, an agent window is free and no running ticket holds an overlapping lock.
   - Assign the home-lane owner first. Otherwise the person with the most free windows **borrows** it.
   - A window stays held until its ticket merges.
   - A ticket started at the 17:00 window gets a 3-hour overnight credit for its first autonomous pass.
   - Kick-off is Day 1 08:00.
5. **Gates G0…Gn.** A gate is a named set of tickets with runnable checks and an "if red" action.
   - G0 = the skeleton and G1 = the contracts (shared types, ports + fakes, CI). Both block everyone.
   - The later gates stop only their own lane.
   - A gate is reached at the window where its last ticket merges.
6. **Write `plan/schedule.json`:**
   - Top level: `module, people, homeLanes, agentsPerPerson, hoursPerDay, mergeWindows[], durationsHours, makespanDays, makespanLabel, workdays, agentHours, agentDays, peakAgents, criticalPath[], criticalHours`.
   - `gates[]`: `{key, name, blocking, reachedDay, reachedLabel, members[], checks[], ifRed}`.
   - `tickets[]`: `{id, summary, group, owner, slot, home, borrowed, size, hours, start, ready, end, startLabel, readyLabel, mergeLabel, deps[], unlocks[], locks[], critical, rankDays, gate, screens[]}`. `start`, `ready` and `end` are in working days (hours ÷ 9). Labels look like `Day 3 13:00`.
   - `events[]`: `{t, label, merged[], starts[], queued[], running[]}`.
7. **Print** the finish, peak agents and critical path. Also print a finish grid by agents per person (3/4/5/6/8/10) × merge cadence (2 windows / 3 windows / every 30 min) so the team can see where adding agents stops helping.

## Step 2 — The page (`tools/ticket-gen/gen_map.py` → `plan/BUILD_MAP.html`)

One self-contained HTML file with `schedule.json` embedded as a `<script type="application/json">` data block.
- Title: `<PROJECT> Build Map`.
- Fonts: IBM Plex Sans + IBM Plex Mono from Google Fonts, with real fallback stacks.
- Colours: every colour is a CSS token on `:root`, with dark-mode overrides under `@media (prefers-color-scheme: dark)` guarded by `:root:not([data-theme="light"])` and again under `:root[data-theme="dark"]`. `body` gets an explicit background. There is one colour token per lane, used everywhere that lane appears.
- No external scripts.
- Works at phone width: 16px side gutter, and only the timeline and table scroll sideways.

**Sticky header:**
- Title and stats: tickets · people × agent windows · merge windows · agent-hours · last merge label and working days · spec-pack folder and repo.
- Four tabs: Tracker (default) · Agent timeline · Gates · All tickets. A bare `#tracker`, `#timeline`, `#gates` or `#tickets` hash opens that tab.
- A progress bar with an "N/139 merged" count.

**Tracker:**
- **Start now:** tickets whose blockers are all merged, that are not running or merged, and whose locks don't overlap a running ticket. This is the same rule as `next.py`.
  - Sort by `rankDays`, highest first.
  - Each row shows the id, summary, a "critical" chip, size, the planned person and agent (plus "home X" when borrowed), and the first two lock folders.
  - Each row has a **Started** button.
  - The heading reads "Start now · N ready · M free agent windows".
- **Held by a lock:** the ticket that holds the lock.
- **Running:** with **Merged** and **Undo** buttons.
- **Next up (one blocker left):** the top 14, each showing "after X merges".
- **Merged-ids box:** paste ids (`/[A-Z]-\d{3}/g`) to mark them merged, with unknown ids reported. Also a **Copy merged list** button (clipboard, falling back to selecting the text) and a **Reset** button that needs a second click to confirm.
- Progress is kept in `localStorage`, wrapped in try/catch. The page works without it and says progress is per-browser.

**Agent timeline:**
- One row per person × agent window, grouped by person, with day columns plus a dotted line at each intra-day merge window.
- Each ticket is a positioned bar coloured by lane. The bar is solid from start to `ready` and pale from `ready` to the merge (a CSS gradient at `--rp%`).
  - Critical-path bars get an accent outline; borrowed bars get a dashed outline.
  - The title shows start / green / merge labels.
  - Merged bars fade and running bars get an inset ring.
- Gate lines are solid for blocking gates and dashed otherwise. Their labels stack into rows so they never overlap.
- A lane legend sits above the timeline.

**Gates:** one card per gate showing blocking vs lane-only, the forecast window, the ticket count, the checks (backticks become `<code>`), "If red", clickable member ids, and live "n/m merged" or "reached — run checks".

**All tickets:**
- A filter box that matches id, summary, owner, lane and locks.
- A table with columns: Ticket (+ crit chip), Summary, Agent (+ borrowed chip), Size, Start window, Blockers, Unlocks, Gate. Sorted by start.

**Detail drawer** (opened from any row, bar or id link; closed with Close or Esc):
- id, summary, state chip, gate chip.
- Agent (borrowed/home), forecast start · green · merge · size (hours).
- Start-when blockers as links, with ✓ when merged. Unlocks as links. Lock folders in mono. Area · priority · AC count. The ticket file path. `why`.
- Design screen thumbnails linking to the PNGs, when the ticket has screens.
- Mark started / merged / undo buttons.

**Screen links** resolve against a `--screen-base` argument:
- `../ui/screens/` for the copy in the pack.
- `screens/` for the published artifact, which uploads the PNGs as files at `screens/<file>.png`.

## Step 3 — Publish and check

- Render the page once headless:
  - no console errors;
  - click Started → Merged on the first ticket and confirm Start now updates;
  - open one UI ticket's drawer and confirm the thumbnails load.
- Publish the artifact version (`--screen-base screens/`, with the PNGs as files). Save the pack version to `<PACK>/plan/BUILD_MAP.html`.
- Tell me in two lines: finish forecast, peak agents, and the critical path.
