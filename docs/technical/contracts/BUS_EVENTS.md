# Bus catalog (vFINAL-3)

Transport: Dapr pubsub component `qa-bus` (GCP Pub/Sub in prod, Redis Streams in compose).
Envelope: CloudEvents 1.0. Required: `specversion=1.0`, `id` (ULID), `source=forge-qa/{cmd}`,
`type`, `subject={runId|projectId|queueId}`, `time`, `datacontenttype=application/json`.
Constants live in `pkg/lib/bus/types.go`; publishing a type not in that file is a unit-test failure.
In the `data (min)` column a key ending in `?` is optional; every other key is required and `Publish` refuses an event without it.
A test keeps this table and `bus.Catalog` equal.
Consumers dedupe on `id` via `qa_bus_dedupe`. At-least-once.

`data` MUST NOT contain Bearer tokens, secret values, PAN, raw cards, prompt/completion text,
artifact bytes, or production PII. Object keys only.

## Publish

| type | publisher | when | data (min) | subscribers |
|---|---|---|---|---|
| com.forgeqa.run.started | qa-api, qa-poller, qa-cli(via api) | POST /v1/runs 202 | runId, projectId, ticketRef, pass, mode, phase, fromStage? | qa-worker |
| com.forgeqa.stage.completed | qa-worker | each stage end | runId, stage, status, costUsdMicros | qa-api (SSE fanout) |
| com.forgeqa.run.awaiting | qa-worker | run parks (clarification / plan approval / steps accept / costly skill) | runId, projectId, reason, approvalId? clarificationId? | qa-api, qa-poller (Jira comment), notifier |
| com.forgeqa.run.resumed | qa-api | answer / approval / accept resumes | runId, fromStage, actor | qa-worker |
| com.forgeqa.run.finished | qa-worker | S11 done | runId, overall, projectId, ticketRef, pass, prRef? | qa-api, qa-poller (Jira/PR write), notifier, learner |
| com.forgeqa.run.kicked_back | qa-worker | S01/S02 fail or FAIL disposition | runId, projectId, ticketRef, reason, missing[] | qa-poller, notifier |
| com.forgeqa.queue.enqueued | qa-worker | pass/risk and queue on | queueId, runId, projectId, overall, slaDueAt | qa-api, notifier |
| com.forgeqa.queue.decided | qa-api | submit / accept / reject | queueId, runId, state, overall, actor | qa-poller (Jira/PR), learner |
| com.forgeqa.queue.sla_breached | qa-poller (sla_sweep) | sla_due_at passed, state pending | queueId, runId, projectId | notifier |
| com.forgeqa.steps.revised | qa-worker / qa-api | new TestStepSet revision | stepSetId, runId, ticketRef, revision, source | qa-api, qa-poller (Jira section when accepted) |
| com.forgeqa.steps.accepted | qa-api | approver accepts | stepSetId, runId, ticketRef, revision, actor | qa-poller, qa-worker (unlock C) |
| com.forgeqa.clarification.requested | qa-worker | S03b/S06 question | clarificationId, runId, projectId, ticketRef, questionCount | qa-api, qa-poller (Jira comment), notifier |
| com.forgeqa.clarification.answered | qa-api / qa-poller | answer received | clarificationId, runId, n, actor | qa-worker (resume), memory |
| com.forgeqa.approval.requested | qa-worker / qa-api | plan / risk / costly skill / proposal / route request | approvalId, kind, runId?, projectId, subject | qa-api, notifier, qa-poller |
| com.forgeqa.approval.decided | qa-api | approve / reject | approvalId, kind, state, actor | qa-worker, learner |
| com.forgeqa.memory.proposed | qa-worker (scout / learn) | new proposed entry | projectId, entryId, section, sourceKind | qa-api |
| com.forgeqa.memory.confirmed | qa-api | human confirm / reject | projectId, entryId, status, actor | learner |
| com.forgeqa.strategy.proposed | learner | proposal created | proposalId, projectId, kind | qa-api, notifier |
| com.forgeqa.strategy.decided | qa-api | approve / reject | proposalId, projectId, status, actor | qa-worker (registry reload) |
| com.forgeqa.asset.registered | qa-worker | S08/S11 asset | assetId, projectId, skillKey, approval | qa-api |
| com.forgeqa.asset.approved | qa-api / learner | approval / auto-approval / retire | assetId, projectId, approval, actor | qa-api |
| com.forgeqa.scout.finished | qa-worker | scout report ready | scoutRunId, projectId, proposalCount | qa-api, notifier |
| com.forgeqa.scout.requested | qa-api | POST /v1/scout accepted | scoutRunId, projectId, actor, repos?, full? | qa-worker (scout on_demand) |
| com.forgeqa.intake.received | qa-api (webhooks), qa-poller | Jira/SCM event accepted | source, event, projectId, ticketRef?, prRef? | qa-api (audit) |
| com.forgeqa.regression.scheduled | qa-poller | cron fires | planId, projectId, runId | qa-worker |
| com.forgeqa.ledger.appended | qa-worker | each model/skill call | projectId, runId, kind, costUsdMicros | qa-api (live cost) |
| com.forgeqa.config.revised | qa-api | config/secret_ref/strategy change | projectId, revisionId, kind, actor | qa-worker, qa-poller (reload) |
| com.forgeqa.skill.changed | qa-api | enable/disable/pin/import/deprecate | projectId, skillKey, action | qa-worker (registry reload) |

## Do not publish
- Model prompt text or completion bodies
- Artifact bytes (only object keys)
- secret_ref values, Bearer tokens
- Cross-tenant events (subject always inside one project/tenant)
