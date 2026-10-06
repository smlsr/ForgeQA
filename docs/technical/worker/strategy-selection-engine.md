---
title: Strategy selection engine
ticket: W-012
audience: technical
related: [P-018, P-003]
updated: 2026-10-06
---
# Strategy selection engine

`pkg/lib/strategies` chooses, for every planned test case, the skill that proves it. A skill says how to prove something; a strategy says when to pick which skill. The engine scores every skill that could prove the case, applies the project's strategies, the MEMORY `do_not` vetoes and the cost ceiling, and records the winner with its reasons and the alternatives it rejected. A case no skill fits becomes a selection gap: a learning proposal and a RISK note instead of a silent hole in the plan.

The choice is deterministic. Equal inputs give an identical result, and no part of the score depends on map order, wall-clock time or randomness.

## How it works

```mermaid
flowchart TD
  case[TestCase + SelectionFacts] --> load[load skills, case inputs, config, strategies, MEMORY do_not]
  load --> cands["candidates: proves ∋ kind, plus pins"]
  cands --> score["score = signals + maturity + history − cost class"]
  score --> weight["first matching strategy: weight multiplies"]
  weight --> out{"excluded?"}
  out -->|"kind not applicable, forbidKinds, deprecated, veto, missing capability, secret or tool, weight 0, score ≤ 0"| why[alternative with whyNot]
  out -->|no| pick["sort by score desc, key asc: top wins"]
  pick --> cost{"cost class above ceiling?"}
  cost -->|yes| appr["Approvals.Request costly_skill, needsApproval"]
  cost -->|no| done[StrategySelection]
  appr --> done
  why --> any{"any candidate left?"}
  any -->|no| gap["gap: Learner.ProposeGap + RISK note per AC"]
```

### Algorithm (`Engine.Evaluate`)

1. **Candidates.** Skills the project has enabled (`ports.Skills.ForProject`) whose `proves` contains the case kind, plus the skills the matching strategy pins for that kind.
2. **Base score** (`score.go`):
   - Each matched `applicability.signals` entry adds +1; an `ac.mentions` entry adds +2; an exact `area` entry adds +2. Every matched value is a reason such as `ac.mentions: redis`. `ac.mentions` matches whole words or phrases in the criteria texts, target, steps and expected results of the case. Other keys (`area`, `layer`, `impact.integrations`, `service.kind`) match by equality against the values the `Source` provides.
   - Maturity: approved +2, experimental +1, proposed 0. `deprecated` skills are excluded.
   - History: `passRate × 2 − flakeRate × 3` from `History.Stats`; no runs adds nothing.
   - Cost class penalty: low 0, medium 1, high 3.
   - `SelectionFacts.Signals[skillKey]` is added as extra signal strength.
3. **Strategy.** Active strategies are sorted by specificity (number of `appliesWhen` conditions, then key). The first whose `layer`, `area` and `not.area` match applies. Its weight multiplies the score; weight 0 excludes the skill (`strategy weight 0`); `forbidKinds` containing the case kind excludes every skill; `requireKinds` containing the kind adds a reason to the gap.
4. **Exclusions**, first reason wins: kind not in the applicability decision, strategy forbids the kind, deprecated, veto, missing environment capability, unresolved secret reference, missing tool in the skill image, weight 0, score ≤ 0.
5. **Vetoes.** A MEMORY `do_not` entry that names the skill key vetoes it, as does any `vetoSignals` entry of the skill that matches (`memory.do_not` values are matched against the entries). The alternative's `whyNot` is the veto key, for example `memory.do_not`, and the selection gains the reason `veto memory.do_not: k6-perf`.
6. **Pick.** The highest score wins; ties go to the lower skill key. The other viable skills are alternatives with `lower signal match` (their signal score is below the winner's) or `lower score`; excluded skills follow with their own `whyNot`.
7. **Cost.** The ceiling is the lower of `skills.costCeiling` of the project config and the strategy's `costCeiling`; with neither, `Options.DefaultCostCeiling` (medium). If the winner's cost class is above it and `Options.AllowCostly` is off, the engine requests an approval of kind `costly_skill` with the skill key as subject and sets `Result.NeedsApproval`. It does not wait for the decision. The selection keeps the skill and its last reason starts with `needsApproval`.
8. **Gap.** No viable skill: `Selection.Gap = true`, no skill, score 0. `Learner.ProposeGap` receives a `Gap` and `RiskSink.NoteRisk` adds a `RISK:` note to every criterion of the case.

## Interfaces

| Item | Purpose |
|---|---|
| `Engine.Select` | `ports.Selector`: returns the `common.StrategySelection`. |
| `Engine.Evaluate` | Same choice, returns `Result{Selection, NeedsApproval, ApprovalID}`. `common.StrategySelection` has no approval flag, so the flag travels in `Result` and in the last reason. |
| `Engine.Plan(ctx, runID, projectID, cases)` | Evaluates every case in order, saves them with `Store.SaveSelections` (`qa_strategy_selections`) and writes the bundle file `06-strategy-selection.json` (a JSON array of `StrategySelection`). |
| `Deps` | Ports used: `Skills`, `Config`, `Memory`, `Secrets`, `Approvals`, `Bundle` (Plan only). Package interfaces for what no port covers: `Store` (active strategies, selections), `Source` (per-case facts, image tools), `History` (ledger and asset statistics), `Learner` (W-026 `learn.ProposeGap`), `RiskSink`. |

The S06 stage builds `CaseInputs` (criteria texts, areas, layer, extra signals, capabilities of the chosen environment, applicable kinds). Secret references are resolved only to prove they exist; the value is dropped at once and never logged.

## Data

Reads `qa_strategies` (status `active`), MEMORY section `do_not`, `skills.costCeiling`. Writes `qa_strategy_selections` and `06-strategy-selection.json`. No migration: the table exists in `db/migrations/004_full_pipeline.sql`.

## Config keys

`skills.costCeiling low|medium|high` (existing). No new keys.

## Failure modes

| Failure | Result |
|---|---|
| Missing project id or case id | `ports.ErrInvalid` |
| A port returns an error | Returned wrapped; no partial selection is stored |
| Secret resolver returns anything but `ErrNotFound` | Returned; `ErrNotFound` marks the secret unresolved |
| Learner or RiskSink fails on a gap | Returned; the case is not stored |
| `Plan` without `Deps.Bundle` | `ports.ErrInvalid` before any work |

Repeated calls for one case request one approval each; callers call `Plan` once per run.

## Observability

The engine logs nothing itself. The reasons and alternatives of every case are in the bundle file and in `qa_strategy_selections`, which is the audit trail.

## How to run the tests

```bash
go test ./pkg/lib/strategies/... -run Select
```

Tests are named `TestSelect_AC<n>_*` for the five acceptance criteria. The 12-case fixture is `fixture_test.go`.
