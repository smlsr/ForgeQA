from common import *

TICKETS = []
A = TICKETS.append
VOICE_ENV = {"name": "local-compose", "testData": "fixtures/qa/voice-mock (fake twoway binary + disk bucket) and e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts."}


def V(pkg):
    return [f"pkg/lib/voice/{pkg}"]


A(T("V-001", "Voice scenario schema and writer: multi-language turns, expectations, routes", "backend", ["voice"],
  why="Voice-to-voice validation starts from a scenario: who says what, in which language, with which pauses, DTMF and overlaps, and what must be true afterwards in the transcript, stats, QA and score artifacts. The writer must produce scenarios from ACs and steps that compile cleanly and pick a route whose features match, or say why it cannot.",
  what="Create `pkg/lib/voice/scenario`: Go types + `spec/schemas/voice-scenario.json` per VOICE-TWOWAY.md (turns[{party caller|agent, lang, text, ssml?, voice?, startMs?, gapMs, dtmf?, overlap?}], expectations[{source, location, op, expected, acId, tolerance?}], agentAssertions[{kind wer|chrf|judge|timing|trend, target, threshold}], audio{sampleRate 8000, channels{caller L, agent R}, codec pcmu|pcm16, leadInMs, hangupOffsetMs}); `Validate` (party alternation warnings, language codes BCP-47, DTMF digits, overlap requires startMs, expectation ops per source vocabulary); `Writer.Write(ctx, ticket, steps for voice cases, brief, memory voice section, routes) []VoiceScenario` using qa-voice-writer (prompt `skills/roles/qa/S06-voice-scenario.md`, schema) — one scenario per voice case, turns derived from the English steps, languages from the ticket (e.g. ES caller ↔ EN agent), expectations from expected results mapped to artifact sources (TRANSCRIPT text contains alternates for ASR robustness, STATS counts, QA features, SCORE thresholds), route selected by required features/languages from the catalog (V-005) with `routeReason`; when no route fits → scenario status `needs_route` with a generated route request payload; persist qa_voice_scenarios (status draft). Golden-eval suite (W-032) for the writer.",
  acs=[
    ac(1, "happy", "Given the hos-42 voice ticket (ES caller refund, EN agent, translation) and its steps, when Writer runs with the mock model, then one scenario per voice case exists with alternating caller/agent turns in es/en, expectations referencing TRANSCRIPT/STATS/SCORE with acIds, route 12345-deepl with routeReason mentioning translation+es, and it validates against the schema."),
    ac(2, "negative", "Given a scenario with an overlap turn lacking startMs or a DTMF string containing 'X', when Validate runs, then errors name the turn index and field."),
    ac(3, "edge", "Given a ticket requiring feature empathy_scoring that no route offers, when Writer runs, then the scenario is status needs_route with routeRequest {features, languages} and no compile is attempted."),
    ac(4, "edge", "Given an expected result 'agent says the refund amount 49.99', when the writer maps it, then the TRANSCRIPT expectation uses ContainsAnyI with alternates ('49.99|forty-nine ninety-nine|49,99') rather than equality (asserted by the lint in V-004 and the writer test)."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/scenario/...` and the voice-writer eval suite, when run, then schema/validate/writer/route selection/needs_route cases pass and the eval meets its threshold."),
  ],
  services=V("scenario") + ["skills/roles/qa", "spec/schemas"],
  apiContract="none (A-018 exposes)", environment=VOICE_ENV,
  blockedBy=["W-014", "P-013"], labels=["wave:2"],
  links=[VOICE, {"title": "scenario example", "url": "examples/.forge/qa/voice/scenarios/translation-refund-es-en.json"}],
))

A(T("V-002", "TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection", "backend", ["voice"],
  why="Scenario turns become speech through a TTS vendor chosen per project and per language; the adapters must share one interface, select voices per language and party, cache synthesized clips by content hash to control cost, and never leak vendor keys — with a mock that generates deterministic tones so the pipeline runs in CI without vendor spend.",
  what="Create `pkg/lib/voice/tts`: interface `Synthesizer.Synthesize(ctx, req{Text, SSML?, Lang, Voice?, Party}) (Clip{PCM16 mono 16 kHz or vendor rate, SampleRate, DurationMs, Vendor, Voice}, error)`; adapters `google` (Text-to-Speech v1, LINEAR16, voice by lang with defaults per party e.g. es-ES-Neural2-A caller / en-US-Neural2-D agent), `deepgram` (Aura), `azure` (Speech SDK REST, SSML), `mock` (deterministic DTMF-free tone sequence + optional espeak-ng when present, duration ∝ text length) — credentials via vault refs (QA_TTS_*_REF); voice catalog `voices.yaml` (lang → {caller, agent} defaults, overridable in voice config); cache in the object store keyed by sha256(vendor|voice|lang|text|ssml) under `qa/{tenant}/{project}/voice/tts-cache/`; resampling to 8 kHz via `pkg/lib/voice/audio.Resample` (soxr-quality windowed sinc in Go or ffmpeg fallback); retries on 429/5xx; ledger entries kind tts with characters and cost from `voices.yaml` pricing; prohibited: logging text at info (debug only, redacted).",
  acs=[
    ac(1, "happy", "Given the mock synthesizer, when Synthesize({Text:'hola, quiero un reembolso', Lang:'es-ES', Party:caller}) runs twice, then the second call is a cache hit (store recorded one Put) and both clips have identical bytes and DurationMs > 0."),
    ac(2, "happy", "Given the google adapter against an httptest fake returning LINEAR16 at 24 kHz, when Synthesize runs, then the clip is resampled to 8 kHz mono with duration preserved within 1 % and the ledger has a tts entry with character count."),
    ac(3, "negative", "Given the vendor returns 429 twice then 200, when Synthesize runs with a fake clock, then it retries with backoff and succeeds; after 4 consecutive 429 it fails ErrRateLimited."),
    ac(4, "edge", "Given lang 'fr-CA' with no entry in voices.yaml, when a voice is selected, then it falls back to the 'fr' default and records `voice_fallback` in the clip metadata."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/tts/...`, when run, then adapters (with fakes), cache, resample accuracy, voice selection, retries and leak test (no text or key in logs) pass."),
  ],
  services=V("tts") + V("audio"),
  apiContract="none", environment=VOICE_ENV,
  configKeys=["QA_TTS_GOOGLE_CREDS_REF", "QA_TTS_DEEPGRAM_KEY_REF", "QA_TTS_AZURE_KEY_REF"],
  vendors=["Google Cloud Text-to-Speech", "Deepgram Aura", "Azure Speech"],
  blockedBy=["P-011", "P-012", "P-013"], labels=["wave:2"],
  links=[VOICE],
))

A(T("V-003", "WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in", "backend", ["voice"],
  why="twoway plays one WAV where each channel is a party; timing, packet alignment, codec round-trip, DTMF tones and the lead-in for call setup and the route greeting decide whether the call behaves like a real conversation. Getting the WAV wrong makes every downstream assertion meaningless.",
  what="Create `pkg/lib/voice/mixer`: `Build(ctx, scenario, clips map[turnIdx]Clip) (WAV{Bytes, DurationMs, Packets, ChannelMap}, Timeline[]{turnIdx, party, startMs, endMs, dtmf})`: stereo 16-bit PCM 8 kHz; party→channel from scenario.audio.channels (default caller=L, agent=R — the mapping is a project setting recorded in MEMORY voice once confirmed); turns placed sequentially with gapMs (default 600 ms), explicit startMs, and overlaps when `overlap:true` (mixed additively with clipping guard); turn starts aligned to 20 ms packet boundaries (160 samples); lead-in silence of `leadInMs` (default from route greetingLeadInMs or 3000) before the first caller turn; μ-law encode→decode round trip when codec pcmu to match telephony quality; inband DTMF per turn `dtmf` digits generated as dual-tone 100 ms on / 100 ms off at −6 dBFS on that party's channel (RFC 2833 mode configurable later — flag only); optional hangupOffsetMs trailing silence; loudness normalization to −20 dBFS RMS per channel; computes `audioLength` (seconds) and `audioPackets` (ceil(samples/160)) for the template; writes `test_files/<name>.wav` naming and stores via evidence. Also `Analyze(wav)` (channel RMS, silence map, detected DTMF via Goertzel) used by tests and the studio.",
  acs=[
    ac(1, "happy", "Given a 4-turn ES/EN scenario with clips from the mock TTS, when Build runs, then the WAV is 2-channel 16-bit 8000 Hz, caller turns have energy only on L and agent turns only on R (Analyze RMS), each turn start is a multiple of 20 ms, and audioPackets = ceil(totalSamples/160)."),
    ac(2, "happy", "Given a turn with dtmf '12#', when Build runs, then Analyze detects the digits 1,2,# in order on the caller channel within that turn's window and nowhere else."),
    ac(3, "edge", "Given codec pcmu, when Build runs, then samples pass through μ-law encode/decode (verified by quantization signature) and the timeline is unchanged; with pcm16, no quantization."),
    ac(4, "edge", "Given leadInMs 3000 and an overlap turn at startMs 12000, when Build runs, then the first caller sample occurs at ≥ 3000 ms and the overlap region contains energy on both channels without clipping (peak < 0 dBFS)."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/mixer/...`, when run, then channel mapping, alignment, DTMF generation/detection, μ-law, lead-in, overlap, normalization and golden WAV header tests pass."),
  ],
  services=V("mixer"),
  apiContract="none", environment=VOICE_ENV,
  blockedBy=["V-002"], labels=["wave:2"],
  links=[VOICE, {"title": "twoway SCRIPTING", "url": "e2e-spec/SCRIPTING.md"}],
))

A(T("V-004", "twoway template compiler and linter with the extensible artifact registry", "backend", ["voice"],
  why="twoway evaluates a JSON template with a fixed DSL over the TRANSCRIPT, STATS, QA and SCORE artifacts; expectations written by the agent must compile into valid tests, obey the DSL's limits (no numeric !=, valueType rules, iteration semantics) and be robust to ASR variance. New ADDI outputs must be addable as registry entries without code changes.",
  what="Create `pkg/lib/voice/twoway/compile`: `Compile(scenario, wav meta, registry) (Template, LintReport)` producing `{name, description, audioFilename, audioLength, audioPackets, tests[{name, source, location, valueType, operation, expected}], forge{scenarioId, runId, acMap}}` mirroring `e2e-spec/template.go`; location syntax support (dot paths, `[i]`, `[]` iterate any-match/none-may-match, map keys `sessions[<call-id>]`, `{APP.TransactionID|ServerCID|ClientCID}` substitution); operation vocabulary per valueType (ISNULL/NOTNULL; numeric = < > <= >= Range(\"min,max\"); string = != Contains NotContains ContainsI NotContainsI ContainsAnyI(\"a|b|c\") RegexMatch; bool =); linter rules (errors): unique test names, valueType required except ISNULL/NOTNULL, **no numeric !=** (rewrite hint to Range or two tests), STATS/QA/SCORE required objects → route must enable qa_scoring/translation_scoring (warn when unknown), locations must exist in the registry's `wellKnownPaths` or match a sample artifact (warn otherwise), ASR-sensitive TRANSCRIPT text with `=` → error suggesting ContainsAnyI with alternates, numbers with punctuation asserted as contiguous strings; registry (`qa_voice_artifact_sources`, seeded TRANSCRIPT/STATS/QA/SCORE from VOICE-TWOWAY.md with field maps and well-known paths; adding a row e.g. `<tid>_empathy.json` makes source EMPATHY compilable immediately); `unexpressible` expectations (no source can carry them) produce a report entry and an 'add output to E2E' request text. `Decompile(template)` for importing existing templates from e2e-spec/examples.",
  acs=[
    ac(1, "happy", "Given the translation-refund scenario, when Compile runs, then the template matches examples/twoway/translation-refund-es-en.compiled.json (golden, ignoring run ids), audioLength/audioPackets equal the mixer's values, and every test has a unique name and a valueType where required."),
    ac(2, "negative", "Given an expectation {source STATS, location 'legs', valueType int, operation '!=', expected '3'}, when linted, then error no_numeric_not_equal with the hint; given a TRANSCRIPT text expectation with operation '=', then error asr_equality."),
    ac(3, "edge", "Given a new registry row {source EMPATHY, objectSuffix _empathy.json, wellKnownPaths ['analysis.empathy.score']}, when a scenario expects analysis.empathy.score ≥ 4, then Compile emits a test with source EMPATHY without any code change (table-driven test adds the row at runtime)."),
    ac(4, "edge", "Given an expectation 'agent whispers' that maps to no registered source, when Compile runs, then the report lists it as unexpressible with a generated 'add output to E2E' request and the template excludes it."),
    ac(5, "happy", "Given every template under e2e-spec/examples/templates, when Decompile then Compile round-trips, then the output is semantically equal (tests set equality) and passes lint; `go test ./pkg/lib/voice/twoway/compile/...` passes."),
  ],
  services=["pkg/lib/voice/twoway/compile"],
  apiContract="none", environment=VOICE_ENV,
  blockedBy=["V-003"], labels=["wave:2"],
  links=[VOICE, {"title": "template.go", "url": "e2e-spec/template.go"}, {"title": "compiled example", "url": "examples/twoway/translation-refund-es-en.compiled.json"}],
))

A(T("V-005", "twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion", "backend", ["voice"],
  why="Running a voice case means invoking the ADDI twoway CLI with the right route, WAV and template, on a free port with a unique output prefix, waiting for the bucket artifacts, and reading back JUnit, stdout ids and the four (or more) artifact objects. The route catalog decides which behaviour is under test and whether a call costs vendor money.",
  what="Create `pkg/lib/voice/twoway/driver` and route catalog (`qa_voice_routes`, seeded from examples/.forge/qa/voice.yaml routes[] with features, languages, vendors, requiredSecrets, enabledIn, costClass, greetingLeadInMs): `Select(features, languages, env)` → route or ErrNoRoute (→ route request); `Run(ctx, session, RunSpec{route, wavKey, templateKey, bucket, listenBind, portRange, outPrefix, timeout 480 s})`: copies WAV + template into the sandbox (image skill-voice with the twoway binary at QA_TWOWAY_BIN or the fixture voice-mock), picks a free port from voice.portRange, executes `gotestsum --junitfile <dir>/e2e-report-<name>.xml --raw-command -- ./twoway -gotest -listen <bind>:<port> -out output_<name> -dest <route.dest> -wav <path> -bucket <bucket> -template <name>.json` with cwd AutomatedSIP/twoway (or the mock), captures stdout (parses TransactionID, ServerCID, ClientCID), waits for completion, downloads the artifacts from the bucket (`-bucket disk` → local dir; GCS name → ADC/objstore) for every registered source (`<tid><objectSuffix>`), stores everything as evidence (in.wav, out recording, junit, artifacts, stdout), parses JUnit into native results (`Have:`/`Expected:` extracted), returns TwowayRunResult {ids, nativeResults[], artifacts{source→key}, missing[], classificationHint}; missing required artifact / no callback / SIP failure → hint environment; parallel calls use distinct ports and prefixes; cost class high requires `--allow-costly` or approval (W-023 costly_skill). Staging vs local: `route.enabledIn` and environment decide; X-ADDI-Tenant header passthrough when the route says so.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/voice-mock as QA_TWOWAY_BIN with bucket disk and the compiled translation-refund template + WAV, when Run executes, then junit exists with native results parsed, stdout ids are captured, TRANSCRIPT/STATS/QA/SCORE artifacts are stored as evidence, and the result has no missing sources."),
    ac(2, "negative", "Given the mock configured to omit `_score.json`, when Run finishes, then missing=[SCORE], classificationHint=environment with the hint 'route must enable qa_scoring/translation_scoring', and no native result is marked passed for SCORE tests."),
    ac(3, "edge", "Given two runs started concurrently, when both execute, then they use different -listen ports and -out prefixes (asserted from the recorded argv) and their artifacts do not collide."),
    ac(4, "edge", "Given a route with costClass high and QA_ALLOW_COSTLY_SKILLS=false without an approval, when Run is requested, then it returns ErrApprovalRequired and the approvals fake received kind costly_skill; with approval recorded, it proceeds."),
    ac(5, "negative", "Given the required features {translation, es} and a catalog lacking any es-capable route, when Select runs, then ErrNoRoute with a rendered route request (dest suggestion, features, languages)."),
    ac(6, "happy", "Given `go test -tags integration ./pkg/lib/voice/twoway/driver/...`, when run, then catalog seeding/select, invocation argv golden, port allocation, artifact download, junit parsing, missing-source hints and costly gating pass."),
  ],
  services=["pkg/lib/voice/twoway/driver", "images/skill-voice"],
  apiContract="none", environment=VOICE_ENV,
  configKeys=["QA_TWOWAY_BIN", "QA_TWOWAY_BUCKET", "QA_ALLOW_COSTLY_SKILLS"],
  vendors=["ADDI twoway", "gotestsum", "GCS (bucket mode)"],
  blockedBy=["V-004", "P-017", "K-013"], labels=["wave:2"],
  links=[VOICE, {"title": "RUNNING", "url": "e2e-spec/RUNNING.md"}, {"title": "SUITE", "url": "e2e-spec/SUITE.md"}],
))

A(T("V-006", "Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result", "backend", ["voice"],
  why="twoway's native tests prove structure; quality needs agent-side measures on the same artifacts — word error rate against the scripted text, translation adequacy via chrF or a judge, turn timing, and trends across passes — merged into one result with per-AC mapping so S10 can gate on werMax and judgeMin and classify correctly.",
  what="Create `pkg/lib/voice/assert`: normalize artifacts (party from `participant`/`is_agent`, relMs from timestamps vs answer time) into Observations; assertions from scenario.agentAssertions: `wer` (Levenshtein over normalized tokens between scripted caller/agent text and TRANSCRIPT text per turn and overall; threshold voice.werMax 0.15), `chrf` (character n-gram F-score for translated text vs expected translation), `judge` (qa-judge rubric 1–5 on translation adequacy/intent preservation with the transcript pairs; threshold voice.judgeMin 4; cost-capped), `timing` (tts_ttfa_ms, e2e_latency_ms, dead_air_time from STATS/QA against thresholds), `trend` (compare to the last N passes of the same scenario: WER drift > 0.05 or latency p95 drift > 20 % → RISK note); merge with native results into `VoiceRunResult {scenarioId, route, ids, native[], agent[], perAc[{acId, status, evidence[]}], gates[], classification}`; classification: artifacts present + assertion failed → product; missing artifacts/no callback → environment; feeds S10 gates voice.werMax/judgeMin and the verdict's voiceReport.",
  acs=[
    ac(1, "happy", "Given the sample TRANSCRIPT (e2e-spec/examples/artifacts/sample_transcript.json) and a scenario whose scripted text matches it, when wer runs, then WER ≤ 0.05 per turn and overall; introducing two substituted words in the script raises the turn WER accordingly (exact expected value asserted)."),
    ac(2, "happy", "Given the mock judge returning 5 for adequate pairs and 2 for a mistranslation fixture, when judge runs with judgeMin 4, then the first passes and the second fails with the rubric reasoning attached."),
    ac(3, "edge", "Given STATS with tts_ttfa_ms 900 and a timing assertion ≤ 700 ms, when evaluated, then it fails with observed 900; given e2e_latency_ms within threshold, it passes."),
    ac(4, "edge", "Given three prior passes with WER 0.04/0.05/0.04 and a current 0.12, when trend runs, then a RISK note `wer_drift` is produced with the values; within drift limits, no note."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/assert/...`, when run, then normalization, WER/chrF exactness, judge (mock), timing, trend, merge and classification cases pass."),
  ],
  services=V("assert"),
  apiContract="none", environment=VOICE_ENV,
  blockedBy=["V-005", "P-013"], labels=["wave:2"],
  links=[VOICE],
))

A(T("V-007", "Voice replay: two-column transcript HTML, timeline, audio, twoway-native results", "backend", ["voice"],
  why="Reviewers must be able to listen to the call and read what each side said, what was translated, what twoway asserted natively and what the agent measured — in one page attached as evidence and embedded in the console. Without replay a voice RISK is unexplainable to a human.",
  what="Create `pkg/lib/voice/replay`: `Render(result VoiceRunResult, artifacts, wavIn, wavOut) HTML` (Go template `templates/voice/replay.html.tmpl`, self-contained CSS, strict CSP, no external assets): header (scenario, route, ids, verdict per AC), audio player for input WAV and the twoway `-out` recording with channel toggles, a timeline (turns with party, language, start/end, DTMF markers, overlaps) synced to the player, a two-column transcript (caller | agent) showing scripted text, ASR text, translated text with per-turn WER and quality flags, a 'twoway native' column with each template test (name, location, op, expected, Have:) and status, an agent assertions table, STATS/QA/SCORE summaries (latencies, dead air, scores with rationale), and links to the raw artifacts; JSON `replay.json` alongside for the console's React viewer; stored via evidence `voice/replay.html`; GET /v1/voice/scenarios/{id}/replay (A-018) serves the latest. Also a compact markdown summary for the Jira comment (`templates/voice/summary.md.tmpl`).",
  acs=[
    ac(1, "happy", "Given a VoiceRunResult from the voice-mock run, when Render runs, then the HTML contains the two-column transcript with every turn, per-turn WER, the native results table with Have/Expected, the agent assertions table, and both audio elements referencing signed artifact URLs; it passes an HTML validator and has no inline script without nonce."),
    ac(2, "edge", "Given a scenario with an overlap and a DTMF turn, when rendered, then the timeline shows the overlap region and DTMF markers with correct timestamps (golden JSON of replay.json)."),
    ac(3, "negative", "Given missing SCORE artifact, when rendered, then the SCORE panel shows 'not produced — enable qa_scoring on route <dest>' rather than an empty table, and the classification banner says environment."),
    ac(4, "happy", "Given the markdown summary template, when rendered for a passing and a failing run, then the goldens match and the failing one lists the failed assertions with acIds."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/replay/...`, when run, then HTML golden (normalized), replay.json golden, CSP header, missing-artifact rendering and markdown summary tests pass."),
  ],
  services=V("replay") + ["templates/voice"],
  apiContract="none (A-018 serves)", environment=VOICE_ENV,
  blockedBy=["V-006"], labels=["wave:2"],
  links=[VOICE, OUTPUTS],
))

A(T("V-008", "twoway-voice-e2e skill and S06/S08/S09/S10 stage integration", "backend", ["voice"],
  why="Voice becomes a skill like any other: applicable only when the engine says so, selected by strategy, authored by compiling scenarios into WAV and template, executed through the driver, judged by the assertion engine and gated by S10. The fixture voice-mock must let the whole path run in CI without SIP, TTS spend or a real ADDI server.",
  what="Create `skills/twoway-voice-e2e` (manifest: proves [voice], runner twoway, image skill-voice, costClass high, requires env capability sip (or `voice-mock` for fixtures), requires.secrets from route, outputPaths for promotion (`AutomatedSIP/twoway/**.json`, `test_files/**.wav`, `CICD_Testing/**`, `e2e/SUITE.md`), evidenceRules required [junit, transcript, stats], optional [qa, score, recording, replay], mcpTools none, memorySections [voice, environments]; SKILL.md: when voice applies, writing scenarios from steps, ASR-robust expectations, route selection, DTMF/overlap usage, cost awareness, never editing XServer/**, anti-patterns) and wire the stages: S06 — for voice cases call V-001 Writer and attach scenarios to cases (`voiceScenarioId`); S08 — 'authoring' for voice = TTS (V-002) + mixer (V-003) + compile (V-004) with lint errors failing integrity; assets registered (template + WAV) as library candidates; S09 — driver Run (V-005) per scenario then assert (V-006) and replay (V-007), suite results mapped to TestResults per AC; S10 — gates voice.werMax/judgeMin, classification from the driver hint; fixture: fixtures/qa/voice-mock exposes env capability voice-mock and a `voice.yaml` with a mock route `12345-deepl` enabled locally; the hos-42 fixture ticket runs end to end. Applicability guard: with the skill disabled or voice not applicable nothing here executes (Q8).",
  acs=[
    ac(1, "happy", "Given the hos-42 fixture ticket, twoway-voice-e2e enabled, voice applicable and the voice-mock environment, when the pipeline runs S06–S11, then a scenario is written, TTS(mock)+WAV+template are produced and registered as candidate assets, the driver runs the mock, native and agent results are merged, replay.html exists, per-AC statuses are set, and the Jira render includes the voice summary."),
    ac(2, "negative", "Given the hos-77 logger ticket on the same project, when the pipeline runs, then no voice scenario, WAV, template or driver invocation exists (Q8) and the plan states 'voice: not applicable — no voice surfaces'."),
    ac(3, "negative", "Given a scenario whose compile lint has an error (numeric !=), when S08 runs, then integrity fails with the lint rule, no driver run happens, and the AC is RISK with the lint message."),
    ac(4, "edge", "Given the mock omits STATS, when S09/S10 run, then the voice suite is error classified environment, the AC is RISK (not FAIL) and the hint about qa_scoring appears in the verdict notes."),
    ac(5, "happy", "Given `forge-qa skills selftest twoway-voice-e2e` and `go test -tags integration ./skills/twoway-voice-e2e/... ./pkg/lib/stages/... -run Voice`, when run, then the self-test and the stage integration tests pass."),
  ],
  services=["skills/twoway-voice-e2e", "pkg/lib/stages/s06plan", "pkg/lib/stages/s08author", "pkg/lib/stages/s09execute", "fixtures/qa/voice-mock"],
  apiContract="none", environment=VOICE_ENV,
  blockedBy=["V-007", "W-019", "W-020", "K-001"], labels=["wave:2"], priority="Highest",
  links=[VOICE, SKILLS, PIPELINE],
))

A(T("V-009", "Suite promotion PR into the ADDI repo and route requests for missing routes", "backend", ["voice"],
  why="Accepted voice scenarios should join the product's own E2E suite so they run on every ADDI change, and scenarios that need a route or flag the server lacks must produce a precise request for the dev team instead of a vague failure. Promotion must touch only the allowed test paths of the ADDI repository.",
  what="Create `pkg/lib/voice/promote`: `Promote(ctx, scenarioId)` (A-018 route; approver) → in the ADDI repo (SCM connector named in voice config `promotion.repo`) open a PR on branch `qa/voice/<scenario>` adding the template under `AutomatedSIP/twoway/<name>.json`, the WAV under `test_files/<name>.wav`, a backgrounded gotestsum block with a free port and `wait $PIDn || FAIL=1` appended to `CICD_Testing/run_e2e_tests.sh` (mirrored into `runtest_parallel.sh`), catalog rows appended to `e2e/SUITE.md` and `CICD_Testing/E2E_TESTS.md` (template `templates/voice/suite-row.md.tmpl`); every path validated against the ADDI write allowlist (exactly those paths; `XServer/**` never); commit trailers; PR body with scenario summary and replay link; qa_voice_scenarios.status promoted with prUrl; library asset marked approved on merge (webhook). `RouteRequest(ctx, scenario)`: render `templates/voice/route-request.md.tmpl` {dest user suggestion, features, flags (qa_scoring, translation_scoring, vendor flags), languages, reason, example template} → approvals kind route_request (W-023) + notifier; verdict RISK note until a route with those features appears in the catalog (then a memory voice entry records it).",
  acs=[
    ac(1, "happy", "Given an accepted scenario, when Promote runs with the fake SCM, then the PR contains exactly five file changes (template, WAV, run_e2e_tests.sh, runtest_parallel.sh, SUITE.md + E2E_TESTS.md rows) with the gotestsum block using an unused port, and the scenario status is promoted with prUrl."),
    ac(2, "negative", "Given a promotion that would write under XServer/, when path validation runs, then ErrOutsideAllowlist naming the path and no branch is created."),
    ac(3, "edge", "Given run_e2e_tests.sh already contains a block for the same template name, when Promote runs, then the block is replaced in place (idempotent) rather than duplicated."),
    ac(4, "happy", "Given a scenario status needs_route, when RouteRequest runs, then an approval kind route_request exists with the rendered markdown listing dest, features, flags and languages, the notifier fake got the message, and the verdict note references the request id."),
    ac(5, "happy", "Given `go test ./pkg/lib/voice/promote/...`, when run, then file set golden, allowlist, idempotent block replacement, status update and route request rendering pass."),
  ],
  services=V("promote") + ["templates/voice"],
  apiContract="none (A-018 exposes)", environment=VOICE_ENV,
  blockedBy=["V-008", "C-006", "W-023"], labels=["wave:3"],
  links=[VOICE, {"title": "run_e2e_tests.sh", "url": "e2e-spec/run_e2e_tests.sh"}],
))
