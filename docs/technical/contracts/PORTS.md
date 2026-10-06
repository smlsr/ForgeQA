# PORTS.md — interfaces every engine and adapter implements (contract-first)

Package `pkg/lib/ports` (P-018) holds **interfaces only**; `pkg/lib/ports/fakes` holds one in-memory
fake per port; `pkg/lib/ports/portstest` holds one conformance suite per port. A ticket that consumes
another area's behaviour depends on the port (and tests with the fake), never on the implementation.
The implementation ticket runs `portstest.<Port>Suite` against its real code and registers it in the
composition root (`cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go`, one line each).
Real wiring is proven by E-001 / E-005 / E-006. Types live in `pkg/common` (P-003).

All methods take `ctx context.Context` first and return `error` last. Signatures below omit both.

| port | methods | implemented by | fake behaviour | conformance suite (`portstest`) |
|---|---|---|---|---|
| Tracker | GetIssue(key) RawIssue · UpsertComment(key, marker, body) id · UpdateDescription(key, md) · SetLabels(key, add, remove) · SetFields(key, map) · Transition(key, name) · AddAttachment(key, name, r) · CreateSubtask(parent, fields) key · CreateIssue(fields) key · ListComments(key, since) · Search(query) · Probe() | C-002 jira_cloud/jira_dc, C-009 jira_rovo, C-001 LoggingNoop | in-memory issues; marker upsert idempotent; records calls | `TrackerSuite` |
| Scm | ListFiles · GetFile · Blame · Diff(base, head) · ListPRs · GetPR · UpsertPRComment(pr, marker, body) · SetStatus(sha, name, state, url, desc) · CreateBranch · OpenPR · Search · WebhookVerify(r) Event · Probe | C-003 bitbucket(_dc), C-004 github, C-005 gitlab, C-006 localfs | in-memory repo tree + PR records | `ScmSuite` |
| Git | Clone · Fetch · Checkout · CreateBranch · Add · Commit(msg, trailers) · Push · Diff · HeadSha · IsSelfCommit | C-006 | temp-dir git | `GitSuite` |
| Sandbox / Session | Start(Spec) Session · Exec · WriteFile · ReadFile · Diff · Collect · Close | P-017 docker/host, I-004 k8s-job, F-001 forge | scripted Exec results; policy hook honoured | `SandboxSuite` |
| Policy | Evaluate(input) Decision | P-016 embedded OPA, F-001 forge OPA | allow-list globs; fail closed on error | `PolicySuite` |
| ObjectStore | Put · Get · Head · Delete · List · SignedURL | P-012 s3/gcs/fs | map[key][]byte | `ObjectStoreSuite` |
| Evidence | Save(run, kind, name, r) ArtifactRef · SaveManual · Open | P-012, F-001 forge | wraps fake ObjectStore | `EvidenceSuite` |
| SecretResolver | Resolve(ref) string | P-011 vault | map of refs; registers with redactor | `SecretResolverSuite` |
| Models | Complete(req) Resp · Embed(logical, texts) | P-013 | replies by prompt hash; deterministic vectors | `ModelsSuite` |
| Budget / LedgerSink | Check(runID) · Append(entry) | P-013, W-002 | in-memory totals | `BudgetSuite` · `LedgerSinkSuite` |
| ConfigReader | Effective(projectID) (Config, Sources) | P-015 | static config from examples/.forge/qa | `ConfigReaderSuite` |
| TicketParser / Gate | Parse(source, raw) Ticket · Render(ticket) md / Structural(ticket, template) Report | A-004 / W-004 | parse fixture tickets; golden gate rules | `TicketParserSuite` · `GateSuite` |
| Memory | View(project, sections, budget) · Propose · Confirm · MarkStale · AnswerFromClarification | W-024 | in-memory entries | `MemorySuite` |
| Library | ForReuse(project, areas, skill, acText) · Register · RecordResult · Search | W-027 | in-memory assets | `LibrarySuite` |
| Skills | ForProject · Enabled(project, key) · Author(skill, case) · Execute(session, skill, params) · SelfTest | K-001 | manifest map; scripted suites | `SkillsSuite` |
| Selector | Select(case, facts) StrategySelection | W-012 | highest-signal skill | `SelectorSuite` |
| Applicability | Decide(run, impact, ticket, config) []Decision | W-011 | rule table only | `ApplicabilitySuite` |
| Steps | Generate(plan, brief) · Diff(a, b) · Validate(set) · Accept(id, actor) · AcceptedFor(ticket) | W-014 | in-memory revisions | `StepsSuite` |
| Clarify | Request(run, stage, questions) · Answer(id, n, text, actor) | W-015 | returns ErrAwaiting / memoryHit | `ClarifySuite` |
| Approvals | Request/Await(kind, subject, payload) · Decide(id, decision) | A-011 + W-023 | in-memory; handler registry | `ApprovalsSuite` |
| ManualQueue | Enqueue(run, verdict) | A-007 | refuses FAIL (Q6) | `ManualQueueSuite` |
| Runs | Start(req) Run · Resume(id, fromStage) · History(ticket) | A-002 | in-memory runs; lock + pass numbering | `RunsSuite` |
| Notifier | Send(project, event, payload) | C-008 | records messages | `NotifierSuite` |
| Harness | Run(session, task) HarnessResult | W-017 (opencode/cursor/claude-code), F-001 forge | writes scripted files + RESULT.json | `HarnessSuite` |
| Integrity | Check(workspace, diff, opts) Report | W-018 | rule-based on diff fixture | `IntegritySuite` |
| Observe | Verify(assertions) []Observation | W-030 | scripted matches | `ObserveSuite` |
| Recording | Start(kind) · Mark(label, ac, step) · Finish() | W-029 | writes tiny webm + vtt | `RecordingSuite` |
| Datasets | Generate(schema, seed) · Load(id) | W-028 | deterministic rows | `DatasetsSuite` |
| Verifiers | Load(path) · Run(session, manifest, inputs) | W-031 | scripted junit | `VerifiersSuite` |
| Renderer | Render(bundle, kind) string | W-021 | golden templates | `RendererSuite` |
| BundleWriter | PutStage · PutFile · AppendEvent · Index | W-002 | in-memory files | `BundleWriterSuite` |
| CodeIndex | Symbols(ref) · References(symbol) · Impact(seeds, depth) | W-006 | fixture graph | `CodeIndexSuite` |
| Reentry | Resolve(project, ticket, ref) RunRequest | W-022 | rule table | `ReentrySuite` |
| Synthesizer / Mixer | Synthesize(req) Clip / Build(scenario, clips) WAV | V-002 / V-003 | tone clips / stereo builder | `SynthesizerSuite` · `MixerSuite` |
| TwowayCompiler / TwowayDriver | Compile(scenario, meta, registry) / Run(session, spec) | V-004 / V-005 | golden template / voice-mock artifacts | `TwowayCompilerSuite` · `TwowayDriverSuite` |
| VoiceAsserter / Replay | Assert(result, scenario) / Render(result) | V-006 / V-007 | fixed WER / golden HTML | `VoiceAsserterSuite` · `ReplaySuite` |

## Using a port

- **Consume.** Take the interface from `pkg/lib/ports` and test with the fake from `pkg/lib/ports/fakes` (`fakes.NewTracker().OnGetIssue(key, raw)`, `fakes.NewModels().Reply(promptHash, json)`). Do not import the implementation.
- **Implement.** Run the suite from `pkg/lib/ports/portstest` against the real code (`portstest.TrackerSuite(t, func() ports.Tracker { return newReal(t) })`), then add one line to `registerPorts` in the `wire.go` of each process that links it: `r.Register(ports.KindTracker, "jira_cloud", ctor)`.
- **Select.** `QA_PORT_<KIND>` (for example `QA_PORT_TRACKER=jira_cloud`) names the registered implementation. Unset with exactly one registered uses it; unset with several is a startup error.
- **Fallback.** With `QA_ENV=dev` a port with no registered implementation is filled with its fake and a `port_using_fake` warning names it. Any other `QA_ENV`, including unset, fails startup for every port the process declares required.
- **Extend.** A method a port lacks is added additively in the implementing ticket's PR together with the fake, the suite and this table.
