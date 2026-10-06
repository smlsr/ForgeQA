# OUTPUTS.md — every output is a rendering of the RunBundle (vFINAL-3)

## RunBundle (object prefix `qa/{tenant}/{project}/{ticket}/pass{N}/`)

| file | written by | schema |
|---|---|---|
| `bundle.json` | S11 | index: files[], sha256, bytes, run, ticket, pass, overall |
| `run.json`, `ticket.json` | S00 | run, normalized ticket |
| `01-completeness.json` `02-ac-assessment.json` | S01 S02 | stage-S01/S02 |
| `03-impact.json` `03-areas.json` `03b-code-brief.json` | S03 S03b | |
| `04-scores.json` | S04 | three ComplexityScore |
| `05-inventory.json` `05-coverage-map.json` `05-applicability.json` | S05 | |
| `06-plan.json` `06-test-steps.rev{N}.json` `06-strategy-selection.json` `06-clarifications.json` | S06 | |
| `07-authoring-ticket.json` | S07 | |
| `08-authoring.json` (+ `diff.patch`) | S08 | integrity[] included |
| `09-execution.json` | S09 | suites, tests, artifacts |
| `10-verdict.json` (= `verdict.json`) | S10 | keys: runId, projectId, ticketRef, pass, overall, perAc[], cases[], gates[], integrity[], classification, deltas, acceptedRisks[], evidenceKeys[], cost |
| `11-report.json` | S11 | what was written where (comment ids, check ids, labels, transitions) |
| `ledger.json` | all | tokens/cost/wall per stage, per model, per skill |
| `events.jsonl` | all | every stage/bus event |
| `artifacts.json` | S09 | every evidence object with kind, sha256, bytes |
| `junit/*.xml` `coverage/*` `logs/*` `traces/*` `video/*` `har/*` `k6/*` `zap/*` `observations.json` `datasets/*` `recording/{run.webm, chapters.vtt}` `voice/{in.wav,out.wav,*.json}` `rtm.json` | S09 | |

`forge-qa export <run-id> --zip` reproduces the whole view offline. `GET /v1/runs/{id}/bundle`
lists; `GET /v1/runs/{id}/bundle/{file}` streams (302 to signed URL or proxy).
Index rows in `qa_artifacts`. TTL default 90 d (`evidence.ttlDays`), project override.

## Jira living comment (screen 12)
Marker `<!-- forge:qa:{ticketRef} -->`, replaced in place (one per ticket; optional per-pass comment
when `report.commentPerPass`). Sections: header (pass N · commit · overall · duration · cost),
AC matrix (AC · status · steps rev · skills · evidence links), gates table (name · value ·
threshold · pass), scores, classification summary, pass history table, replay link, clarifications
open, "would write" notice for ticketless runs. Exclusive label `qa:pass|fail|risk|queued-manual|
needs-clarification`. Fields `QA Status, QA Pass, QA Run Id, QA Evidence, QA Task Complexity,
QA Testing Complexity, QA Blast Radius`. Written by `qa-poller` on `run.finished` and `queue.decided`.
Rendered body persisted in `qa_output_renders (kind=jira_comment)`.

## PR check + comment (screen 13)
Check/build-status named `forge-qa` on the head commit: success (pass) · failure (fail) ·
neutral/stopped (risk, awaiting). Comment upserted by marker with the same AC matrix, gates,
accepted steps revision, ledger line. Bitbucket = build status + PR comment; GitHub = check run +
comment; GitLab = commit status + MR note. `qa_output_renders (kind=pr_comment)`.

## Test steps in Jira (Phase B)
`jira.stepsTarget ∈ description_section | attachment | comment | xray | zephyr`; default
description section `## QA Test Steps (rev N)` replaced in place, with a link to the console
revision. Attachment `qa-test-plan-pass{N}.md` when `jira.planTarget=attachment` (idempotent by name).

## Manual QA outputs
Queue item → review (per-AC marks, evidence uploads under `…/manual/{reviewId}/{evidenceId}/`) →
submit → Jira label/comment update (`qa:pass|fail|risk`) via `queue.decided`.

## Reports (screen 09 / 15)
- Ledger per PR/ticket/run/stage/model/skill: `GET /v1/reports/ledger?from=&to=&groupBy=`.
- Monthly printable quality report: `GET /v1/reports/monthly?month=YYYY-MM` (HTML + PDF): runs,
  pass/fail/risk, kicked-back rate, mean time to verdict, cost, top flaky tests, coverage trend,
  strategy learning outcomes. No PII. `qa_output_renders (kind=monthly_report)`.
- Weekly changelog from `releaseNotes` blocks of tickets that reached `qa:pass` + merged in the
  window: `GET /v1/reports/changelog?week=YYYY-Www` (markdown + HTML; audience filter; ≤3 impacts).
- CSV export for every table view.

## Notifications
Slack/Teams webhook on `run.finished`, `queue.enqueued`, `clarification.requested`,
`approval.requested`, SLA breach. Templates in `templates/notify/*.md`. Never include secrets or bodies.
