# JIRA.md — tickets in, tickets out (vFINAL-3)

## Expansion is PRE-FORGE-QA
Humans (or a human-run AI prompt with repo access — `FORGEQA/jira/JIRA-EXPAND-PROMPT.md` v2.1) expand
tickets BEFORE FORGE-QA sees them. FORGE-QA never expands. It parses, gates, and writes back.
Supporting files: `FORGEQA/jira/JIRA-TICKET-TEMPLATE.md` (v3 reference), `JIRA-TICKET-INPUT-TEMPLATE.md`
(author form), `JIRA-TICKET-EXPANDED-TEMPLATE.md` (v3.1), `JIRA-TICKET-EXAMPLES-BEFORE-AFTER.md`,
`GROK-PRD-TO-JIRA-PROMPT.md` (PRD → expanded JSON), `forge-qa-jira-tickets.schema.json` (+ example).

## Template v3 (what the ONE parser reads — `pkg/lib/tickets`)
Required core: **Summary**, **Issue type**, **Why** (40–150 words), **What**, **Acceptance Criteria**
(`AC-n: Given … when … then …`, ≥ 2; kinds happy|negative|edge|flag_on|flag_off|nfr may be
annotated `[negative]`). OPTIONAL sections (present or absent, never a kick-back): Technical
Details, Feature Flag & Rollout, Release Notes (title, ≤280 char description, ≤3 impacts,
audience, visibility), User Interface, Logging, Metrics/Monitoring/SLO, Analytics, Environment &
Test Data, Dependencies/Risks/Links, Out of Scope, NFRs (`NFR-n` number+unit).
Markers: `(AI-expanded — sources: …)` on expanded sections; AC tags `(proposed)` and `(declined)`
— the gate ignores both, never deletes, never renumbers; AC numbers are never reused; re-expansion
appends to the proposed block only. Same parser for Jira description, pasted markdown, JSON
(`forge-qa-jira-tickets.schema.json` ticket object), API, local file.

## Fields (custom, created by `forge-qa jira setup` or the wizard; ids in project config)
`Forge Repo` (url), `Forge Mode` (feature|bug|refactor|docs|upgrade|plan|test-coverage),
`Forge Task Id`, `Forge Budget`, `QA Status` (Needs Clarification | Plan Ready | Steps In Review |
Steps Accepted | Running | Pass | Fail | Risk | Queued Manual | Accepted | Rejected),
`QA Pass` (int), `QA Run Id`, `QA Evidence` (url), `QA Task Complexity`, `QA Testing Complexity`,
`QA Blast Radius` (0–100). Components ← `systems[].component`.

## Labels
Exclusive: `qa:pass | qa:fail | qa:risk | qa:queued-manual | qa:needs-clarification`.
Additive: `area:{slug}`, `layer:ui|backend|full_stack`, `qa:plan-ready`, `qa:ac-rewritten`,
`api:breaking-approved`, `temp:{tempId}`, `forge-qa-expanded`.

## Transitions (names in project config; defaults)
`readyForQa` (trigger A), `needsClarification` (kick-back), `qaPlanReview`, `qaTestFix`,
`qaPassed`, `qaFailed`, `qaRisk` (default: stay + assign reporter). Unknown transition name →
warning, not failure.

## Comment commands (`/forge-qa …`, parsed by qa-poller on comment webhooks/polls; author must be a project member)
`gate` · `plan` · `run [--from S09]` · `retest` · `fix "<text>"` · `replan` · `approve-plan` ·
`accept-risk AC-n "reason"` · `steps comment <stepId> "…"` · `steps rework "<instruction>"` ·
`steps accept` · `answer <n> "<text>"` · `enable|disable <testKind>` · `strategy propose "…"` ·
`status`. Every command is acknowledged with a reply comment and audited.

## Connectors
`jira_cloud` (REST v3 + webhooks; API token or OAuth 2.0 3LO), `jira_dc` (REST v2, PAT),
`jira_rovo_mcp` (optional, Forge deployments), `mock` (tests). Poll mode when no inbound is
possible: JQL `project = X AND status changed to "Ready for QA" after -N minutes`, comment
polling by `updated`. All writes idempotent by marker/name; rate-limit aware (429 → backoff).
Ticketless runs use the `LoggingNoopTracker`: every write is recorded in the bundle as "would write".
