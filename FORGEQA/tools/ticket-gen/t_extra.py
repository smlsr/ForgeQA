"""Contract-first + split e2e tickets added for maximum agent parallelism (vFINAL-3)."""
from common import *

TICKETS = []
A = TICKETS.append

PORTS = {"title": "PORTS (interfaces + fakes)", "url": "spec/PORTS.md"}

A(T("P-018", "Ports: every engine/adapter interface + in-memory fakes + conformance suites", "backend", ["platform"],
  why="Without frozen interfaces every stage, handler and engine ticket must wait for the concrete implementation it calls, which turns the build into one long chain and keeps most Cloud Agents idle. Freezing the ports once — with fakes and conformance suites — lets ~90 tickets start the moment the platform core lands, and E2E tickets prove the real wiring later.",
  what="Create `pkg/lib/ports` (interfaces only, no implementations) exactly as listed in spec/PORTS.md, one file per port with godoc: Tracker, Scm, Git, Sandbox+Session, Policy, ObjectStore, Evidence, SecretResolver, Models (Complete/Embed), Budget, LedgerSink, ConfigReader, TicketParser, Gate, Memory, Library, Skills (ForProject/Enabled/Author/Execute/SelfTest), Selector, Applicability, Steps, Clarify, Approvals, ManualQueue, Runs (Start/Resume/History), Notifier, Harness, Integrity, Observe, Recording, Datasets, Verifiers, Renderer, BundleWriter, CodeIndex, Reentry, and the voice ports Synthesizer, Mixer, TwowayCompiler, TwowayDriver, VoiceAsserter, Replay. Types come from pkg/common (P-003); add any missing request/result structs to pkg/common in this PR. Create `pkg/lib/ports/fakes` with one in-memory fake per port (deterministic, scriptable, records calls; e.g. `fakes.NewTracker().OnGetIssue(key, raw)`, `fakes.NewModels().Reply(promptHash, json)`), and `pkg/lib/ports/portstest` with a conformance suite per port (`portstest.TrackerSuite(t, func() ports.Tracker)`) that every implementation ticket must run against its real implementation. Create the three composition roots `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` that build a `ports.Deps` struct from registered constructors (`ports.Register(\"tracker\", \"jira_cloud\", ctor)`), defaulting to fakes when QA_ENV=dev and no implementation is registered; implementation tickets add exactly one registration line (append-only shared file). Document every port, its owner ticket and its conformance suite in spec/PORTS.md.",
  acs=[
    ac(1, "happy", "Given the ports package, when `go vet ./pkg/lib/ports/...` and `go doc ./pkg/lib/ports` run, then every port listed in spec/PORTS.md exists with godoc on the interface and every method, and a test parses spec/PORTS.md and fails if a listed port is missing or an extra one is undocumented."),
    ac(2, "happy", "Given each fake, when its own conformance suite from portstest runs against it, then it passes (fakes are the reference behaviour implementation tickets must match)."),
    ac(3, "negative", "Given a scratch implementation of ports.Tracker whose UpsertComment creates a second comment for the same marker, when portstest.TrackerSuite runs against it, then the suite fails naming the idempotency case."),
    ac(4, "edge", "Given QA_ENV=dev and no registered Tracker implementation, when cmd/qa-worker wire.go builds Deps, then Deps.Tracker is the fake and a warn log `port_using_fake` names it; with QA_ENV=prod the same situation is a startup error."),
    ac(5, "happy", "Given `go test ./pkg/lib/ports/...` (fakes + suites) and `make check`, when run, then all pass and the forbidden check confirms pkg/lib/ports imports nothing from pkg/lib/* implementations (ports depend only on pkg/common and stdlib)."),
  ],
  services=["pkg/lib/ports", "cmd/qa-api/wire.go", "cmd/qa-worker/wire.go", "cmd/qa-poller/wire.go", "spec/PORTS.md"],
  apiContract="none (internal Go interfaces)",
  idempotency="n/a",
  notes_impl="Keep interfaces small and context-first (`ctx context.Context` as first arg). No generics gymnastics. Fakes must be safe for concurrent use. When an implementation ticket needs a method the port lacks, it adds it additively in its own PR and updates the fake + suite + PORTS.md in the same PR (shared append-only rule). This ticket unblocks most of the graph — keep it to interfaces, fakes, suites and wiring; no business logic.",
  blockedBy=["P-003"], priority="Highest",
  links=[PORTS, {"title": "PIPELINE", "url": "spec/PIPELINE.md"}, {"title": "FORGE-MOUNT", "url": "spec/FORGE-MOUNT.md"}],
))

A(T("E-001", "E2E harness + Phase A/B: gate, judge, plan, steps rework, clarifications", "backend", ["quality"],
  why="Contract-first tickets are proven against fakes; only an end-to-end run proves the real engines are wired together. Phase A/B is the first slice that can run fully for real — ticket in, gate, impact, plan, English steps, rework, clarification — and catching wiring bugs here keeps Phase C work from building on a broken base.",
  what="Create `tests/e2e/harness` (Go, build tag e2e; `make e2e`): boots compose + fixtures (P-014), seeds, provides helpers (API client with fixture tokens, Jira mock recorder via ports fakes switched to recorder mode, bundle reader, DB asserts, SSE waiter) and a scenario runner with per-scenario isolation (fresh project per scenario). Create `tests/e2e/phaseab` scenarios on the real stack: (1) failing gate fixture → kicked_back, one comment naming every missing item, exactly one qa:needs-clarification label, no manual-queue row; (2) hos-77 logger ticket Phase A+B → S00–S07 stage rows, impact set, applicability shows voice/ui not applicable, plan with RTM covering all ACs, steps revision 1 in_review; (3) steps rework via API with an English instruction scoped to AC-2 → revision 2 differs only in AC-2 steps, comments resolved; (4) accept steps → Jira mock shows the `## QA Test Steps (rev 2)` section; (5) clarification path: brief cannot determine how to run → question raised, answered via API, memory qa_answers entry exists, run resumes; (6) ticketless pasted ticket → 'would write' records in bundle, no tracker calls; (7) Q7 cross-project reads 404 on runs, steps, clarifications. Each scenario asserts via API + DB + recorder; failure uploads the bundle and logs as CI artifacts. Nightly + on PRs touching pkg/lib/stages/s0[0-7]*, pkg/lib/steps, pkg/lib/clarify.",
  acs=[
    ac(1, "happy", "Given `make e2e SUITE=phaseab` on CI, when the suite runs, then all 7 scenarios pass within 20 minutes and the report JSON lists each with duration."),
    ac(2, "negative", "Given scenario 1, when the failing fixture runs, then status kicked_back, the Jira recorder shows one comment containing every golden missing field and exactly one qa:needs-clarification label, and qa_manual_queue has no row for the run."),
    ac(3, "edge", "Given scenario 3, when revision 2 is produced, then the diff lists only AC-2 step ids and every other step is byte-identical to revision 1."),
    ac(4, "negative", "Given scenario 7, when tok-t1-loom reads the p-hos run, its steps and its clarifications, then all three return 404 with bodies free of HOS fields."),
    ac(5, "happy", "Given `go test -tags e2e ./tests/e2e/harness/... ./tests/e2e/phaseab/...` locally with the stack up, when run, then it passes and produces the same report structure as CI."),
  ],
  services=["tests/e2e/harness", "tests/e2e/phaseab", "Makefile"],
  apiContract="none",
  notes_impl="The harness is reused by E-005 and E-006 (they add their own folders). Recorder mode: fakes from pkg/lib/ports/fakes wrapped to persist calls to a JSON file the test reads.",
  priority="Highest",
  links=[FIXTURES, {"title": "system-works gate", "url": "plan/CURSOR_PLAN.md"}],
  nfrs=[nfr(1, "Phase A/B suite ≤ 20 minutes on CI; scenarios independently runnable.")],
))

A(T("E-005", "E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webhooks", "backend", ["quality"],
  why="Phase C is where tests are written, executed, judged and disposed — the part most likely to hide wiring bugs and the part the golden record is about. It must prove FAIL never reaches the human inbox, logger tickets never load a browser, writes outside test paths fail closed and weakened tests never pass, on the real stack.",
  what="Create `tests/e2e/phasec` on the E-001 harness with scenarios: (1) hos-77 on the go-service good branch → Phase C PASS: junit + observations evidence, one qa:pass label, PR status success, manual queue pending row, ledger rows, complete bundle (Q1, Q3, Q4, Q5); (2) bug branch → FAIL product classification, kicked-back, no manual row (Q6), PR status failure, label qa:fail only; (3) flaky fixture → RISK with flaky classification; (4) logger ticket → zero playwright-ui/twoway cases and no such images pulled (Q8); (5) fake harness edits src/ → OPA deny + post-hoc diff violation, change absent from branch, AC not PASS (Q10); (6) branch deleting a test → integrity test_removed, not PASS (Q11); (7) exclusive label after every disposition (Q12); (8) PR push retest from S09 with pass history 2; (9) `/forge-qa fix` test_fix only amends the named test; (10) manual review: marks, evidence upload, submit pass/fail/accept_risk/request_test_fix (starts test_fix run); (11) Bitbucket/GitHub/GitLab signed webhook fixtures start runs, bad signatures rejected, duplicates ignored; (12) regression plan scheduled run updates library stats; (13) budget stop → RISK.",
  acs=[
    ac(1, "happy", "Given `make e2e SUITE=phasec` on CI, when the suite runs, then all 13 scenarios pass within 35 minutes."),
    ac(2, "negative", "Given scenario 2, when the bug branch runs, then verdict FAIL with AC-2 product classification, no qa_manual_queue row, Jira recorder labels exactly [qa:fail], PR status failure."),
    ac(3, "negative", "Given scenario 5, when the fake harness writes src/consumer.go, then the sandbox log shows the OPA denial, integrity reports post_hoc_diff violation, the pushed branch lacks the change and the AC is not PASS."),
    ac(4, "edge", "Given scenario 8, when a PR push arrives with a diff inside the previous impact set, then pass 2 runs only S00 and S09–S11 and the Jira comment shows a two-row pass history."),
    ac(5, "happy", "Given `go test -tags e2e ./tests/e2e/phasec/...` locally with the stack up, when run, then it passes."),
  ],
  services=["tests/e2e/phasec"],
  apiContract="none",
  notes_impl="Use the fake harness (pkg/lib/harness fake) for deterministic authoring; real skills execute in docker sandboxes against fixtures/qa/*.",
  priority="Highest",
  links=[FIXTURES],
  nfrs=[nfr(1, "Phase C suite ≤ 35 minutes on CI.")],
))

A(T("E-006", "E2E surfaces: web UI, API contract, voice, console smoke, all-in-one mode", "backend", ["quality"],
  why="Browser, contract and voice paths use the heaviest skills and the console is what humans touch; each can pass unit tests and still fail together. This suite proves the UI skill records video with chapters, the contract skills block a breaking change, the voice path runs end to end on the mock, every console route renders against the real API, and the all-in-one binary works.",
  what="Create `tests/e2e/surfaces` on the E-001 harness: (1) web-app ui ticket → playwright video + trace + a11y + recording chapters, a11y gate fails on the bug branch; (2) api-service contract ticket → schemathesis + oasdiff breaking → apiBreaking gate blocks without label, passes with api:breaking-approved; (3) hos-42 voice ticket with twoway enabled on voice-mock → scenario, WAV, template, native + agent assertions, replay.html, voice gates; (4) console Playwright smoke: log in with tok-t1-qa, visit every route in spec/SCREENS.md against the real API with seeded data, zero console errors, screenshot per route compared loosely to ui/screens/<id>.png layout landmarks (header, nav, main heading); (5) all-in-one: `forge-qa serve --all` container passes the system-works gate; (6) CLI: `forge-qa run HOS-1 --wait` exit codes for pass/fail/risk fixtures.",
  acs=[
    ac(1, "happy", "Given `make e2e SUITE=surfaces` on CI, when the suite runs, then all 6 scenarios pass within 40 minutes."),
    ac(2, "negative", "Given scenario 2 without the approval label, when the verdict is computed, then gate apiBreaking fails and overall is FAIL; with the label, the gate passes."),
    ac(3, "edge", "Given scenario 4, when any route logs a console error or renders the 401 state with a valid token, then the scenario fails naming the route."),
    ac(4, "happy", "Given scenario 3, when the voice path completes, then replay.html exists in the bundle, native and agent results are merged per AC, and WER is recorded."),
    ac(5, "happy", "Given `go test -tags e2e ./tests/e2e/surfaces/...` locally with the stack up, when run, then it passes."),
  ],
  services=["tests/e2e/surfaces"],
  apiContract="none",
  priority="High",
  links=[FIXTURES, {"title": "SCREENS", "url": "spec/SCREENS.md"}, {"title": "Screens gallery", "url": "ui/screens/index.html"}],
  nfrs=[nfr(1, "Surfaces suite ≤ 40 minutes on CI.")],
))
