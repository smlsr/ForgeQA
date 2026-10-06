from common import *

TICKETS = []
A = TICKETS.append


def SK(*keys):
    return [f"skills/{k}" for k in keys]


A(T("K-001", "Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard", "backend", ["skills"],
  why="Skills are data: a folder with a manifest, a SKILL.md and templates. The runtime must load and validate every folder, expose the platform catalog and per-project enabled set, render templates for authoring, execute with the declared runner and image, verify evidence rules, run self-tests, clone a base pack on project create and guarantee that disabled or non-applicable skills are never pulled into a run.",
  what="Create `pkg/lib/skills`: `Registry.Load(dirs...)` parsing `skills/*/skill.yaml` (schema spec/schemas/skill.json — every field in spec/SKILLS.md), refusing duplicate keys, unknown runners, missing SKILL.md sections (When to use · Setup · Pattern · What to assert · Anti-patterns · Example), and computing `source_digest`; sync to qa_skills (bundled origin) at worker/api boot; `ForProject(ctx, projectID)` = catalog ∩ qa_project_skills enabled at pinned version (cache 30 s, invalidated by skill.changed); `CloneBasePack(projectID, keys)` used by A-001; `Runtime.Author(ctx, skill, case, target lang) AuthoringMaterial{skillMd, templatesRendered[], examples[], outputPaths[], mcpTools[], memorySections[]}` rendering `templates/*.tmpl` with Go text/template and case data; `Runtime.Execute(ctx, session, skill, params) SuiteResult` running `execution.command` (with `{{targets}}`, `{{envUrl}}`, `{{outDir}}` substitutions) in the sandbox image, enforcing timeout/parallelism, collecting `evidenceRules.required` (missing → ErrEvidenceMissing) and optional artifacts; `Runtime.SelfTest(ctx, skill)` running `selfTest.command` against `selfTest.fixture` in the sandbox; `InstallImported(zip|git) / InstallExperimental(projectID, zipKey)` (validate, write to `skills-imported/<project>/<key>/` volume, qa_skills row origin imported|learned, project-scoped); `Deprecate`. Q8 guard: `Runtime.Execute` refuses a skill not in ForProject or whose `proves` do not intersect the run's applicable kinds (ErrNotApplicable) and logs it as an integrity note. Template helpers: acName, snake, pascal, goPackageFor(path). Ship skills/README.md authoring guide.",
  acs=[
    ac(1, "happy", "Given the skills/ directory with the built-in folders (K-002…K-012) and spec/skills/redis-inject, when Registry.Load runs, then every manifest validates, qa_skills is synced with keys/versions/digests, and a duplicate key in a scratch folder makes Load fail naming both paths."),
    ac(2, "negative", "Given a skill.yaml with runner 'magic' or a SKILL.md missing the 'Anti-patterns' section, when Load runs, then it fails with the JSON pointer / section name and the skill is not registered."),
    ac(3, "happy", "Given redis-inject templates and a case for AC-1 in Go, when Runtime.Author runs, then redis_inject_test.go.tmpl is rendered with the AC name (`TestRedis_AC1_…`), outputPaths are the go globs, and SKILL.md text is returned."),
    ac(4, "negative", "Given a run whose applicable kinds are {unit, integration, observability} (logger fixture), when Runtime.Execute is asked to run playwright-ui or twoway-voice-e2e, then ErrNotApplicable is returned before any sandbox starts (Fake sandbox records zero Start calls) — Q8."),
    ac(5, "edge", "Given Runtime.Execute for gotest-unit whose command produced no junit.xml, when it finishes, then ErrEvidenceMissing with the missing rule name; with junit present and optional coverage missing, then success with a warning."),
    ac(6, "happy", "Given `go test -tags integration ./pkg/lib/skills/...`, when run, then load/validate/sync/ForProject/clone/author/execute/selftest/install/deprecate/Q8 cases pass; `forge-qa skills selftest redis-inject` (via the runtime) passes against fixtures/qa/go-service."),
  ],
  services=["pkg/lib/skills", "skills/README.md", "spec/schemas"],
  apiContract="none (A-005 exposes)",
  dataMigration="uses qa_skills/qa_project_skills; imported skills volume path QA_SKILLS_IMPORTED_DIR",
  configKeys=["QA_SKILLS_DIR", "QA_SKILLS_IMPORTED_DIR"],
  notes_impl="Bundled skills are embedded in the images (COPY skills/ /opt/forge-qa/skills) and also readable from the repo in dev. Imported/learned skills live on a persistent volume and in the object store (zip) for redundancy. Never execute a skill whose digest differs from the catalog row (tamper check).",
  blockedBy=["P-017", "P-015", "P-007"], labels=["wave:1"], priority="Highest",
  links=[SKILLS, {"title": "example skill", "url": "spec/skills/redis-inject/skill.yaml"}],
))

A(T("K-002", "Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit", "backend", ["skills"],
  why="Unit and integration tests in the project's own framework are always considered and are the cheapest proof. Each framework needs a skill that teaches naming after ACs, annotation, coverage on changed lines and junit output, and a runner configuration that the execution stage can drive identically across Go, TypeScript, Python and Java.",
  what="Create four skill folders per spec/SKILLS.md: `gotest-unit` (runner gotest; command `go test ./... -run '{{targets}}' -json -coverprofile=cover.out` piped through gotestsum to junit; templates `*_test.go.tmpl` with table-driven pattern and `// @ac AC-n` comments; coverage mapped from coverprofile), `vitest-unit` (runner vitest; `vitest run --reporter=junit --coverage`; templates `*.test.ts.tmpl`; supports jest fallback when jest.config exists), `pytest-unit` (runner pytest; `pytest -q --junitxml … --cov --cov-report=xml`; templates `test_*.py.tmpl`; conftest fixture pattern), `junit-unit` (runner junit; Maven surefire or Gradle test with junit XML; templates `*Test.java.tmpl`). Each SKILL.md: when to use, setup (how to find the test command from MEMORY test_commands), pattern (one test per AC named `Test<Area>_AC<n>_<slug>` / `it('AC-n …')` / `def test_ac<n>_…`), what to assert (observable output, not internals), anti-patterns (sleep, network, shared state, skips), example per language; `evidenceRules.required: [junit]`, optional [coverage]; `selftest` against the matching fixture (go-service, web-app, python-service, and a tiny Java fixture added under fixtures/qa/java-service). Images `images/skill-go`, `skill-node`, `skill-python`, `skill-java` (K-013) are referenced.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/go-service and a case for AC-1, when Runtime.Author(gotest-unit) then Execute runs, then a file matching `**/*_test.go` is rendered with `// @ac AC-1`, junit.xml and cover.out are collected, and coverage on changed lines is computed."),
    ac(2, "happy", "Given fixtures/qa/web-app and fixtures/qa/python-service, when Execute runs vitest-unit and pytest-unit respectively, then junit reports are produced and parsed into TestResult with the AC ids recovered from test names."),
    ac(3, "negative", "Given a rendered template where the model left `it.skip(`, when integrity (W-018) runs, then test_removed(kind skipped) fails — and SKILL.md's Anti-patterns section explicitly forbids it (asserted by a doc test)."),
    ac(4, "edge", "Given a Java fixture with Gradle, when junit-unit Execute runs, then `gradle test` output XML under build/test-results is collected; with Maven, surefire reports are collected (detection by build file)."),
    ac(5, "happy", "Given `forge-qa skills selftest gotest-unit|vitest-unit|pytest-unit|junit-unit`, when run in CI, then all four self-tests pass and `go test ./skills/...` (manifest + SKILL.md section tests) passes."),
  ],
  services=SK("gotest-unit", "vitest-unit", "pytest-unit", "junit-unit") + ["fixtures/qa/java-service"],
  apiContract="none", vendors=["gotestsum", "Vitest", "pytest", "JUnit/Gradle/Maven"],
  blockedBy=["K-001", "K-013"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-003", "playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP", "backend", ["skills"],
  why="UI changes are proven by driving the real browser with video and traces as evidence. The skill must teach robust selectors and per-AC specs, capture video/trace/HAR by default, hook accessibility and visual checks, and give the authoring worker the Playwright MCP so it can explore the running app instead of guessing selectors.",
  what="Create `skills/playwright-ui`: manifest proves [ui, a11y, visual], runner playwright, image skill-ui (Playwright browsers pinned), command `npx playwright test --reporter=junit,html --project={{browser}}` with a generated `playwright.qa.config.ts` enabling `video:'on', trace:'on', screenshot:'only-on-failure'`, HAR when config ui.har, baseURL from the environment, storageState from a login fixture named in MEMORY; templates `spec.ts.tmpl` (one test per AC titled `AC-n: …`, page-object light pattern, `test.step` per English step so recordings get chapters), `a11y.fixture.ts.tmpl` (axe-core scan per page under test; serious/critical count exported to `a11y.json`), `visual.fixture.ts.tmpl` (Lost Pixel snapshot hook when lostpixel-visual enabled); SKILL.md: selector strategy (roles/test-ids, never nth-child), waiting (auto-wait, no waitForTimeout), data (synthetic-data fixtures), evidence (video/trace/HAR names), anti-patterns; `mcpTools: [playwright-mcp]`; evidenceRules required [junit, video, trace], optional [har, a11y, screenshots]; selftest on fixtures/qa/web-app (3 routes) including one deliberately failing test when FIXTURE_BUG=1 to prove failure evidence.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/web-app and cases for AC-1..AC-3, when Author then Execute run, then three specs titled 'AC-n: …' exist, junit.xml, per-test video (.webm) and trace.zip artifacts are collected, and test.step names appear in the trace."),
    ac(2, "negative", "Given FIXTURE_BUG=1 (a11y violation on /settings), when the a11y hook runs, then a11y.json reports ≥ 1 serious violation and the S10 gate a11ySerious fails; without the flag, zero."),
    ac(3, "edge", "Given ui.har=true, when Execute runs, then a .har file per test is collected and referenced in the suite artifacts; with false, none."),
    ac(4, "negative", "Given a rendered spec containing `page.waitForTimeout(5000)`, when integrity anti_patterns runs, then it fails (> 2 s), matching the SKILL.md rule."),
    ac(5, "happy", "Given `forge-qa skills selftest playwright-ui` and `go test ./skills/playwright-ui/...`, when run, then the self-test passes on web-app (headless chromium) and the manifest/SKILL.md tests pass."),
  ],
  services=SK("playwright-ui"),
  apiContract="none", vendors=["Playwright", "axe-core", "Playwright MCP"],
  blockedBy=["K-001", "K-013", "W-029"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-004", "API request skills: playwright-api and python-api-pytest with schema validation", "backend", ["skills"],
  why="Most backend ACs are observable through HTTP: a request with concrete data returns a status and body that must match the contract. These skills author request tests validated against the OpenAPI schema so a passing test proves both behaviour and contract, in TypeScript or Python depending on the project.",
  what="Create `skills/playwright-api` (runner playwright, `@playwright/test` request context; templates `api.spec.ts.tmpl` with per-AC tests, auth from environment secret refs injected as files, response schema validation via ajv against the discovered OpenAPI operation, negative cases with 4xx bodies, idempotency replays) and `skills/python-api-pytest` (runner pytest; httpx + `openapi-core`/`jsonschema` validation; templates `test_api_ac.py.tmpl`, conftest with base_url and auth fixtures). SKILL.md for both: how to find the operation in the ImpactSet/CodeBrief, concrete data (synthetic datasets), asserting on status + body fields + headers + side effects (pair with observability skill), error envelope checks, anti-patterns (asserting only status 200, hard-coded ids). evidenceRules required [junit], optional [http-log (redacted request/response log)]. Redaction: the http-log artifact must mask Authorization and secret fields. Selftest on fixtures/qa/api-service (TS) and fixtures/qa/python-service (Python).",
  acs=[
    ac(1, "happy", "Given fixtures/qa/api-service with openapi.yaml and a case for AC-2 (GET /v1/orders/{id} 200 shape), when Author then Execute run playwright-api, then the spec validates the response against the operation schema, junit shows the AC test passed, and the http-log artifact contains the request with Authorization masked."),
    ac(2, "negative", "Given FIXTURE_BUG=1 (api-service removes a required field), when the same test runs, then the schema validation assertion fails with the missing property path in the message (classified product by S10)."),
    ac(3, "happy", "Given fixtures/qa/python-service, when python-api-pytest Author then Execute run for a negative AC (POST invalid body → 422), then the test asserts status 422 and the error envelope and passes."),
    ac(4, "edge", "Given an operation absent from the OpenAPI document, when Author runs, then SKILL.md guidance leads to a test without schema validation plus a `contract_gap` note recorded in the authoring result (asserted in the template output)."),
    ac(5, "happy", "Given `forge-qa skills selftest playwright-api|python-api-pytest` and `go test ./skills/...`, when run, then both self-tests pass and manifest tests pass."),
  ],
  services=SK("playwright-api", "python-api-pytest"),
  apiContract="none", vendors=["Playwright", "ajv", "httpx", "openapi-core"],
  blockedBy=["K-001", "K-013"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-005", "API contract skills: openapi-schemathesis, spectral-oasdiff, pact-contract", "backend", ["skills"],
  why="Contracts break silently: a removed field, a changed enum, a lint error in the spec, a provider drifting from consumer expectations. These skills fuzz the live API against its OpenAPI document, lint and diff the spec for breaking changes, and verify Pact contracts so S10 can block breaking changes without an approval label.",
  what="Create `skills/openapi-schemathesis` (runner schemathesis; command `schemathesis run {{specUrl}} --base-url {{envUrl}} --checks all --stateful=links --max-response-time … --junit-xml … --report` time-boxed by thresholds.apiFuzzMinutes (10); auth header from secret ref; SKILL.md on scoping to impacted operations via `--include-path`, seeding, flakiness of stateful links; evidenceRules [junit, report]), `skills/spectral-oasdiff` (runner spectral+oasdiff; `spectral lint` with the project ruleset (default `spectral:oas` + custom rules for error envelope and pagination) → json report with errors count; `oasdiff breaking base.yaml head.yaml -f json` → breaking list; both converted into TestResult entries `spectral: <rule>` and `oasdiff: <change>`; SKILL.md on what counts as breaking and the `api:breaking-approved` label; evidenceRules [spectral-report, oasdiff-report]), `skills/pact-contract` (runner pact; consumer tests via pact-js/pact-go templates, provider verification against the env with `pact-provider-verifier` or pact-go; broker optional via connector; SKILL.md on when contract tests apply (consumer tests exist or integration named); evidenceRules [junit, pact-json]). Gates feed: spectralErrors, apiBreaking. Selftest on fixtures/qa/api-service (with bug branch producing a breaking change and a lint error).",
  acs=[
    ac(1, "happy", "Given fixtures/qa/api-service running and its openapi.yaml, when openapi-schemathesis Execute runs scoped to /v1/orders*, then junit and the report artifact exist, the run finishes within the time box, and no 5xx checks fail on the good branch."),
    ac(2, "negative", "Given FIXTURE_BUG=1 removing a required response property, when spectral-oasdiff Execute runs against base and head specs, then the oasdiff report lists the breaking change, a TestResult 'oasdiff: response property removed' is failed, and S10's apiBreaking gate would block."),
    ac(3, "edge", "Given the spec violates the custom error-envelope rule, when spectral runs, then the report has 1 error and the TestResult 'spectral: qa-error-envelope' is failed; fixing the spec yields 0."),
    ac(4, "happy", "Given the api-service consumer pact fixture, when pact-contract Execute runs provider verification against the fixture, then junit shows the interactions verified and pact-json is collected."),
    ac(5, "happy", "Given `forge-qa skills selftest openapi-schemathesis|spectral-oasdiff|pact-contract` and `go test ./skills/...`, when run, then all pass."),
  ],
  services=SK("openapi-schemathesis", "spectral-oasdiff", "pact-contract"),
  apiContract="none", vendors=["Schemathesis", "Spectral", "oasdiff", "Pact"],
  blockedBy=["K-001", "K-013"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-006", "k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load guardrails", "backend", ["skills"],
  why="Non-functional ACs with numbers — p95 latency, error rate, RPS — need a load tool whose thresholds are derived from the AC text so the pass/fail is objective, and guardrails so that load is never generated against an environment that does not allow it.",
  what="Create `skills/k6-perf`: manifest proves [perf], runner k6, image skill-k6, costClass medium, requires env capability `load` and environment allow_load=true; templates `scenario.k6.js.tmpl` (scenarios from steps: VUs/duration/ramp from the NFR or defaults 10 VU × 60 s; `thresholds` object generated from parsed NFR ACs: `http_req_duration: ['p(95)<300']`, `http_req_failed: ['rate<0.01']`, `http_reqs: ['rate>50']`; tags per AC; auth from secret refs; data from synthetic datasets); command `k6 run --summary-export summary.json --out json=metrics.json {{script}}`; converter summary.json → TestResult per threshold (`k6: <metric> <expr>`) with observed values; SKILL.md: parsing NFR text (units, percentiles), warm-up, think time, never load against shared staging without allow_load, cap VUs by config perf.maxVus (default 50), anti-patterns (asserting only avg); evidenceRules required [summary-json], optional [metrics-json]. Selftest on fixtures/qa/api-service with allow_load=true in its environment.",
  acs=[
    ac(1, "happy", "Given NFR-1 'p95 latency of GET /v1/orders under 300 ms at 50 RPS' and an environment with allow_load=true, when Author then Execute run, then the generated script has thresholds p(95)<300 and rate>50, summary.json is collected, and TestResults per threshold carry observed values."),
    ac(2, "negative", "Given the same case on an environment with allow_load=false, when the matrix is built (W-019), then the suite is skipped reason load_not_allowed and no k6 process starts (sandbox fake asserts)."),
    ac(3, "edge", "Given an NFR without a percentile ('latency under 200 ms'), when parsed, then the threshold defaults to p(95) with a note `percentile_assumed` recorded on the case."),
    ac(4, "negative", "Given a script requesting 500 VUs and perf.maxVus 50, when Author renders, then VUs are capped at 50 and a warning is recorded."),
    ac(5, "happy", "Given `forge-qa skills selftest k6-perf` and `go test ./skills/k6-perf/...`, when run, then the self-test (short 10 s run) and the NFR parser tests (table of 15 phrasings) pass."),
  ],
  services=SK("k6-perf"),
  apiContract="none", vendors=["k6"],
  blockedBy=["K-001", "K-013"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-007", "Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, trivy)", "backend", ["skills"],
  why="Security ACs and the securityHigh gate need evidence: a passive scan of the running environment for common web weaknesses and static analysis of the changed code for vulnerable patterns, leaked secrets and vulnerable dependencies. Findings are evidence and gates, not tests to game.",
  what="Create `skills/zap-baseline` (runner zap; image skill-zap (owasp/zap2docker-stable pinned); command `zap-baseline.py -t {{envUrl}} -J zap.json -r zap.html -m {{minutes}}` with context/auth script from templates when the environment has credentials; converter → TestResult per alert (`zap: <alert>` failed when risk High, warning for Medium) and gate zapHigh; SKILL.md scoping, false-positive handling via `zap-rules.tsv` in the project test path; evidenceRules [zap-json, zap-html]) and `skills/sast-pack` (runner custom; `semgrep --config p/default --json` on changed paths, `gitleaks detect --no-git -s <workspace> --report-format json`, `trivy fs --scanners vuln,secret --format json <workspace>`; converter → TestResults grouped by tool and severity; gate securityHigh counts High/Critical from all three; SKILL.md on triage notes in the plan and never suppressing findings in tests; evidenceRules [semgrep-json, gitleaks-json, trivy-json]). Both costClass low/medium; applicability from W-011 security rules. Selftest on fixtures/qa/api-service with a planted low-severity semgrep finding on the bug branch.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/api-service running, when zap-baseline Execute runs for 2 minutes, then zap.json and zap.html are collected and TestResults exist per alert with risk levels; no High on the good branch."),
    ac(2, "negative", "Given FIXTURE_BUG=1 plants `eval(req.body.x)` in api-service, when sast-pack Execute runs, then semgrep reports the finding, the TestResult is failed with severity High and S10's securityHigh gate fails."),
    ac(3, "edge", "Given a planted fake AWS key in a fixture file, when gitleaks runs inside sast-pack, then the finding is reported with the file and line but the secret value is redacted in the artifact and logs."),
    ac(4, "edge", "Given a zap-rules.tsv marking alert 10021 as IGNORE, when the converter runs, then that alert is excluded and noted as suppressed_by_rules in the suite summary."),
    ac(5, "happy", "Given `forge-qa skills selftest zap-baseline|sast-pack` and `go test ./skills/...`, when run, then both pass."),
  ],
  services=SK("zap-baseline", "sast-pack"),
  apiContract="none", vendors=["OWASP ZAP", "Semgrep", "gitleaks", "Trivy"],
  blockedBy=["K-001", "K-013"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-008", "Accessibility and visual skills: axe-a11y and lostpixel-visual baselines", "backend", ["skills"],
  why="UI tickets carry accessibility requirements (WCAG 2.2 AA) and visual baselines; the gate a11ySerious=0 and visual regression need dedicated skills that can run without a full Playwright authoring pass — scanning routes from the plan and comparing screenshots against a per-project baseline bucket.",
  what="Create `skills/axe-a11y` (runner axe; image skill-ui; command runs a small Playwright script `axe-sweep.ts` over routes from the plan with axe-core, optional auth storageState; output `a11y.json` (violations with impact, selector, help URL) and junit (one TestResult per route: failed when serious/critical > 0); SKILL.md: route selection from ImpactSet.uiRoutes, dynamic states, known false positives via `axe-config.json` in the test path; evidenceRules [a11y-json, junit]) and `skills/lostpixel-visual` (runner lostpixel; Lost Pixel in `--mode update|check` with baselines stored in the object store under `qa/{tenant}/{project}/visual/baseline/`; screenshots per route/state; diff images as evidence; first run creates baseline (RISK note baseline_created); SKILL.md thresholds (`threshold: 0.01`), masking dynamic regions via `lostpixel.config.ts` template, baseline approval via library approve; evidenceRules [visual-report, diffs]). Gates: a11ySerious; visual diffs > threshold → RISK unless approved (`visual_baseline_change` approval kind → add to approvals kinds). Selftest on fixtures/qa/web-app.",
  acs=[
    ac(1, "happy", "Given web-app routes /, /settings, /orders, when axe-a11y Execute runs, then a11y.json has one entry per route and junit has three TestResults; on the good branch all pass."),
    ac(2, "negative", "Given FIXTURE_BUG=1 (missing form label on /settings), when axe-a11y runs, then the /settings TestResult fails with a serious violation and the gate a11ySerious fails."),
    ac(3, "edge", "Given no baseline exists, when lostpixel-visual runs, then screenshots become the baseline in the object store, the suite passes with note baseline_created, and the AC is RISK until a human approves the baseline."),
    ac(4, "edge", "Given a baseline and a CSS change shifting a button by 20 px, when lostpixel-visual runs in check mode, then a diff image is produced, the TestResult fails, and an approval kind visual_baseline_change is requested."),
    ac(5, "happy", "Given `forge-qa skills selftest axe-a11y|lostpixel-visual` and `go test ./skills/...`, when run, then both pass."),
  ],
  services=SK("axe-a11y", "lostpixel-visual"),
  apiContract="none", vendors=["axe-core", "Lost Pixel", "Playwright"],
  blockedBy=["K-001", "K-013", "P-012"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-009", "promptfoo-ai skill: eval suites for AI features with judge and dataset inputs", "backend", ["skills"],
  why="Products with model-driven features need behavioural evals, not unit tests: given prompts and inputs, outputs must satisfy assertions or a judge rubric within cost and latency bounds. The skill lets the pipeline author and run promptfoo suites as evidence when a ticket touches prompts, models or evals.",
  what="Create `skills/promptfoo-ai`: manifest proves [ai], runner promptfoo, image skill-node; templates `promptfooconfig.yaml.tmpl` (providers pointed at the project's model endpoint through the qa model proxy so calls are ledgered and keys never leak; prompts from the repo's prompt files named in the CodeBrief; tests from steps with `assert` types contains/icontains/regex/json-schema/llm-rubric/cost/latency; datasets from synthetic-data), command `promptfoo eval -c … -o results.json --no-cache`; converter results.json → TestResult per test with score and rubric reasoning as evidence; SKILL.md: when applicable (evals/ dir, prompt files, AC mentions model/prompt/answer quality), writing rubrics with concrete pass criteria, guarding PII in test inputs, cost caps (perf.maxEvalCostUsd default 2), determinism notes; evidenceRules [results-json]. Selftest with a tiny prompt fixture under fixtures/qa/api-service/evals using the mock provider.",
  acs=[
    ac(1, "happy", "Given a ticket touching prompts/summarize.md with an AC 'summary mentions the order id and stays under 40 words', when Author then Execute run with the mock provider, then a promptfoo config with contains and javascript-length assertions is rendered, results.json is collected and TestResults per test exist."),
    ac(2, "negative", "Given a rubric assertion the mock judge scores 2/5 with threshold 4, when converted, then the TestResult is failed with the rubric reasoning attached as evidence."),
    ac(3, "edge", "Given the eval would exceed perf.maxEvalCostUsd, when Execute starts, then it is refused with reason eval_cost_cap and the AC is RISK."),
    ac(4, "negative", "Given a test input containing an email address pattern, when Author validates the config, then it fails with pii_in_eval_input unless the value comes from a synthetic dataset."),
    ac(5, "happy", "Given `forge-qa skills selftest promptfoo-ai` and `go test ./skills/promptfoo-ai/...`, when run, then both pass."),
  ],
  services=SK("promptfoo-ai"),
  apiContract="none", vendors=["promptfoo"],
  blockedBy=["K-001", "K-013", "P-013"], labels=["wave:2"],
  links=[SKILLS],
))

A(T("K-010", "observability-logs-metrics skill: author observation assertions from steps", "backend", ["skills"],
  why="Backend behaviour that is only visible in logs, metrics or statistics — the logger service is the canonical case — needs a skill that turns English expected results into observation assertions, correlates them with the test action through a run marker, and produces evidence excerpts. It is the skill that makes Q8 possible without a browser.",
  what="Create `skills/observability-logs-metrics`: manifest proves [observability], runner custom (executes `pkg/lib/observe.Verify` via the worker, not a container), requires env capability one of [logs, metrics, stdout]; templates `observations.yaml.tmpl` producing ObservabilityAssertion[] (W-030) from steps: log presence with fields, metric deltas, percentiles, absence checks (never logs PII), plus the action to trigger (an HTTP call, a bus publish via http-webhook-inject, a CLI command) with marker injection (`X-Forge-QA-Run` header or env `FORGE_QA_RUN`); SKILL.md: finding log names/fields from the ticket's Logging and Metrics blocks and CodeBrief, choosing the source from MEMORY observe (Loki/Datadog/Prometheus/stdout), windowing with marks, asserting absence of forbidden fields (neverLog list from the ticket), anti-patterns (asserting on free text without fields, unbounded windows); evidenceRules [observations-json, excerpts]. Pairs with gotest-unit/redis-inject for the action. Selftest on fixtures/qa/logger-service (stdout source) asserting the retention event fields.",
  acs=[
    ac(1, "happy", "Given the hos-77 ticket Logging block (event logs.retention.trimmed fields tenant_id, removed, policy_source, req_id) and a step 'run the trim', when Author renders observations.yaml, then it contains a log assertion for that event with those fields and an absence assertion for raw utterance text, and the action carries the run marker."),
    ac(2, "happy", "Given fixtures/qa/logger-service running with stdout capture, when Execute runs, then observations.json shows matched=true for the event and the excerpt artifact holds the matching line."),
    ac(3, "negative", "Given the fixture's bug branch emits removed=0 policy_source missing, when Execute runs, then the fields assertion is unmatched and S10 classifies product (source reachable, observation contradicts AC)."),
    ac(4, "edge", "Given the Metrics block names logger_retention_removed_total and MEMORY observe has a Prometheus URL, when Author renders, then a metric delta assertion targets that name with source prometheus."),
    ac(5, "happy", "Given `forge-qa skills selftest observability-logs-metrics` and `go test ./skills/...`, when run, then both pass."),
  ],
  services=SK("observability-logs-metrics"),
  apiContract="none",
  blockedBy=["K-001", "W-030"], labels=["wave:1"], priority="Highest",
  links=[SKILLS],
))

A(T("K-011", "Injector skills: redis, kafka, http-webhook inject and db-seed-and-query", "backend", ["skills"],
  why="Backend services react to inputs that are not HTTP requests: stream entries, Kafka messages, inbound webhooks, database state. Proving such ACs requires skills that inject synthetic inputs with correlation ids, run the code path and assert on the observable effect — pairing with observability and unit skills.",
  what="Create four skills: `redis-inject` (canonical example already in spec/skills; port into skills/ with Go/Python/TS templates: Testcontainers or compose Redis, XADD/publish/SET with `req_id`, poll ≤ 10 s for effect, malformed-entry negative case, retention/TTL case), `kafka-inject` (Testcontainers Kafka/Redpanda; produce with headers incl. run marker; consumer-group offsets and DLQ assertions; schema registry optional), `http-webhook-inject` (runner http: fire signed inbound webhooks at the service under test from `webhooks.yaml.tmpl` with HMAC helpers, replay/dedupe cases, assert side effects via observability or DB), `db-seed-and-query` (runner custom: load synthetic dataset SQL (W-028) into the test database in a transaction/schema per test, run the action, assert rows via parameterized queries defined in `queries.yaml.tmpl`; never against production connection strings — refuses URLs not in environments). Each SKILL.md has when/setup/pattern/assert/anti-patterns/example; evidenceRules [junit] (+ logs); requires env capabilities [docker, redis|kafka|db]; selftests on fixtures/qa/go-service (redis + db), a tiny kafka fixture added to go-service compose (redpanda), and api-service for webhooks.",
  acs=[
    ac(1, "happy", "Given fixtures/qa/go-service and an AC about stream retention, when redis-inject Author then Execute run, then the rendered test injects entries with req_id, polls for the consumer effect, and junit passes; the negative malformed-entry case emits the degraded signal."),
    ac(2, "happy", "Given the redpanda fixture and an AC 'messages with invalid schema go to the DLQ', when kafka-inject runs, then the test produces one valid and one invalid message and asserts one DLQ record with the marker header."),
    ac(3, "edge", "Given api-service's webhook endpoint, when http-webhook-inject fires a correctly signed and a badly signed payload, then the tests assert 202 and 401 respectively and the replayed delivery id yields 200 duplicate."),
    ac(4, "negative", "Given db-seed-and-query configured with a connection string not present in qa_environments, when Execute starts, then it refuses with reason unknown_database (never touches it)."),
    ac(5, "happy", "Given `forge-qa skills selftest redis-inject|kafka-inject|http-webhook-inject|db-seed-and-query` and `go test ./skills/...`, when run, then all pass."),
  ],
  services=SK("redis-inject", "kafka-inject", "http-webhook-inject", "db-seed-and-query"),
  apiContract="none", vendors=["Testcontainers", "Redis", "Redpanda/Kafka"],
  blockedBy=["K-001", "K-013", "W-028"], labels=["wave:1"],
  links=[SKILLS, {"title": "redis-inject example", "url": "spec/skills/redis-inject/skill.yaml"}],
))

A(T("K-012", "Utility skills: cli-golden, synthetic-data, recording, manual, custom-verifier", "backend", ["skills"],
  why="Several capabilities are exposed to the planner as skills so selection stays uniform: golden tests for CLIs, dataset generation as a plan step, run recording, human-executed steps, and project-specific verifier tools. Without skill wrappers these would be special cases in stage code, which the platform locks forbid.",
  what="Create `skills/cli-golden` (runner cli: run the binary with args from steps, compare stdout/stderr/exit code to golden files under the test path with normalization rules (timestamps, ids), `--update-golden` forbidden in runs; templates `cli_golden_test.go.tmpl`/`test_cli.py.tmpl`), `skills/synthetic-data` (runner custom: invokes pkg/lib/datasets to generate/refresh datasets named in the plan; outputs manifest as evidence; never runs against production), `skills/screen-recording` (runner custom: starts/stops pkg/lib/recording sessions around ui/voice suites and emits chapters; selected automatically when ui or voice kinds apply and recording.enabled), `skills/manual` (runner none: emits steps for humans; execution marks the case `manual_pending`; evidence arrives through Manual QA uploads; S10 treats pending manual cases as RISK until reviewed), `skills/custom-verifier` (runner custom: authoring guidance to write `tests/tools/<name>/verifier.json` + code per W-031; execution via pkg/lib/verifiers; unapproved → RISK). Each with SKILL.md, manifest, examples and selftests (cli-golden on fixtures/qa/go-service `cmd/tool`; custom-verifier on examples/tests/tools/sip-header-diff).",
  acs=[
    ac(1, "happy", "Given fixtures/qa/go-service's CLI and an AC on `tool --version` output, when cli-golden Author then Execute run, then a golden file exists under the test path, the test normalizes the timestamp and passes; changing the output makes it fail with a unified diff in the message."),
    ac(2, "happy", "Given a plan naming dataset orders-baseline, when synthetic-data Execute runs, then the dataset manifest is in artifacts.json and TestPlan.data references the object key."),
    ac(3, "edge", "Given a plan with two manual steps for AC-4, when S09 runs, then the manual skill marks AC-4 cases manual_pending, S10 sets AC-4 RISK with reason manual_pending, and after the manual review marks AC-4 pass the re-render shows it accepted."),
    ac(4, "negative", "Given a rendered cli-golden test that passes `--update-golden`, when integrity snapshots check runs, then it fails (golden update forbidden in runs)."),
    ac(5, "happy", "Given `forge-qa skills selftest cli-golden|synthetic-data|screen-recording|custom-verifier` and `go test ./skills/...`, when run, then all pass (manual has a manifest-only test)."),
  ],
  services=SK("cli-golden", "synthetic-data", "screen-recording", "manual", "custom-verifier"),
  apiContract="none",
  blockedBy=["K-001", "W-028", "W-029", "W-031"], labels=["wave:1"],
  links=[SKILLS],
))

A(T("K-013", "Skill images: Dockerfiles per family, pinned digests, CI build and scan", "backend", ["skills"],
  why="Skills execute in sandbox images that must contain exactly the pinned tools — Go, Node/Playwright browsers, Python, Java, k6, ZAP, ffmpeg/Xvfb, twoway, mutation tools — be reproducible, non-root, scanned for vulnerabilities and referenced by digest so a run today and a run in six months behave the same.",
  what="Create `images/skill-go` (golang 1.23, gotestsum, gremlins, oasdiff, rg, git), `images/skill-node` (node 20, pnpm, vitest, promptfoo, Stryker, spectral, ajv), `images/skill-ui` (Playwright with chromium+firefox+webkit, axe-core, Lost Pixel, ffmpeg, Xvfb, Playwright MCP), `images/skill-python` (python 3.12, pytest, httpx, mutmut, schemathesis), `images/skill-java` (temurin 21, gradle, maven), `images/skill-k6`, `images/skill-zap` (based on owasp/zap2docker-stable), `images/skill-sast` (semgrep, gitleaks, trivy), `images/skill-voice` (twoway binary from the ADDI build or the voice-mock, sox/ffmpeg for WAV, gotestsum), plus `images/qa-worker` additions (oasdiff, rg, tree-sitter grammars) — all multi-stage, non-root uid 10001, read-only rootfs compatible, `/workspace` and `/tmp` writable, labels org.opencontainers.*; `versions.yaml` holds every image tag AND digest and every tool version; `make images` builds with buildx, `make images-push` pushes to the registry (Bitbucket/GHCR), `scripts/pin-digests.sh` rewrites versions.yaml with resolved digests; CI job builds changed images on PR, runs `trivy image` (fail on Critical), and a smoke test per image (`tool --version` for each tool listed). Skill manifests reference images by name; the runtime resolves name → digest from versions.yaml at run time and refuses unpinned images in prod.",
  acs=[
    ac(1, "happy", "Given `make images`, when run, then all ten images build, each runs as uid 10001, and the smoke test prints every tool version listed for that image in versions.yaml."),
    ac(2, "negative", "Given a manifest referencing an image not present in versions.yaml, when the runtime resolves it with QA_ENV=prod, then it refuses with reason unpinned_image; in dev it warns."),
    ac(3, "edge", "Given `scripts/pin-digests.sh` after a push, when run, then versions.yaml contains sha256 digests for every image and a test asserts no image entry lacks a digest."),
    ac(4, "negative", "Given trivy finds a Critical CVE in a base layer (simulated with a known-vulnerable test image), when the CI image job runs, then it fails naming the CVE."),
    ac(5, "happy", "Given `go test ./images/...` (Go smoke harness) and the CI job, when run, then per-image smoke tests and the versions.yaml consistency test pass."),
  ],
  services=["images", "versions.yaml", "Makefile", "scripts", "ci"],
  apiContract="none", vendors=["Docker buildx", "Trivy"],
  blockedBy=["P-002"], labels=["wave:1"],
  links=[SKILLS],
  nfrs=[nfr(1, "Each skill image ≤ 2.5 GiB compressed (skill-ui ≤ 3.5 GiB).")],
))
