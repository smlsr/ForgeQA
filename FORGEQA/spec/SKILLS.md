# SKILLS.md — skills are data (vFINAL-3)

A **skill** is an executable test pack: a folder that teaches the QA worker how to prove a kind
of behaviour, and tells the runtime how to execute and what evidence counts. Code never
hard-codes Playwright/k6/twoway. Adding a way to test = adding a folder. `qa_skills` is the
platform catalog (bundled folders, loaded at boot); `qa_project_skills` is the per-project
enable/pin/origin.

## Folder layout (`skills/<skill_key>/`)

```
skills/redis-inject/
  skill.yaml          # manifest (schema schemas/skill.json) — the runtime reads this
  SKILL.md            # what the QA worker reads: when to use, setup, pattern, what to assert,
                      # anti-patterns, one worked example per language
  templates/          # *.tmpl files rendered into the project's test paths
  examples/           # one complete example per supported language / framework
  selftest/           # runs against fixtures/qa/*; `forge-qa skills selftest <key>` must pass
  CHANGELOG.md
```

## `skill.yaml` (normative)

```yaml
key: redis-inject                 # unique, kebab-case, = folder name
version: 1.2.0                    # semver; project pins a version
maturity: approved                # proposed | experimental | approved | deprecated
title: Redis stream / key injection
summary: Seed or inject Redis state, run the code path, assert stream/keys/TTL.
proves: [integration, data, observability]      # test kinds (applicability vocabulary)
languages: [go, python, typescript]
applicability:                    # signals the selector matches against ImpactSet / ticket / MEMORY
  signals:
    - ac.mentions: [redis, stream, XADD, XTRIM, ttl]
    - impact.integrations: [redis]
    - service.kind: [consumer, worker]
  vetoSignals:
    - memory.do_not: [redis-inject]
  costClass: low                  # low | medium | high (high needs --allow-costly or approver)
requires:
  env: [redis]                    # environment capabilities (environments.yaml capabilities[])
  tools: [redis-cli]              # binaries in the skill image
  secrets: []                     # secret_ref names, never values
  network: [redis:6379]
outputPaths:                      # where authored assets may be written (joined with writeScope)
  go: ["**/*_redis_test.go", "test/redis/**"]
  python: ["tests/redis/**"]
  typescript: ["tests/redis/**"]
execution:
  runner: gotest                  # gotest|vitest|jest|pytest|junit|playwright|schemathesis|spectral|
                                  # oasdiff|pact|k6|zap|axe|lostpixel|promptfoo|twoway|cli|http|custom
  image: ghcr.io/forge-qa/skill-go:1        # sandbox image; pinned digest in versions.yaml
  command: "go test ./... -run 'Redis' -json"
  timeoutMinutes: 15
  parallelism: 1
evidenceRules:                    # what must exist for a result to count as proof
  required: [junit]
  optional: [logs, observations]
assertionVocabulary:              # hints S06 uses when writing steps/expected
  - "stream <name> has N entries with fields …"
  - "key <k> TTL between a and b seconds"
mcpTools: []                      # MCP servers to mount for the authoring worker (playwright-ui lists playwright-mcp)
memorySections: [data_and_fixtures, environments]   # MEMORY sections injected when authoring with this skill
selfTest:
  fixture: fixtures/qa/go-service
  command: "make selftest"
  expect: pass
learning:
  promoteAfterGreenRuns: 5        # experimental → approved
  demoteOnFlakeRate: 0.25
```

## Built-in skills shipped in `skills/`

| key | proves | runner | notes |
|---|---|---|---|
| gotest-unit | unit, integration | gotest | Go packages; coverage on changed lines |
| vitest-unit | unit, integration | vitest | TS/JS |
| pytest-unit | unit, integration | pytest | Python |
| junit-unit | unit, integration | junit | Java/Kotlin |
| playwright-ui | ui, a11y (axe hook), visual (hook) | playwright | video/trace/HAR, Playwright MCP for authoring |
| playwright-api | api | playwright | request tests validated against OpenAPI schema |
| openapi-schemathesis | api, contract | schemathesis | `--checks all --stateful=links`, time-boxed |
| spectral-oasdiff | contract | spectral+oasdiff | lint + breaking-change detection |
| pact-contract | contract | pact | consumer tests + provider verification |
| python-api-pytest | api | pytest | requests/httpx + schema validation |
| k6-perf | perf | k6 | thresholds derived from NFR ACs (p95, error rate, RPS) |
| zap-baseline | security | zap | passive baseline against env URL |
| sast-pack | security | custom | semgrep + gitleaks + trivy on changed paths (findings, not tests) |
| axe-a11y | a11y | axe | per route; serious/critical = 0 |
| lostpixel-visual | visual | lostpixel | baseline bucket per project |
| promptfoo-ai | ai | promptfoo | eval suites for AI features |
| observability-logs-metrics | observability | custom | assert log lines / metric samples / stats via ObservationAdapter |
| redis-inject | integration, data | gotest/pytest/vitest | above |
| kafka-inject | integration, data | gotest/pytest/vitest | produce/consume, offsets, DLQ |
| http-webhook-inject | integration | http | fire inbound webhooks, assert side effects |
| db-seed-and-query | data | custom | seed via SQL/fixtures, run, assert rows |
| cli-golden | cli | cli | golden stdout/stderr/exit code |
| synthetic-data | data | custom | faker-based datasets with schema + seed, versioned (`qa_datasets`) |
| screen-recording | ui, voice | custom | ffmpeg x11grab/Playwright video + WebVTT chapters per step |
| twoway-voice-e2e | voice | twoway | ADDI twoway CLI; see FORGEQA/spec/VOICE-TWOWAY.md; costClass high |
| custom-verifier | custom | custom | wraps a project-authored verifier (`tests/tools/<name>/verifier.json`) |
| manual | manual | none | steps for a human; evidence uploaded in Manual QA |

## Runtime contract (`pkg/lib/skills`)

- `Registry.Load(dir)` parses every `skill.yaml`, validates against `schemas/skill.json`,
  refuses duplicates and unknown `runner`, computes `source_digest` (sha256 of folder).
- `Registry.ForProject(projectID)` = catalog ∩ `qa_project_skills.enabled` at pinned version.
- `Runtime.Author(ctx, skill, case)` renders templates into allowed paths and injects `SKILL.md`.
- `Runtime.Execute(ctx, skill, matrixEntry)` launches the sandbox with `execution.image/command`,
  collects artifacts named in `evidenceRules`, returns `SuiteResult`.
- `Runtime.SelfTest(ctx, skill)` runs `selfTest` against the fixture.
- Import: `POST /v1/skills/import` (zip or git URL) → validate → `qa_skills` row with
  `maturity=proposed`, project enable is explicit. Delete refused (409) when any `qa_run_cases`
  or `qa_test_assets` references it — deprecate instead.
- Project create clones the **base pack** (`qa.yaml: skills.basePack[]`, default:
  gotest-unit, vitest-unit, pytest-unit, playwright-ui, playwright-api, openapi-schemathesis,
  spectral-oasdiff, k6-perf, axe-a11y, observability-logs-metrics, synthetic-data, custom-verifier,
  manual). twoway-voice-e2e is NEVER in the base pack.

## Q8 guarantee
A ticket whose ImpactSet has no `uiRoutes` and no `voiceSurfaces`, with no voice area label
and no human override, must produce zero `qa_run_cases` with `skill_key ∈ {playwright-ui,
twoway-voice-e2e}` and must not pull those images. Fixture `fixtures/qa/logger-service` proves it.
