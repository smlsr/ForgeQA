# Jira ticket — EXPANDED template (v3.1-expanded) · the exact shape Expand must output and Forge QA expects

Pairs with `JIRA-EXPAND-PROMPT.md` v2.1.

This is the target format of `JIRA-EXPAND-PROMPT.md`. Two parts: **A. the full ticket** (fields table, then the description with every heading in this order) and **B. questions for the author**. Conventions are normative: Forge QA's parser and the Friday changelog depend on them.

## Conventions

| Convention | Rule |
|---|---|
| Author text | byte-identical to the input; never moved, edited or deleted |
| AI additions | placed **below** the author's lines under the same heading; first line `(AI-expanded — sources: <file paths and/or MEMORY sections>)`; one marker per heading |
| Not applicable | `(AI-expanded — sources: <why>) Not applicable — <one clause>.` — never leave a heading empty in the expanded form |
| Fields | inferred values marked `*(AI-expanded — <basis>)*` in the fields table; author-set fields unmarked |
| Proposed ACs | one block after the author's ACs: `(AI-expanded — proposed additional ACs, author to accept or decline; sources: …)` followed by `- [ ] AC-n (<tag>, proposed): …`, numbered after the highest AC number anywhere in the input; Forge QA ignores `(proposed)` lines |
| Declined ACs | the author rejects a proposal by changing `proposed` to `declined` on the same line; the line stays in place and its number is never reused. Forge QA ignores `(declined)` lines |
| Proposed-AC block on re-expand | append-only: existing `(proposed)`, `(declined)` and accepted (tag removed) lines stay in place unchanged; new proposals are appended after them and numbered after the highest AC number anywhere in the input |
| Annotations honored | `<!-- do-not-expand -->` → heading left exactly as input; `<!-- expand: … -->` → hint followed and left in place |
| Questions | ≤ 6, numbered, each names the blocked section and the single answer that unblocks it |
| Secrets | names only, never values |

## A. Full ticket

```markdown
| Field | Value |
|---|---|
| Summary | <author> |
| Issue type | <author> |
| Forge Mode | <feature|bug|refactor|test-coverage|security|docs|upgrade> *(AI-expanded — inferred from issue type[/keywords])* |
| Forge Repo | <author or project default> [*(AI-expanded — project default, single repo)*] |
| Components | <area slugs> *(AI-expanded — sources: paths per .forge/qa/areas.yaml)* |
| Environment | <env + quirks> *(AI-expanded — sources: …)* |

## Why
<author text unchanged>

## What
<author text unchanged>

## Acceptance Criteria
<author AC lines unchanged>

(AI-expanded — proposed additional ACs, author to accept or decline; sources: …)
- [ ] AC-n (flag off, proposed): …
- [ ] AC-n (flag on, proposed): …
- [ ] AC-n (edge, proposed): …
- [ ] AC-n (nfr, proposed): …
- [ ] AC-n (edge, declined): …   (a proposal the author rejected on an earlier run; kept in place, number not reused)

## Technical Details
<author lines, incl. "Specific instructions" and any <!-- expand: --> hint, unchanged>
(AI-expanded — sources: <paths>)
- Services / modules: <with file paths>
- API contract: <METHOD /path · additive | breaking · spec path · oasdiff result>
- Data / schema / migration: <or "none">
- Idempotency / retries / timeouts / concurrency: <from code>
- Config keys / secrets (names only): <new and existing>
- Vendors / integrations: <…>

## Feature Flag & Rollout
<author lines unchanged>
(AI-expanded — sources: <config/flag files, MEMORY environments>)
- Flag name: <…> · Owner: <…>
- Default per environment: local-compose=<on|off> · preview=<on|off> · staging=<on|off[ (dry-run)]> · prod=<on|off>
- Rollout plan: <author instruction restated as constraint, or proposal>
- Kill switch: <…>
- Behavior when OFF: <from the code path>
- Cleanup ticket: proposed <KEY> "<title>"

## Release Notes
<author lines unchanged, if any>
(AI-expanded — sources: Summary, Why)
- Title: <Summary unless author wrote one>
- Description: <≤ 40 words, customer wording>
- Impact 1: <…> · Impact 2: <…> · Impact 3: <…>   (up to 3; omit unused)
- Audience: customer | internal | both · Visibility: announce | silent

## User Interface
<author lines unchanged>
(AI-expanded — sources: …) <screens/routes · design link · states · accessibility · browsers · visual baseline · telemetry>  — or Not applicable

## Logging
<author lines unchanged>
(AI-expanded — sources: MEMORY logging defaults, <code>)
- Events: <event · level · when · fields>
- Required fields on every line: <project default>
- Never log: <…> · Retention / destination: <…>

## Metrics, Monitoring & SLO
<author lines unchanged>
(AI-expanded — sources: <metrics code>, MEMORY metric naming, MEMORY slo registry)
- Metrics: <name · type · labels (new|existing)>
- Dashboard / panel: <…> · Alerts: <name → condition → severity>
- SLO / SLA touched: <availability · latency · error-budget impact · RTO/RPO>

## Analytics / Statistics Events
<author lines unchanged>
(AI-expanded — sources: …) <event · when · attributes · consumer>  — or Not applicable

## Environment & Test Data
<author lines unchanged>
(AI-expanded — sources: MEMORY environments/build_run, compose files, dataset library)
- Environment: <…>
- Test data: <named synthetic datasets/fixtures; never production data>

## Dependencies, Risks & Links
<author lines unchanged>
(AI-expanded — sources: git log, MEMORY do_not, spec/docs paths)
- Depends on: <…> · Vendors / routes / secrets in test: <names>
- Risks / rollback: <…>
- Links: <spec · design · runbook · scenarios>
```

## B. Questions for the author

```markdown
**Questions for the author (from Expand)**
1. <Section> — <question>. <what one answer unblocks>
…
```

## Acceptance of an expanded ticket (before `Ready for QA`)
The author (or a reviewer) checks: every `(AI-expanded)` block cites a source · proposed ACs accepted (tag removed) or declined (tag changed to `declined`, line left in place — not deleted) · questions answered or the section marked `<!-- do-not-expand -->` · flag section present if flagged, with one AC per state. Then transition to `Ready for QA`.
