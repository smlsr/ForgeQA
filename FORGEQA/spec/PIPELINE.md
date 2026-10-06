# PIPELINE.md — the FORGE-QA pipeline, normative (vFINAL-3)

Worker `cmd/qa-worker` runs stages in order unless `fromStage` is set. Every stage is a Go type
implementing `pipeline.Stage` in `pkg/lib/stages/<sNN>_<name>.go`:

```go
type Stage interface {
    ID() common.StageID                      // "S00" … "S11", "S03b"
    Run(ctx context.Context, rc *RunContext) (StageOutput, error)
}
type RunContext struct {                     // built once per run by pkg/lib/pipeline
    Run      *common.Run                     // qa_runs row
    Ticket   *common.Ticket                  // normalized ticket (schemas/ticket.json)
    Project  *common.ProjectConfig           // merged qa.yaml + DB config revisions
    Memory   *memory.View                    // injected MEMORY entries within token budget
    Adapters Adapters                        // Tracker, SCM, Sandbox, Evidence, Models, Skills, Observe
    Ledger   ledger.Recorder                 // tokens/cost/wall per stage
    Events   bus.Publisher                   // com.forgeqa.stage.completed etc.
    Prev     *common.Run                     // previous pass of the same ticket, if any
}
```

Every stage writes exactly one `qa_stage_results` row (`stage, status ∈ ok|fail|skipped|
kicked_back|awaiting, output JSONB validated by schemas/stage-<id>.json, cost_usd_micros,
started_at, ended_at`) and publishes `com.forgeqa.stage.completed`. Stage output JSON is also
written to the RunBundle as `NN-<name>.json` (FORGEQA/spec/OUTPUTS.md). A stage never knows which
executor (Forge activity vs standalone worker) or which adapter implementations it runs under.

## Three phases

| Phase | Stages | Trigger | Needs | Writes (Jira-linked) | Writes (ticketless) |
|---|---|---|---|---|---|
| **A · Ticket quality** | S00 S01 S02 | Jira transition `Ready for QA`, `/forge-qa gate`, console, paste, API, schedule | ticket text only | gate comment, exclusive `qa:*` label, `QA Status`, kick-back transition | bundle only; "would write" log |
| **B · Test design (pre-PR)** | S03 S03b S04 S05 S06 S07 | A passed, `/forge-qa plan`, console | repo at default branch or ref | `## QA Test Steps (rev N)` (section / attachment / comment per `jira.stepsTarget`), `area:*` labels, score fields, plan attachment, clarification comments | bundle only |
| **C · Verification** | S08 S09 S10 S11 | PR opened/pushed, `/forge-qa run`, console, Forge dispatch, schedule (regression) | ref/PR; accepted steps when `pipeline.requireAcceptedSteps` | verdict comment, fields, transitions, PR check + PR comment, manual-queue item | bundle; PR comment if PR known |

Automation is optional: Phase B emits steps of `kind: manual | automated | either`. A project
may stop at B (manual QA reads the steps), run C for the `automated` subset, or run C fully.
`phases.autoContinue: { AtoB: true, BtoC: false }` default.

## Modes and re-entry

`qa_runs.mode ∈ fresh | retest | test_fix | replan | steps_rework | regression | manual_only`.
`qa_runs.pass` increments per ticket. `qa_runs.previous_run_id` links passes.

| Re-entry | Trigger | Starts at | Rule |
|---|---|---|---|
| Developer fix | PR push webhook / poll detects new commit | S09 (S03/S05 re-run only if diff leaves previous impact set) | `mode=retest` |
| Human test-fix | Jira transition `QA Test Fix`, `/forge-qa fix "<text>"`, manual submit `request_test_fix`, console | S07 with the text as an authoring constraint; only named tests amended | `mode=test_fix` |
| Re-plan | `/forge-qa replan`, console | S03 | `mode=replan` |
| Steps rework | `POST /v1/steps/{id}/rework {instruction, scope}` | S06 only | `mode=steps_rework`, unchanged steps preserved verbatim (diff-checked) |
| Approve plan / accept risk | `/forge-qa approve-plan`, `/forge-qa accept-risk AC-2 "reason"`, console | resumes S07 / records `acceptedRisks[]` | approver role |
| Clarification answered | `/forge-qa answer 1 "make run"`, console, API | resumes the awaiting stage | answer → MEMORY entry confidence 1.0 |
| Regression | schedule / `POST /v1/regression/plans/{id}/run` | S05 (selection) → S09 | `mode=regression`, ticket_ref = plan id |

Per-ticket lock `qa_locks (project_id, ticket_ref)` TTL 2 h; a second start while locked → 409.

## Stage catalogue

### S00 Intake / lock
Reads: `RunRequest {ticketRef, trigger, mode, fromStage, ref{branch,commit,prUrl}, options{dryRun, stages[], planApproval, budgetUsdMicros}}`.
Work: resolve ticket source (`jira | pasted | api | file | pr`) → normalized `Ticket` via the ONE template parser (`pkg/lib/tickets/parse.go`, FORGEQA/spec/JIRA.md); load project config (DB revisions ⊕ `.forge/qa/*` per `configSync`); find previous passes → `pass`, `previous_run_id`, `mode`; acquire lock; create/refresh the living Jira comment marker `<!-- forge:qa:{ticketRef} -->`; insert `qa_work_queue` state `running`.
Writes: `qa_runs`, `qa_locks`, `qa_work_queue`, bundle `run.json`, `ticket.json`.
Fail: lock held → `skipped` reason `locked`; ticket not found → `fail`.

### S01 Completeness gate (deterministic first, model second)
Structural: `why` 40–150 words; `what` present ≥ 20 words; ≥ 2 AC lines matching
`^AC-\d+\s*[:.]?\s*Given .+ when .+ then .+$` (case-insensitive; `(proposed)`/`(declined)` tags
ignored); `layer` ∈ ui|backend|full_stack; ≥1 `systems[]`; `environment.name` known to project;
OPTIONAL sections may be empty (never a kick-back). Conditional: NFR required when
`forgeMode ∈ feature|upgrade` or areas ∩ `template.nfrRequiredWhenAreas`.
Semantic (`qa-planner`, rubric `skills/roles/qa/S01-completeness.md`, json_mode, schema
`CompletenessReport`): placeholder text ("TBD", copied summary, <15 words), contradictions.
No model call when structural already fails (cost 0).
Output `CompletenessReport {passed, missing[{field, kind absent|empty|malformed|placeholder, expected, found, fix}], warnings[], score}`.
Fail: comment from `templates/comments/completeness.md`, label `qa:needs-clarification`,
transition `needsClarification`, `QA Status=Needs Clarification`, run `kicked_back`,
`qa_work_queue.state=waiting-author`, NO `qa_manual_queue` row. Stop.

### S02 AC sufficiency (judge)
Per AC `qa-judge` scores 0–5: unambiguous · observable · bounded · negative/edge coverage in
set · measurable (NFR number+unit+percentile). Pass when every dimension ≥ 3 and mean ≥ 3.8
(`thresholds.acSufficiency`). Emits `rewrite` per failing AC (Given/When/Then, one observable
assertion, concrete data) and `proposedNewAcs[]` (negative/edge/nfr/security/a11y).
Output `AcAssessment {passed, perAc[{acId, scores, verdict ok|rewrite|split, rewrite, reasons[]}], proposedNewAcs[], setIssues[]}`.
Fail: comment table AC · problem · proposed rewrite in paste-ready `AC-n:` syntax
(new ACs tagged `(proposed)`), label `qa:needs-clarification`, kick-back. When
`acSufficiency.autoApplyRewrites` and trust ≥ L3 → edit description, label `qa:ac-rewritten`, continue.

### S03 Impact analysis + area tagging
Seeds (identifiers, paths, endpoints, tables) from ticket → symbol search (`pkg/lib/code`:
tree-sitter for Go/TS/JS/Python/Java; ripgrep; optional Serena/CodeGraph MCP) → impact set depth 2;
diff (PR or branch ahead of default) reverse deps; OpenAPI discovery (`openapi.{yaml,json}`,
`swagger.json`, `**/api/**/*.yaml`, `qa.yaml: openapi[]`, live `/openapi.json`) → `oasdiff`
breaking/changed operations; schema diffs (SQL/ORM/proto/GraphQL); config/infra keys; outbound
integrations (HTTP/gRPC/queue/SIP/TTS); UI routes; voice surfaces (`voice.paths`).
Area tagging: `qa_areas.rules` (path globs, symbol prefixes, OpenAPI tags, keywords) deterministic;
then `qa-planner` with confidence; < 0.6 proposed not applied.
Output `ImpactSet {files[], symbols[], services[], apiOperations[{method,path,change}], schemaEntities[], integrations[], uiRoutes[], voiceSurfaces[], configKeys[], sharedModules[]}`, `AreaTags {applied[{area,confidence,source}], proposed[]}`.
Side effects: labels `area:{slug}` added (never auto-removed); Jira components when `jira.componentsFromAreas`.

### S03b Code brief (whole repo, read-only)
`qa-researcher` worker in a read-only sandbox answers "what must a tester understand to
validate these ACs": entry points, data structures (fields + users), workflows as ordered symbol
steps + mermaid sequence, config/flags, integrations, existing tests, testing risks, how to build/
run/seed (from MEMORY or discovered). Budget `brief.maxTokens` / `brief.maxMinutes`; writes denied
and logged. Unknowns that block a step → `ClarificationRequest` (below).
Output `CodeBrief` (schemas/code-brief.json); bundle `03b-code-brief.json`; `qa_code_briefs`.

### S04 Complexity scores + blast radius (deterministic numbers, model rationale)
Three scores = Σ weight × normalized factor × 100, clamped, factors emitted:
task (files/services .2, integrations .15, data/state .15, concurrency .15, UI/voice .15,
env needs .1, novelty .1); testing (test kinds .2, env provisioning .15, data setup .15,
non-determinism .15, voice/real-time .15, observability .1, existing coverage⁻¹ .1);
blast radius (fan-in .3, shared modules .2, schema .15, integrations .15, breaking API .1,
config/flags .1). `qa-planner` writes rationale constrained to computed factors (may not
change numbers). Jira fields `QA Task Complexity`, `QA Testing Complexity`, `QA Blast Radius`.

### S05 Inventory, library reuse, regression selection
Inventory (`qa_inventory_files`, `qa_inventory_ac_map`): per-commit cache, incremental; detects
frameworks; parses tests → `{file, name, framework, kind unit|integration|e2e|api|contract|perf|
security|a11y|visual|voice|ai, tags[], areas[], acRefs[] (@ac AC-3 / [AC-3]), symbols[],
lastResults, flakeScore, durationP50}`.
Reuse engine order: **approved library** (`qa_test_assets` by areas ∩, skill, AC-text embedding
≥ 0.75 via `qa-embed`) → inventory candidates (areas ∩ tags, impacted symbols, similarity) →
`qa-planner` decision per AC: `reuse | amend{change} | new | skip{reason}`. Prefer reuse › amend › new.
Regression selection (TIA): tests touching impact set + area tests + plan pins.
Output `CoverageMap`, `RegressionSelection`, `qa_run_cases.decision`.

### S05a Applicability (runs inside S05, before S06)
`pkg/lib/applicability` produces `ApplicabilityDecision[] {kind, applicable, reason, source rule|model|human, overridable}` per test kind: unit, integration, api, contract, ui, visual, a11y, perf, security, ai, observability, voice, data, cli, custom. Rules: UI ⇐ uiRoutes>0 or layer ui; API ⇐ apiOperations>0 or openapi present; perf ⇐ measurable NFR; observability ⇐ ACs mention logs/metrics/alerts or service kind logger/collector/pipeline; **voice ⇐ voiceSurfaces>0 ∨ area label in `voice.areaLabels` ∨ ticket asks ∨ human override** — else "not applicable — no voice surfaces". Unit/integration always considered. Human override via console or `/forge-qa enable|disable <kind>`; recorded with actor.

### S06 Plan + English test steps (+ strategy/skill selection)
Inputs: ACs, CoverageMap, ImpactSet, AreaTags, CodeBrief, MEMORY, Applicability, NFRs, environment, test data.
Selection (`pkg/lib/strategies`): per case, candidates = enabled project skills whose `proves[]`
∩ needed kinds; score by matched `applicability.signals[]`, maturity, history (pass/flake/cost
from ledger), env capabilities (docker, redis, sip, browser…); vetoes: MEMORY `do_not`, cost class
> allowed, missing secrets; strategies (`qa_strategies`) adjust weights/pins. Record
`StrategySelection {caseId, skillKey, strategyKey, score, reasons[], alternatives[]}`. No fit → selection gap → `StrategyProposal` + RISK note.
`qa-planner` emits `TestPlan {cases[{id, acIds[], kind, target, preconditions[], steps[], expected[], data, environment, skillKey, priority P0–P3, decision new|reuse|amend, reuseOf, path}], regression[], environments[], data[], exitCriteria[], rtm[{acId, caseIds[]}], estimates}` and **`TestStepSet` rev 1** (`qa_test_step_sets`, `status=in_review`): ordered human-readable steps per AC with preconditions, action, expected, data, env, `kind manual|automated|either`, `provedBy[skillKey]`, `automationRef`.
Rework loop: `ReworkRequest {instruction, scope}` → S06 `mode=steps_rework` with previous rev + open comments as constraints; unchanged steps preserved verbatim; comments `resolvedByRevision`. Human edits → `source=human` revision. **Accept** (approver) → `status=accepted`, Jira write-back per `jira.stepsTarget`, Phase C unlocked.
Missing facts → `ClarificationRequest {questions[{n, text, why, blocks[]}]}` (`qa_clarifications`): console, numbered Jira comment, Slack; steps not depending on the answer still generated; `clarification.mode assume_and_flag` for unattended runs. Answers → MEMORY `qa_answers`.
Side effects: attachment `qa-test-plan-pass{N}.md` or description section per `jira.planTarget`; label `qa:plan-ready`; `QA Status=Plan Ready`; if `pipeline.planApproval` → `qa_plan_approvals.state=pending`, run `awaiting`.

### S07 Authoring ticket
Renders `TestAuthoringTicket` (inputs, outputs = exact paths under write scope, ACs = each case has a test + integrity passes + suite green, tests). Split by kind when cases > `authoring.maxCasesPerTicket` (12). Standalone / `authoring.target=jira_subtasks`: Jira sub-tasks (`Forge Mode=test-coverage`, labels, `Forge Task Id`), idempotent. Forge / `target=inline`: handed to S08 in-process.

### S08 Author tests (skill runtime + integrity)
Sandbox (`pkg/lib/sandbox`: docker | k8s-job | forge | host) with repo at ref, selected skills'
`SKILL.md` + templates + MEMORY injected, `qa-author` model, MCP tools per skill manifest.
Worker writes tests/fixtures/data/CI only under `writeScope.allow[]` ∪ skills' `outputPaths[]`;
runs the subset; emits `RESULT.json`. Then `forge-qa integrity` (no model): allowlist (realpath,
rename-safe); no deleted/skipped/renamed-to-skip tests unless `amend` with reason; assertion
density ≥ 1/12 lines and ≥ 1 per test; no snapshot `-u` unless visual + approved; anti-patterns
(`waitForTimeout>2s`, sleeps); mutation smoke on targeted prod files (10 min cap) ≥
`thresholds.mutationScore` else RISK; skill `selftest` on authored assets. OPA hook denies writes
outside scope at the tool boundary; post-hoc diff re-checks.
Commit on `qa/{ticketRef}/pass{N}` (Forge: run branch) trailers `Forge-Ticket`, `Forge-QA-Pass`;
PR opened/updated. Register assets as `qa_test_assets` candidates (`origin=run`).
Output `AuthoringResult {diffKey, filesChanged[], testsAdded[], testsAmended[], integrity[{check, passed, details}], cost}`.

### S09 Execute + capture
Execution matrix by skill `execution.runner` (`gotest | vitest | jest | pytest | junit |
playwright | schemathesis | spectral | oasdiff | pact | k6 | zap | axe | lostpixel | promptfoo |
twoway | cli | http | custom`). Captures per skill `evidenceRules` (junit, coverage on changed
lines, video/trace/HAR, k6 json, zap html, schemathesis report, observations.json, datasets used,
screen recording with WebVTT chapters, twoway artifacts). Env probe before/after each suite
(`environments[env].healthcheck`); retries ≤ `thresholds.retries` (2) in isolation; per-run USD
budget stop. Artifacts → evidence store `qa/{tenant}/{project}/{ticket}/pass{N}/…` + `qa_artifacts`.
Output `ExecutionResult {suites[{skillKey, status, durationMs, artifacts[], tests[{id, caseId, name, status, attempts[], durationMs, evidence[]}]}], envProbes[], cost}`.

### S10 Analyze → verdict
Classify each failure: `product` (deterministic assertion on product output) · `environment`
(probe failed, connection refused, missing seed) · `flaky` (passed on retry or flakeScore>0.2 and
non-deterministic) · `infra` (sandbox/tool crash, OOM) · `test_defect` (`qa-analyst` finds wrong
expectation vs AC; always RISK, never PASS).
Per AC: PASS = all mapped cases passed with evidenceRules satisfied; FAIL = any product;
RISK = only env/flaky/infra/test_defect, missing evidence, or zero executed tests.
Gates (`thresholds.yaml` ⊕ policy): coverageChangedPct 80, mutationScore 60, assertionDensity,
a11ySerious 0, spectralErrors 0, apiBreaking without `api:breaking-approved` → block,
zapHigh 0, k6 thresholds, securityHigh 0, voice `werMax 0.15` / `judgeMin 4`. Failed gate →
FAIL unless `severity: risk`. Pass diff vs previous pass (newly failing/passing, flakes,
coverage Δ, cost Δ). `qa-analyst` notes ≤ 60 words citing evidence labels.
Output `Verdict {overall pass|fail|risk|kicked_back, perAc[], perTest[], classification counts, gates[], integrity[], reports{api,a11y,perf,security,voice}, deltas, acceptedRisks[], cost}` → `qa_verdicts`.

### S11 Dispose (render, write, queue XOR kick)
Render from bundle: Jira living comment (marker replaced in place; pass N, commit, overall, AC
matrix with evidence links, gates, scores, classification, replay link, cost, pass history),
fields (`QA Status, QA Pass, QA Run Id, QA Evidence`), exclusive `qa:*` label, transitions;
PR check `forge-qa` (success / failure / neutral for RISK) + PR comment; Slack/Teams; ledger
close; lock release; `qa_output_renders` rows; `RunBundle` index.
Disposition: FAIL → `qa_work_queue.state=kicked-back`, engineering notified, **no
`qa_manual_queue` row**. PASS/RISK → `qa_manual_queue` (`state=pending`, `sla_due_at`) unless
`manualQueue.skipWhen: pass_and_no_risk`. Publish `com.forgeqa.run.finished`, `queue.enqueued`.

## Integrity hooks (around S08–S09)
1. OPA policy `policies/qa.rego` evaluated by the sandbox tool boundary on every write/exec.
2. `forge-qa integrity` pre-commit (path allowlist, test deletion/skip, density, snapshots).
3. Post-hoc diff allowlist on the resulting commit (realpath, rename-safe, symlink-safe).
All three must pass. Any failure → revert authored changes, `integrity[]` in verdict, RISK/FAIL.

## Work queue states (`qa_work_queue.state`)
`queued → running → awaiting_clarification | awaiting_plan_approval | awaiting_steps_accept
→ running → done | kicked-back | waiting-author | failed`.
