# STRATEGIES.md — selection policies, learning, approved test library (vFINAL-3)

A **skill** says HOW to prove something. A **strategy** says WHEN to pick which skill, with what
weights, pins and vetoes. Strategies are per-project rows in `qa_strategies` (JSONB `body`,
schema `schemas/strategy.json`), editable in the console (`/qa/strategies`), versioned
through `qa_config_revisions (kind=strategy)`.

## Strategy body

```yaml
key: backend-default
title: Backend service default
status: active                    # draft | active | retired
appliesWhen:                      # all must match (ImpactSet / ticket / project facts)
  layer: [backend]
  not: { area: [voice-*] }
weights:                          # multiply the selector's base score
  gotest-unit: 1.5
  observability-logs-metrics: 1.2
  playwright-ui: 0                # 0 = never for this strategy
pins:                             # always include when the kind applies
  - { kind: integration, skillKey: db-seed-and-query }
requireKinds: [unit, integration] # plan must contain these kinds or emit RISK note
forbidKinds: [voice]
minCasesPerAc: 1
regression:
  includeAreas: true
  maxTests: 200
costCeiling: medium
```

## Selection algorithm (`pkg/lib/strategies/select.go`, called from S06)

For each plan case:
1. Needed kinds from ApplicabilityDecision ∩ case kind.
2. Candidates = project-enabled skills where `proves ∩ needed ≠ ∅` and `requires.env ⊆ environment.capabilities` and all `requires.secrets` resolve.
3. Base score = Σ matched `applicability.signals` (+1 each, `ac.mentions` +2) + maturity bonus (approved +2, experimental +1, proposed 0) + history (pass rate × 2 − flake rate × 3 − cost class penalty).
4. Apply the first matching strategy's weights/pins/forbids; then MEMORY `do_not` vetoes; then cost class vs project ceiling (needs `--allow-costly` or approver).
5. Pick the top skill; record `StrategySelection {caseId, skillKey, strategyKey, score, reasons[], alternatives[{skillKey, score, why_not}]}` to `qa_strategy_selections` and bundle `06-strategy-selection.json`.
6. Score ≤ 0 or no candidate → **selection gap** → `StrategyProposal(kind=gap)` and a RISK note on the AC.

Deterministic given the same inputs (unit test with 12 fixture cases).

## Learning — `qa_strategy_proposals`

Triggers (`pkg/lib/strategies/learn.go`, run at S11 and nightly):
- **gap** — a case had no fitting skill.
- **repeated custom verifier** — ≥ 3 `custom-verifier` assets with similar manifests (embedding ≥ 0.85) across runs → propose a new skill folder.
- **pattern** — same authoring pattern (template diff similarity) in ≥ 5 runs → propose template into an existing skill.
- **failure pattern** — same classification + message signature ≥ 5 times → propose a strategy veto/weight or a `known_flakes` MEMORY entry.
- **human** — `/forge-qa strategy propose "…"`, console button.

Proposal `{id, kind, evidence[{runId, caseId, excerpt}], draft{skillFolderZipKey | strategyBody | templatePatch}, status proposed|in_review|approved|rejected|changes_requested, reviewer, decidedAt}`.
Approval installs a skill as `experimental` (project-scoped) or applies the strategy body as a new
config revision. Auto-promote experimental → approved after `learning.promoteAfterGreenRuns`;
demote on flake rate > `learning.demoteOnFlakeRate`. Decisions are written to MEMORY section
`strategies` with provenance.

## Approved test library — `qa_test_assets` + `qa_test_asset_versions`

Every asset authored in a run (test file, twoway template + WAV, k6 script, dataset, verifier
tool, voice scenario, Playwright spec) is registered at S08/S11 as a `TestAsset`
`{project_id, skill_key, path, name, fingerprint (sha256 of normalized content), origin run|import|human, reusable, retired, provenance{runId, ticketRef, stepsRev, acIds[]}, stats{uses, passes, fails, flakes, lastUsedAt}}`
with `approval ∈ candidate | approved | retired`. Approval is human (console/API) or automatic
after passing in two later runs (`library.autoApproveAfterPasses: 2`). S05 searches the library
FIRST (areas, skill, AC-text similarity) and prefers approved assets (reuse › amend › new).
Assets retire after `library.retireAfterFails: 3` consecutive failures; retired assets are never
selected but stay visible with history. `GET /v1/library?ac=&area=&skill=&status=`.

Inventory ≠ library: inventory (`qa_inventory_files`) is every test file that exists on disk;
the library is the curated, approved, fingerprinted subset with provenance.
