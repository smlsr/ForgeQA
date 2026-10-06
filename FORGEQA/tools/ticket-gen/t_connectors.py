from common import *

TICKETS = []
A = TICKETS.append


def CN(*names):
    return [f"pkg/lib/connectors/{n}" for n in names]


A(T("C-001", "Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP", "backend", ["connectors"],
  why="Jira, Bitbucket, GitHub, GitLab and local repositories must look identical to the pipeline: the same TrackerAdapter and ScmAdapter methods, resolved per project from qa_connectors with secret refs, probeable from the console, testable with recorded HTTP and replaceable by a logging no-op for ticketless runs. Forge later supplies its own implementations behind the same interfaces.",
  what="Create `pkg/lib/connectors`: interfaces `TrackerAdapter{GetIssue(key) (RawIssue); UpsertComment(key, marker, body) (commentId); UpdateDescription(key, md); SetLabels(key, add[], remove[]); SetFields(key, map); Transition(key, name); AddAttachment(key, name, r) idempotent by name; CreateSubtask(parent, fields) idempotent by ForgeTaskId; CreateIssue(fields); ListComments(key, since); Search(jql|query); Probe()}` and `ScmAdapter{GetRepo(); ListFiles(ref, path); GetFile(ref, path); Blame(ref, path); Diff(base, head); ListPRs(); GetPR(id); UpsertPRComment(pr, marker, body); SetStatus(sha, name, state, url, desc) (check/build status); CreateBranch; PushCommit (via git lib); OpenPR(head, base, title, body); Search(q); WebhookVerify(r) (Event, error); Probe()}`; per-kind config schemas `<kind>/schema.json`; `Registry.ForProject(ctx, projectId) (tracker, scm, others)` reading qa_connectors (enabled, kind, config, secret_ref → vault.Resolve at call time, never cached in plaintext beyond the request), `Probe(id)` (auth + minimal read) storing last_probe_ok/at; `LoggingNoopTracker` (records every call as 'would write' into a sink the bundle collects) and `MockTracker/MockScm` for tests; recorded-HTTP harness (`connectors/testutil` using go-vcr cassettes under `pkg/lib/connectors/<kind>/testdata/`, secrets scrubbed) so every connector ticket ships replayable tests; shared HTTP client with timeouts, retries (429/5xx with Retry-After), rate limiter per host, OTel egress span (budget-aware), redacted logging. Connector kinds also include object_store, model_router, otel, slack, teams (config-only, probed by their owners).",
  acs=[
    ac(1, "happy", "Given qa_connectors rows for a mock tracker and mock scm on p-hos, when Registry.ForProject runs, then both adapters are returned and their secret refs are resolved through the vault fake exactly once per call (no plaintext cache across calls)."),
    ac(2, "happy", "Given a project without a tracker connector, when Registry.ForProject runs, then the tracker is a LoggingNoopTracker and a call UpsertComment(...) is recorded as {method, key, marker, bodySha} in the sink."),
    ac(3, "negative", "Given a connector config that fails its kind schema (missing baseUrl), when Registry loads it, then it is skipped with an error log and Probe returns ok=false with the validation message."),
    ac(4, "edge", "Given the shared HTTP client and a fake server returning 429 with Retry-After 1 then 200, when a call is made with a fake clock, then it retries once and succeeds; the OTel egress span carries only allowed attributes and the log has no Authorization header."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/...`, when run, then interface conformance suites (run against Mock and Noop), registry resolution, schema validation, probe storage, HTTP client retries/rate-limit and the go-vcr harness (cassette record/replay with scrubbed secrets) pass."),
  ],
  services=["pkg/lib/connectors", "pkg/lib/connectors/testutil"],
  apiContract="none (A-021 exposes CRUD/probe)",
  vendors=["go-vcr"],
  blockedBy=["P-011", "P-007", "P-005"], labels=["wave:1"], priority="Highest",
  links=[FUNC, FORGE],
))

A(T("C-002", "Jira Cloud and DC connector: issues, comments, labels, fields, transitions, poll", "backend", ["connectors"],
  why="Jira is the control plane for most projects: the pipeline reads expanded tickets from it and writes gate feedback, test steps, verdicts, fields, the exclusive label and transitions back, idempotently. Cloud and Data Center differ in auth and API version; both must work, including a polling mode for tenants that allow no inbound webhooks.",
  what="Create `pkg/lib/connectors/jira`: `jira_cloud` (REST v3, basic auth email+API token or OAuth 2.0 3LO bearer via secret ref; ADF descriptions and comments) and `jira_dc` (REST v2, PAT bearer; wiki markup) implementing TrackerAdapter: GetIssue (fields, description ADF/wiki → markdown via pkg/lib/tickets converters, customfields mapped from project config jira.fields incl. Forge Repo/Mode/Task Id/Budget and QA fields), UpsertComment by marker (search existing comments for the marker; update in place; create otherwise; body markdown → ADF/wiki), UpdateDescription (replace the `## QA Test Steps (rev N)` section or full description preserving other sections), SetLabels with exclusive-set semantics (compute remove list for qa:* labels), SetFields (custom field ids from config; unknown → warning), Transition by name (lookup available transitions; missing → warning not error), AddAttachment idempotent by filename (delete+re-add or skip when sha equal), CreateSubtask idempotent by Forge Task Id (JQL search first), CreateIssue from the template render, ListComments(since) and Search(JQL) for polling; webhook verification helper (Cloud: JWT `qsh`/HMAC per app config; DC: shared secret header); polling loops used by C-007: `status changed to <readyForQa> after -N minutes`, comments updated since watermark; `forge-qa jira setup` support functions (C-012). Rate limits: honour 429, max 5 concurrent per host. Cassettes recorded against a Jira Cloud sandbox with secrets scrubbed.",
  acs=[
    ac(1, "happy", "Given the cassette for issue HOS-42 (ADF description with template v3 headings), when GetIssue runs, then the RawIssue yields markdown that parses (A-004) into why/what/ACs identical to the fixture hos-42.md and the custom fields Forge Repo and Forge Mode are mapped."),
    ac(2, "happy", "Given a comment containing the marker exists, when UpsertComment(marker, newBody) runs, then the cassette shows a PUT to that comment id and no POST; when none exists, a POST creates it."),
    ac(3, "edge", "Given labels [area:billing, qa:risk, other] on the issue, when SetLabels(add [qa:pass], exclusiveGroup qa:) runs, then the resulting label set is [area:billing, other, qa:pass] (one PUT) and qa:risk is gone."),
    ac(4, "negative", "Given Transition('QA Plan Review') when the workflow has no such transition, when called, then a warning is logged, no error is returned, and the write plan records transition_unavailable."),
    ac(5, "edge", "Given AddAttachment('qa-test-plan-pass1.md') when an attachment with that name and identical sha exists, when called, then no upload occurs (idempotent); with a different sha, the old one is deleted and the new uploaded."),
    ac(6, "happy", "Given `go test ./pkg/lib/connectors/jira/...`, when run with cassettes, then Cloud and DC paths for every TrackerAdapter method, ADF/wiki conversions, exclusive labels, idempotency, webhook verification and the JQL poll queries pass, with no network access."),
  ],
  services=CN("jira"),
  apiContract="none", vendors=["Jira Cloud REST v3", "Jira Data Center REST v2"],
  blockedBy=["C-001", "A-004"], labels=["wave:1"], priority="Highest",
  links=[JIRA],
))

A(T("C-003", "Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks", "backend", ["connectors"],
  why="Bitbucket is the default SCM for this product's users: PR events trigger Phase C, the verdict must appear as a build status and an upserted PR comment, the repository browser reads trees and blame, and pipelines can include the QA step. Cloud (2.0 API, workspace) and Data Center (1.0 API, project key) differ and both are required.",
  what="Create `pkg/lib/connectors/bitbucket` with `bitbucket` (Cloud REST 2.0, app password or access token/OAuth via secret ref, workspace/repo slug) and `bitbucket_dc` (REST 1.0, PAT, project key) implementing ScmAdapter: ListFiles/GetFile/Blame (src endpoints; DC browse/raw/blame), Diff(base, head) (diffstat + patch), ListPRs/GetPR (with files and forge-qa comments), UpsertPRComment by marker (inline marker search; update in place), SetStatus(sha, key 'forge-qa', state SUCCESSFUL|FAILED|INPROGRESS|STOPPED (RISK → STOPPED with description), url to console run), CreateBranch/OpenPR (title, description, reviewers optional), Search (Cloud code search API; DC falls back to local clone ripgrep), WebhookVerify (`X-Hub-Signature` HMAC-SHA256 with the connector's webhook secret ref; events pullrequest:created|updated|fulfilled|rejected, repo:push, pullrequest:comment_created for `/forge-qa` commands on PRs), ticket-key extraction from branch/title/description restricted to the project's Jira key; polling for projects without webhooks (list PRs updated since watermark; list commits on open PR branches). Add `deploy/ci/bitbucket-pipelines-include.yml` (pipe definition running `forge-qa ci --pr $BITBUCKET_PR_ID` with API key variable) documented in INSTALL.md. Cassettes for Cloud and DC.",
  acs=[
    ac(1, "happy", "Given the cassette for PR #12 on the fixture repo, when GetPR runs, then title, source branch, head sha, files and an existing forge-qa comment are returned; UpsertPRComment(marker, body) updates that comment (PUT) rather than creating a second."),
    ac(2, "happy", "Given a verdict pass, fail and risk, when SetStatus is called, then the build statuses are SUCCESSFUL, FAILED and STOPPED respectively with key forge-qa and the console URL, one request each."),
    ac(3, "negative", "Given a webhook payload with an invalid X-Hub-Signature, when WebhookVerify runs, then it returns ErrBadSignature and the event is not parsed; with a valid signature, then Event{kind pr_updated, prId, headSha, branch, ticketKey HOS-7}."),
    ac(4, "edge", "Given Data Center config, when ListFiles/GetFile/Blame run, then the 1.0 endpoints are used (cassette) and results have the same shape as Cloud (conformance suite from C-001 passes for both)."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/bitbucket/...` and a shell test for the pipelines include, when run, then all methods for Cloud and DC, signature verification, key extraction (table of 12 branch/title forms) and polling watermarks pass."),
  ],
  services=CN("bitbucket") + ["deploy/ci"],
  apiContract="none", vendors=["Bitbucket Cloud API 2.0", "Bitbucket Data Center API 1.0", "Bitbucket Pipelines"],
  blockedBy=["C-001", "C-006"], labels=["wave:1"], priority="Highest",
  links=[OUTPUTS, INSTALL],
))

A(T("C-004", "GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action", "backend", ["connectors"],
  why="Teams on GitHub must get the same experience as Bitbucket users: PR-triggered runs, a check run named forge-qa, an upserted PR comment, repository browsing and a reusable Action for CI. GitHub App authentication keeps permissions scoped and avoids personal tokens in production.",
  what="Create `pkg/lib/connectors/github` implementing ScmAdapter for GitHub.com and GHES (base URL configurable): auth via GitHub App (app id + installation id + private key secret ref → installation token cached until expiry) or PAT; ListFiles/GetFile (contents API, raw for > 1 MiB), Blame (GraphQL), Diff (compare API + patch), ListPRs/GetPR (files, reviews, comments), UpsertPRComment by marker (issue comments; update in place), SetStatus → Check Run `forge-qa` (create/update with conclusion success|failure|neutral (RISK) and a summary markdown; falls back to commit status when checks permission is missing), CreateBranch/OpenPR, Search (code search API with rate-limit awareness), WebhookVerify (`X-Hub-Signature-256` HMAC; events pull_request opened|synchronize|reopened|closed, push, issue_comment for `/forge-qa` on PRs), ticket-key extraction, polling fallback. Add `deploy/ci/github-action/action.yml` (composite action running the forge-qa CLI in CI mode with inputs api-url, api-key, project, pr) with a usage example (examples/github-action-usage.yml). Cassettes recorded against a test repository.",
  acs=[
    ac(1, "happy", "Given App credentials (fixture private key) and the installation-token cassette, when the first API call is made, then an installation token is minted once and reused until 5 minutes before expiry (fake clock)."),
    ac(2, "happy", "Given a PR head sha and verdict risk, when SetStatus runs, then a check run named forge-qa is created with conclusion neutral and the summary markdown; a second call for the same sha updates the same check run id."),
    ac(3, "negative", "Given an invalid X-Hub-Signature-256, when WebhookVerify runs, then ErrBadSignature; given a valid `issue_comment` with body `/forge-qa retest` on a PR, then Event{kind command, command 'retest', prId}."),
    ac(4, "edge", "Given the checks permission is missing (403 on check-runs), when SetStatus runs, then it falls back to the commit status API with context forge-qa and logs `checks_permission_missing` once."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/github/...` and the action's shell test, when run, then all ScmAdapter methods, App auth, check runs, webhook verification, key extraction and the composite action inputs pass."),
  ],
  services=CN("github") + ["deploy/ci/github-action"],
  apiContract="none", vendors=["GitHub REST/GraphQL API", "GitHub Actions"],
  blockedBy=["C-001", "C-006"], labels=["wave:1"],
  links=[OUTPUTS, {"title": "action usage", "url": "examples/github-action-usage.yml"}],
))

A(T("C-005", "GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template", "backend", ["connectors"],
  why="GitLab users need parity too: merge-request events trigger runs, the verdict is a commit status plus an upserted MR note, the browser reads trees and blame, and a CI template lets pipelines include the QA step. Self-managed instances must work with a configurable base URL.",
  what="Create `pkg/lib/connectors/gitlab` implementing ScmAdapter for gitlab.com and self-managed: PAT or project/group access token via secret ref; ListFiles/GetFile (repository tree/files API), Blame (files/blame), Diff (compare), ListPRs/GetPR (merge requests with changes and notes), UpsertPRComment by marker (MR notes; update in place), SetStatus (commit statuses name forge-qa state success|failed|canceled (RISK) with target_url), CreateBranch/OpenPR (MR), Search (advanced search when enabled, else local clone ripgrep), WebhookVerify (`X-Gitlab-Token` constant-time compare; events merge_request open|update|merge, push, note for `/forge-qa` commands), ticket-key extraction, polling fallback. Add `deploy/ci/gitlab-ci-template.yml` (include-able job `forge-qa` running the CLI in CI mode with variables FORGE_QA_URL, FORGE_QA_API_KEY, FORGE_QA_PROJECT). Cassettes recorded against a test project.",
  acs=[
    ac(1, "happy", "Given the cassette for MR !5, when GetPR runs, then iid, source branch, head sha, changes and existing notes are returned; UpsertPRComment updates the note holding the marker."),
    ac(2, "happy", "Given verdict pass/fail/risk, when SetStatus runs, then commit statuses success/failed/canceled are set with name forge-qa and target_url to the console."),
    ac(3, "negative", "Given a wrong X-Gitlab-Token, when WebhookVerify runs, then ErrBadSignature; given a valid merge_request update event, then Event{kind pr_updated, prId, headSha, branch, ticketKey}."),
    ac(4, "edge", "Given a self-managed base URL with a path prefix, when any call is made, then URLs are built correctly (golden) and API version v4 is used."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/gitlab/...` and a lint of the CI template, when run, then all methods, verification, key extraction and template validity pass."),
  ],
  services=CN("gitlab") + ["deploy/ci"],
  apiContract="none", vendors=["GitLab REST API v4", "GitLab CI"],
  blockedBy=["C-001", "C-006"], labels=["wave:1"],
  links=[OUTPUTS],
))

A(T("C-006", "Git operations library and local_fs SCM: clone, branch, commit trailers, push", "backend", ["connectors"],
  why="Authoring commits, promotion PRs, config sync PRs and the repository cache all need git operations that are safe inside the sandbox and on the worker: shallow clones with short-lived tokens, branch creation, commits with Forge trailers, pushes limited to qa/* branches, and diffs. A local_fs SCM lets fixtures and air-gapped projects work without any hosting service.",
  what="Create `pkg/lib/git`: wrapper over the git CLI (and go-git for read paths) with `Clone(url, ref, dir, opts{depth, token via credential helper file 0600 removed after})`, `Fetch`, `Checkout`, `CreateBranch`, `Add(paths)`, `Commit(msg, trailers map)` (author 'Forge QA <forge-qa@…>', trailers `Forge-Ticket`, `Forge-QA-Pass`, `Forge-Skill`), `Push(remote, branch)` refusing branches not matching `^qa/` or `^feature/` unless opts.allowAny (never main/master), `Diff(base, head) (patch, changedPaths with rename detection)`, `HeadSha`, `Log`, `IsSelfCommit(sha)` (trailer check for the self-push guard); repository cache manager (`QA_REPO_CACHE_DIR`, per project+repo, fetch on webhook/poll, LRU by size). `pkg/lib/connectors/localfs` implementing ScmAdapter over a local path or file:// URL: ListFiles/GetFile/Blame/Diff via git; ListPRs/GetPR/UpsertPRComment/SetStatus recorded into a `.forge-qa/` folder in the repo (JSON files) so fixtures can assert them; OpenPR creates a branch + a JSON 'pr' record; WebhookVerify unsupported (poll only). Used by fixtures/qa/*, the Forge sandbox clone step and the promotion flow.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/go-service as file:// URL, when Clone(depth 1) then CreateBranch('qa/HOS-77/pass1'), Add, Commit with trailers and Push run against a bare fixture remote, then the remote has the branch with one commit whose message ends with 'Forge-Ticket: HOS-77' and 'Forge-QA-Pass: 1'."),
    ac(2, "negative", "Given Push to branch 'main', when called without allowAny, then ErrProtectedBranch and no network/git push occurs."),
    ac(3, "edge", "Given a rename tests/a_test.go → tests/b_test.go plus a modification, when Diff runs, then changedPaths lists {old, new, status R} and the modification, and the patch applies cleanly with `git apply --check`."),
    ac(4, "edge", "Given a clone with a token credential, when the operation completes, then the credential file is removed and `git config --list` inside the clone contains no token (leak test)."),
    ac(5, "happy", "Given `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...`, when run, then clone/branch/commit/push/diff/self-commit detection, protected branches, cache LRU and the local_fs ScmAdapter conformance suite pass."),
  ],
  services=["pkg/lib/git", "pkg/lib/connectors/localfs"],
  apiContract="none", configKeys=["QA_REPO_CACHE_DIR"], vendors=["git CLI", "go-git"],
  blockedBy=["C-001", "P-017"], labels=["wave:1"], priority="Highest",
  links=[PIPELINE],
))

A(T("C-007", "qa-poller: Jira/PR writes, comment commands, polling loops, schedules, SLA sweep", "backend", ["poller"],
  why="Vendor writes and time-based work belong in one process that never blocks the pipeline: it applies the S11 write plan to Jira and the PR when a run finishes or a queue decision lands, writes accepted steps and clarification comments, processes /forge-qa commands, polls trackers and repositories for tenants without webhooks, fires schedules and sweeps SLAs and expiries.",
  what="Create `cmd/qa-poller` (health :8082; Dapr subscriptions; no public HTTP): consumers — run.finished → load 11-report.json write plan → tracker.UpsertComment/SetFields/SetLabels(exclusive)/Transition + scm.SetStatus/UpsertPRComment + notifications, recording each result (ids, errors) into `qa_output_renders` metadata and an `11-report.applied.json` bundle file; retries with backoff and a dead-letter log after 5 attempts (never blocks other runs); queue.decided → label/comment update; steps.accepted → Jira write per jira.stepsTarget and jira_written_at; clarification.requested → numbered Jira comment; run.awaiting/approval.requested → comment + notification; run.kicked_back → comment already planned by S01/S02 (apply). Comment commands: on tracker webhook or poll of comments since watermark, parse `/forge-qa …` via pkg/lib/commands (A-023) and dispatch; acknowledge with a reply comment. Polling loops (per project with connector mode poll|both; interval QA_POLL_INTERVAL_SECONDS): JQL for readyForQa transitions and updated comments; SCM open PRs and head shas → reentry.Resolve; watermarks persisted in a new table `qa_poll_watermarks` (010_poller.sql). Scheduler: qa_schedules kinds regression (runs.Start regression), scout (scout.requested), inventory (inventory.requested), changelog (reports generate), sla_sweep (queue.SweepSLA), evidence_ttl (evidence.Sweeper), approvals/clarifications expiry; cron via robfig/cron with per-schedule next_run_at persistence and leader election (Postgres advisory lock) so multiple pollers do not double-fire. Metrics for lag and failures.",
  acs=[
    ac(1, "happy", "Given run.finished for a pass run with a write plan, when the poller consumes it, then the tracker fake shows one comment upsert with the marker, fields set, labels resulting in exactly one qa:pass, the transition attempted, the SCM fake shows status SUCCESSFUL and one PR comment, and 11-report.applied.json lists the ids."),
    ac(2, "negative", "Given the tracker fake fails 5 times with 500, when the poller retries, then the event is dead-lettered (log + metric), other events continue to process, and a later manual `forge-qa outputs reapply <runId>` (I-001) succeeds."),
    ac(3, "happy", "Given a poll-mode project and the tracker fake returning a comment `/forge-qa approve-plan` newer than the watermark, when the poll loop runs, then the command is dispatched (approvals fake decided) and an acknowledgement comment is posted; the watermark advances so it is not processed twice."),
    ac(4, "edge", "Given two poller instances and a schedule due now, when both tick, then exactly one fires the regression run (advisory lock) and next_run_at is advanced once."),
    ac(5, "edge", "Given a manual queue item past sla_due_at, when the sla_sweep schedule runs, then queue.sla_breached is published once and the notifier fake receives one message; a second sweep does not re-notify."),
    ac(6, "happy", "Given `go test ./cmd/qa-poller/... ./pkg/lib/poller/...`, when run, then consumers for every event type, retry/dead-letter, comment command dispatch, polling watermarks, scheduler leader election and sweeps pass with fakes."),
  ],
  services=["cmd/qa-poller", "pkg/lib/poller", "spec/sql"],
  apiContract="none public; health :8082",
  dataMigration="010_poller.sql: qa_poll_watermarks(project_id, source, watermark, updated_at); qa_dead_letters(id, event_id, type, error, payload_key, created_at)",
  idempotency="event dedupe (P-010) + write-plan idempotent upserts by marker/name",
  configKeys=["QA_POLL_INTERVAL_SECONDS", "QA_POLL_ENABLED", "QA_HEALTH_ADDR"],
  blockedBy=["C-002", "C-003", "W-021", "A-023", "A-017", "C-008"], labels=["wave:2"], priority="Highest",
  links=[OUTPUTS, BUS, JIRA],
  metrics={"metrics": [metric("forgeqa_poller_apply_total", "counter", ["target", "status"]), metric("forgeqa_poller_lag_seconds", "gauge", ["source"])], "dashboard": "forge-qa / poller", "alerts": ["dead letters > 0", "poll lag > 5m"], "sloTouched": "none"},
))

A(T("C-008", "Notifications: Slack, Teams, email, generic webhook with templates and redaction", "backend", ["connectors"],
  why="People must learn about verdicts, queue items, questions, approvals and SLA breaches where they work, without secrets or ticket bodies leaking into chat. One notifier with channel adapters, per-project event subscriptions and templates keeps every process from inventing its own messages.",
  what="Create `pkg/lib/notify`: `Notifier.Send(ctx, project, event, payload)` resolving qa_notifications rows (channel, events, target_ref → vault) and rendering `templates/notify/<event>.<channel>.tmpl` (slack Block Kit JSON, Teams Adaptive Card, email HTML+text, generic JSON webhook) with deep links to the console; events run.finished, run.kicked_back, queue.enqueued, queue.decided, queue.sla_breached, clarification.requested, approval.requested, approval.decided, strategy.proposed, scout.finished, budget_stop; adapters `slack` (incoming webhook), `teams` (incoming webhook), `email` (SMTP via secret refs; QA_SMTP_*), `webhook` (POST JSON with HMAC signature header `X-Forge-QA-Signature`); redaction of every field via pkg/util/redact and an allow-list of payload keys per template (no ticket bodies, no prompts); retries 3 with backoff; per-project rate limit (≤ 60/min); `Test(id)` sends a sample message (A-021); `Fake` for tests. Bus subscriber in qa-poller (C-007) calls Send for the listed events.",
  acs=[
    ac(1, "happy", "Given a Slack notification row subscribed to run.finished, when Send runs for a risk verdict, then the fake webhook receives Block Kit JSON containing ticketRef, overall RISK, pass N and a console link, and nothing else from the payload (allow-list asserted)."),
    ac(2, "negative", "Given a payload containing a Bearer token and an email address with REDACT_PII=true, when rendered for Teams, then the card contains 'Bearer ***' and no email (leak test)."),
    ac(3, "edge", "Given the webhook channel, when Send runs, then the request carries X-Forge-QA-Signature = HMAC-SHA256(body, secret) verifiable by the test receiver; a 500 response is retried 3 times then logged as failed (metric increments)."),
    ac(4, "edge", "Given 61 events within a minute for one project, when Send runs, then the 61st is dropped with a warn log `notify_rate_limited` and a single summary message is sent at the next window."),
    ac(5, "happy", "Given `go test ./pkg/lib/notify/...`, when run, then every channel adapter (httptest/SMTP fake), every event template golden, redaction, signature, retries and rate limit pass."),
  ],
  services=["pkg/lib/notify", "templates/notify"],
  apiContract="none (A-021 exposes CRUD/test)",
  configKeys=["QA_SLACK_WEBHOOK_REF", "QA_TEAMS_WEBHOOK_REF", "QA_SMTP_HOST", "QA_SMTP_PORT", "QA_SMTP_USER_REF", "QA_SMTP_PASS_REF"],
  vendors=["Slack incoming webhooks", "Microsoft Teams webhooks", "SMTP"],
  blockedBy=["P-011", "P-010"], labels=["wave:1"],
  links=[OUTPUTS],
))

A(T("C-009", "Jira Rovo MCP tracker connector for Forge deployments with REST fallback", "backend", ["connectors"],
  why="Inside Forge the platform already speaks to Jira through Rovo MCP with its own permissions and audit; the QA agent should use that path when mounted and fall back to REST when a capability is missing, so behaviour stays identical to standalone and F-165 comment parity holds.",
  what="Create `pkg/lib/connectors/jira_rovo`: TrackerAdapter implementation over an MCP client (`pkg/lib/mcp` minimal JSON-RPC client over stdio/HTTP with tool discovery) calling Rovo tools (get issue, add/update comment, edit issue fields/labels, transition, attachments, search) mapped one-to-one to the adapter methods; capability detection at Probe (which tools exist); for any missing tool the connector delegates to the `jira_cloud` REST connector (C-002) using the same secret ref, logging `rovo_fallback` once per method; marker-based comment upsert parity with F-165 (same marker string, update in place); config schema {mcpEndpoint, toolPrefix, fallbackConnectorId}; conformance suite from C-001 must pass against a Rovo MCP fake server shipped in testutil.",
  acs=[
    ac(1, "happy", "Given the Rovo MCP fake exposing all tools, when GetIssue/UpsertComment/SetLabels/Transition run, then the fake records the corresponding tool calls with correct arguments and no REST call happens."),
    ac(2, "edge", "Given the fake lacks the attachments tool, when AddAttachment runs, then the REST fallback is used (cassette) and `rovo_fallback` is logged once even across 3 calls."),
    ac(3, "negative", "Given the MCP endpoint is unreachable, when Probe runs, then ok=false with the connection error and the registry still returns a working adapter that uses REST for everything (degraded mode noted)."),
    ac(4, "happy", "Given the C-001 conformance suite, when run against jira_rovo with the fake, then every TrackerAdapter method passes with the same assertions as jira_cloud."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/jira_rovo/... ./pkg/lib/mcp/...`, when run, then tool mapping, capability detection, fallback and degraded mode cases pass."),
  ],
  services=CN("jira_rovo") + ["pkg/lib/mcp"],
  apiContract="none", vendors=["Atlassian Rovo MCP"],
  blockedBy=["C-002"], labels=["wave:3"], priority="Medium",
  links=[FORGE, JIRA],
))

A(T("C-010", "Repository service: tree, file, blame, PRs, code search, test-path proposals", "backend", ["connectors"],
  why="The console's repository browser and the code brief need one service that answers tree/file/blame/PR/search across every SCM kind with caching, masks secret-looking files, and can turn a small test-path change into a PR — the same rules as authoring: never outside the write scope.",
  what="Create `pkg/lib/repo`: `Service` over ScmAdapter + the git cache (C-006): `Tree(ref, path)`, `File(ref, path)` (≤ 1 MiB returned, truncated flag, binary detection, language guess by extension/shebang, masking for paths matching config repo.maskGlobs default [`**/.env*`, `**/*.pem`, `**/*.key`, `**/secrets/**`] → content replaced by '[redacted by policy]'), `Blame`, `PRs`, `PR(id)` (files + forge-qa comments + check status), `Search(q, opts)` (connector search when available else ripgrep over the cache; ≤ 200 hits with line context), `Propose(paths[{path, content}], message, ticketRef?)`: policy.Evaluate write for each path (realpath), total ≤ 2 MiB, branch `qa/propose/<ulid>`, commit with trailers, OpenPR; all reads cached 60 s per (project, repo, ref, path) with invalidation on push webhooks; multi-repo projects (`repo` param). Metrics for cache hit ratio.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/go-service via local_fs, when Tree('main','cmd') and File('main','go.mod') run, then entries and content are returned with language go; a second call within 60 s is a cache hit (adapter call count unchanged)."),
    ac(2, "negative", "Given File on '.env.example' with maskGlobs default, when called, then content is '[redacted by policy]' and masked=true; Blame on it is refused with 403 masked."),
    ac(3, "happy", "Given Propose with tests/api/new_test.go, when called, then the fake SCM shows branch qa/propose/* with a commit carrying Forge-Ticket when ticketRef is set and a PR with the message; with path src/x.go, then ErrOutsideWriteScope and no branch."),
    ac(4, "edge", "Given Search('XTRIM') on the fixture without connector search, when called, then ripgrep results with file, line, context are returned, capped at 200 with truncated=true when more exist."),
    ac(5, "happy", "Given `go test -tags integration ./pkg/lib/repo/...`, when run, then tree/file/blame/prs/search/propose/mask/cache cases pass against local_fs and an SCM fake."),
  ],
  services=["pkg/lib/repo"],
  apiContract="none (A-019 exposes)",
  blockedBy=["C-006", "P-016"], labels=["wave:1"],
  links=[SCREENS],
))

A(T("C-011", "Reports engine: ledger aggregations, monthly report, weekly changelog, CSV", "backend", ["reports"],
  why="Leaders need to see what QA costs and delivers: tokens and dollars per PR and stage, pass/fail/risk trends, time to verdict, flaky tests, and the release notes of what shipped. These reports must be generated from stored data, cached as renders and exportable, so numbers in a meeting match numbers in Jira.",
  what="Create `pkg/lib/reports`: `Ledger(project, from, to, groupBy)` aggregations over qa_work_ledger/qa_ledger_daily with totals and USD formatting; `Monthly(project, month)` → data model {runs, byOverall, kickedBackRate, meanTimeToVerdict, cost by stage/model/skill, top flaky tests (inventory flake scores), coverage trend, integrity failures, manual queue SLA stats, strategy learning outcomes, top areas by runs} rendered by `templates/reports/monthly.html.tmpl` (print CSS, no external assets, no PII) and PDF via headless Chromium in the worker image (`chromium --headless --print-to-pdf`) with cache in qa_output_renders (kind monthly_report, key project+month); `Changelog(project, week, audience)` → collect tickets that reached qa:pass (or accepted) and whose PR merged in the ISO week from qa_runs/qa_manual_queue + tracker/SCM metadata, take releaseNotes {title, description ≤ 280, impacts ≤ 3, audience, visibility} from the normalized ticket, filter audience/visibility, persist qa_changelog_entries, render markdown + HTML (`templates/reports/changelog.md.tmpl`) grouped by area; `CSV(table, filters)` streaming writer for runs/ledger/queue/library/inventory/audit using the list endpoints' filters. Schedules: changelog weekly (Monday 06:00 project tz) via C-007; monthly on the 1st.",
  acs=[
    ac(1, "happy", "Given ledger rows across three stages and two models for September, when Monthly runs, then the data model totals match the sums to the micro, the HTML golden (normalized dates) matches, and the PDF fake is invoked once and cached."),
    ac(2, "happy", "Given three tickets passed and merged in ISO week 2026-W39 with releaseNotes, one visibility silent, when Changelog(week, audience customer) runs, then two entries exist in qa_changelog_entries, the markdown lists title/description/≤3 impacts per entry grouped by area, and the silent one is excluded."),
    ac(3, "edge", "Given a ticket without a Release Notes block, when Changelog runs, then it is listed under 'Missing release notes' with its key so authors can fix it, not silently dropped."),
    ac(4, "edge", "Given CSV(table runs) for 10,000 rows, when streamed, then memory stays bounded (no full materialization; test with a counting writer) and the header matches the API list fields."),
    ac(5, "happy", "Given `go test ./pkg/lib/reports/...`, when run, then aggregation math, monthly model/golden, changelog selection/filters/persistence, CSV streaming and caching pass."),
  ],
  services=["pkg/lib/reports", "templates/reports", "images/qa-worker"],
  apiContract="none (A-020 exposes)",
  vendors=["Chromium headless (PDF)"],
  blockedBy=["W-002", "P-007"], labels=["wave:1"],
  links=[OUTPUTS],
))

A(T("C-012", "Jira setup: custom fields, transitions bootstrap and template conformance check", "backend", ["connectors"],
  why="A new Jira project needs the Forge/QA custom fields, the exclusive label conventions, workflow transition names and a template check before the pipeline can write anything; doing this by hand is error-prone and undocumented. A setup command and verifier make onboarding a Jira project a ten-minute task.",
  what="Create `pkg/lib/connectors/jira/setup.go` and CLI `forge-qa jira setup --project HOS [--apply]` (I-001 wires): discover existing custom fields by name (Forge Repo, Forge Mode, Forge Task Id, Forge Budget, QA Status, QA Pass, QA Run Id, QA Evidence, QA Task Complexity, QA Testing Complexity, QA Blast Radius) and create missing ones (Cloud: field creation API where permitted; DC: instructions when admin rights are missing), write their ids into the project config `jira.fields` revision; verify screens include the fields (report); list workflow transitions and map to config `jira.transitions` by fuzzy name match with a confirmation table; ensure labels convention documented; validate the issue description template by fetching N recent issues and running the parser + structural gate, producing a conformance report (which sections missing across issues) rendered as markdown; `--dry-run` default. Also `Verify()` used by the setup wizard (A-021) to show Jira readiness.",
  acs=[
    ac(1, "happy", "Given a Jira Cloud cassette lacking the QA fields, when `jira setup --apply` runs, then the missing fields are created (recorded POSTs), the config revision jira.fields maps every name to an id, and the report lists created vs existing."),
    ac(2, "negative", "Given DC without admin permission (403 on field creation), when setup runs, then it does not fail: the report lists the exact fields to create manually with types and the config keeps placeholders flagged `unset`."),
    ac(3, "edge", "Given workflow transitions 'Ready For QA', 'Needs Clarification', 'In Review', when mapping runs, then readyForQa and needsClarification are matched with confidence and qaPlanReview is reported unmatched with the candidate list."),
    ac(4, "happy", "Given 10 recent issues in the cassette (6 conformant, 4 missing ACs), when the conformance check runs, then the report shows 60 % conformant and lists the missing sections per key."),
    ac(5, "happy", "Given `go test ./pkg/lib/connectors/jira/... -run Setup`, when run, then discovery/creation/permission fallback/transition mapping/conformance cases pass with cassettes."),
  ],
  services=CN("jira"),
  apiContract="none (CLI + wizard use)",
  blockedBy=["C-002", "P-015"], labels=["wave:2"], priority="Medium",
  links=[JIRA],
))
