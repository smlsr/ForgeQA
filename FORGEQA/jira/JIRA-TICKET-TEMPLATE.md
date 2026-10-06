# Forge QA — Jira ticket template (v3) · required core + OPTIONAL sections

**How it is used**
1. **Author** writes the required core (Summary, Issue type, Why, What, Acceptance Criteria) and fills any OPTIONAL section they have specific instructions for — e.g. exact feature-flag behavior, a technical call-out, release-note wording. Anything the author writes is authoritative and is never overwritten.
2. **Expand (PRE-Forge QA)** — a separate step, run by a human on demand: an AI prompt with access to the repo (`jira/JIRA-EXPAND-PROMPT.md`) reads the ticket and completes the OPTIONAL sections it can justify from the code and the project defaults, marks them `(AI-expanded)`, and lists open questions. The author reviews and moves the ticket to `Ready for QA`.
3. **Forge QA** expects the expanded ticket. It does **not** infer or expand. The S01 gate requires the core; it validates OPTIONAL sections only when present (syntax, measurability, flag ACs), and reads them for planning. Missing OPTIONAL sections simply mean fewer derived assertions — not a kick-back.

**Files in this set:** `JIRA-TICKET-INPUT-TEMPLATE.md` (what authors paste into Jira and fill) → `JIRA-EXPAND-PROMPT.md` (the Expand step) → `JIRA-TICKET-EXPANDED-TEMPLATE.md` (the exact output shape Forge QA expects) · `JIRA-TICKET-EXAMPLES-BEFORE-AFTER.md` (two worked pairs). This file is the reference that explains all sections and the gate rules.

Keep headings exactly as written. Machine rules: `.forge/qa/template.yaml` (v3). Worked before/after examples: `JIRA-TICKET-EXAMPLES-BEFORE-AFTER.md`. Forge QA ignores AC lines tagged `(proposed)` or `(declined)`; accept by removing the tag, decline by changing it to `declined` in place (never delete — re-expand relies on it); AC numbers are never reused.

---

## Fields

| Field | Required | Notes |
|---|---|---|
| Summary | required | imperative, customer-readable, ≤ 80 chars — doubles as the release-note title unless Release Notes overrides it |
| Issue type | required | Story · Bug · Task · Spike |
| Forge Mode | OPTIONAL | feature · bug · refactor · test-coverage · security · docs · upgrade — defaults from issue type (Story→feature, Bug→bug, Task→refactor, Spike→plan) |
| Forge Repo | OPTIONAL | needed only when the project has several repos; else project default |
| Components | OPTIONAL | area slugs; Expand proposes from impact |
| Environment | OPTIONAL (field or section) | staging · preview · local-compose; project default otherwise |
| Forge Budget · Priority · Labels | OPTIONAL | `agent:qa` is added by the `Ready for QA` automation; `qa:*` / `area:*` are agent-owned |

---

## Description — copy from here

```markdown
## Why                                                          <!-- REQUIRED · 40–150 words -->
<!-- Who benefits, what changes for them, why now, any number you have. Say if it is customer-visible. -->

## What                                                         <!-- REQUIRED -->
<!-- What changes and where: services/modules, endpoints, screens, data, config, vendors. What is NOT in scope.
     Prose or bullets. Use the OPTIONAL sections below when you want something specific called out. -->

## Acceptance Criteria                                          <!-- REQUIRED · strict syntax -->
<!-- "- [ ] AC-n: Given <precondition>, when <action>, then <observable result with concrete data>".
     Tags: (negative) (edge) (flag off) (flag on) (nfr). A measurable non-functional is an AC with number + unit. -->
- [ ] AC-1: …
- [ ] AC-2 (negative): …
- [ ] AC-3 (nfr): p95 latency of POST /v1/… < 800 ms at 50 rps for 10 min.

## Technical Details                                            <!-- OPTIONAL · author call-outs win; Expand fills the rest -->
- Services / modules:
- API contract: <METHOD /path · additive | breaking · spec path>
- Data / schema / migration:
- Idempotency / retries / timeouts / concurrency:
- Config keys / secrets (names only):
- Vendors / integrations:
- Specific instructions for implementers or QA: <anything you want honored verbatim>

## Feature Flag & Rollout                                       <!-- OPTIONAL · REQUIRED if the change is flagged -->
- Flag name: <FLAG> · Owner:
- Default per environment: local-compose= · preview= · staging= · prod=
- Rollout plan: · Kill switch:
- Behavior when OFF:
- Cleanup ticket:
- Specific instructions: <e.g. "never enable for tenant X", "dry-run first">
<!-- ACs must include at least one (flag off) and one (flag on). -->

## Release Notes                                                <!-- OPTIONAL · harvested Fridays; Expand drafts if absent -->
- Title: <defaults to Summary>
- Description: <≤ 40 words, customer wording>
- Impact 1: · Impact 2: · Impact 3:
- Audience: customer | internal | both · Visibility: announce | silent

## User Interface                                               <!-- OPTIONAL · REQUIRED for UI changes -->
- Screens / routes: · Design link:
- States to cover: empty · loading · error · permission-denied · long content · i18n
- Accessibility: WCAG 2.2 AA (+ specifics) · Browsers / devices:
- Visual baseline: new | update · UI telemetry events:

## Logging                                                      <!-- OPTIONAL · recommended for backend services -->
- Events (name · level · when · fields):
- Required fields on every line: <project default: ts level service event tenant_id req_id duration_ms>
- Never log: · Retention / destination:

## Metrics, Monitoring & SLO                                    <!-- OPTIONAL · recommended for backend services -->
- Metrics (name · type · labels):
- Dashboard / panel: · Alerts (name → condition → severity):
- SLO / SLA touched: <availability · latency · error-budget impact · RTO/RPO>

## Analytics / Statistics Events                                <!-- OPTIONAL -->
- Event · when · attributes · consumer:

## Environment & Test Data                                      <!-- OPTIONAL · project defaults otherwise -->
- Environment: staging | preview | local-compose (+ quirks: flags on, SIP route, seeded tenant)
- Test data: <named synthetic datasets / fixtures; never production PII or recordings>

## Dependencies, Risks & Links                                  <!-- OPTIONAL -->
- Depends on: · Vendors / routes / secrets in test:
- Risks / rollback:
- Links: design · spec (openapi/*.yaml) · runbook · PRs
```

**Annotation convention.** Anything the author writes stays as-is. Expand appends its content under the same heading prefixed `(AI-expanded)` on the first line of what it added, and never edits author lines. Authors may write `<!-- do-not-expand -->` under a heading to keep it manual, or `<!-- expand: … -->` with hints for the Expand step.

---

## Gate behavior (Forge QA)

| Gate | Kick-back when |
|---|---|
| S01 | Why missing/placeholder (< 40 words) · What missing · no AC line matching the syntax · a present OPTIONAL section is malformed (e.g. Release Notes without Title/Description; Flag section without name/defaults) |
| S02 | any AC not unambiguous/observable/bounded · set lacks a negative or edge path · `(nfr)` AC without number + unit · Feature Flag section present but no `(flag off)`/`(flag on)` ACs |

OPTIONAL sections that are absent never cause a kick-back. Forge QA reads whatever is present: Logging/Metrics → observability assertions; Flag → both-state runs; UI → a11y/visual/state cases; SLO → thresholds and alert checks; Release Notes → Friday changelog.

## Author checklist
1. Could a stranger write a test from each AC without asking you anything? 2. Negative and edge ACs present? 3. Numbers have units? 4. If flagged: name, defaults, kill switch, ACs per state? 5. Anything you must have honored verbatim → put it in a "Specific instructions" line. 6. Then run **Expand** (or ask someone who can) and review what it added before `Ready for QA`.
