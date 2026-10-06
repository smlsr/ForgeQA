# FORGE-QA repository tree — `ADDI/HOS-FORGEQA`

FORGE-QA is its own repository (Bitbucket `ADDI/HOS-FORGEQA`), separate from the FORGE repo. Two zones:

- `FORGEQA/` — the **spec pack** (unzipped from FORGEQA.zip): specs, screens, plan, tickets, Jira import, generators and the repo-root templates. Read-only for implementation tickets; only the planning generators (`FORGEQA/tools/ticket-gen/make_all.py`) write inside it.
- Everything else — **the product**: source code, live contracts, docs, CI. Never mixed into `FORGEQA/`.

`FORGEQA/bootstrap.sh` (Day 0, run once from the repo root) installs `.cursor/rules/forge-qa/`, `AGENTS.md` and `CLAUDE.md`, seeds the `tasks/` and `docs/` templates, and seeds the live contracts from the pack: `api/openapi/`, `db/migrations/`, `fixtures/data/`, `docs/technical/contracts/`, `examples/`, `install/`. After that, those files belong to the code and change in the same PR as the code; `FORGEQA/spec/` keeps the frozen design baseline.

```
<repo root>  (ADDI/HOS-FORGEQA)
  FORGEQA/           # spec pack — READ-ONLY for implementation (spec/ plan/ tickets/ ui/ jira/ e2e-spec/ decks/ tools/ repo-root/)
  .cursor/rules/forge-qa/   AGENTS.md   CLAUDE.md   # installed by FORGEQA/bootstrap.sh (refresh: --rules)
  .cursor/rules/forge-qa-lessons/   # promoted lessons, written only by the daily `Sweep lessons` prompt
  tasks/             # agent working state: <TEMP_ID>/PLAN.md + RESULT.json, lessons/ (templates seeded; one owner per folder/file)
  bitbucket-pipelines.yml  .github/workflows/  ci/
  go.mod  Makefile  VERSION  versions.yaml
  api/openapi/       # LIVE OpenAPI (seeded from FORGEQA/spec/openapi)
  db/migrations/     # LIVE NNN_*.sql (seeded 001–004; one new file per schema ticket)
  schemas/           # JSON Schemas for JSONB payloads (P-003, P-015, K-001)
  fixtures/data/     # tokens, seed projects, HIT/MISS bodies (seeded from FORGEQA/spec/fixtures)
  fixtures/qa/       # systems under test: web-app api-service go-service logger-service voice-mock python-service
  docs/              # the two documentation sources (FORGEQA/spec/DOCS.md); mkdocs configs + index pages: P-019
    technical/       # how it works: one page per ticket in <area>/, architecture/ reference/ operations/ adr/ (E-003), security/ (E-002)
      contracts/     # LIVE BUS_EVENTS, CONFIG-KEYS, SCHEMA*, PORTS, OTEL (seeded)
    user/            # how to use it: console/ cli/ install/ integrations/ skills/ voice/, img/ screenshots, getting-started/ concepts/ guides/ (E-003)
    _templates/      # page templates (seeded)
  mk/                # Makefile fragments that add gates to `make check` (mk/docs.mk: P-019)
  examples/          # sample .forge/qa config, CI usage (seeded; P-015, I-006 own parts)
  install/           # installers (seeded drafts; I-003 owns)
  cmd/
    qa-api/          # Chi HTTP :8080  public + console API
    qa-worker/       # pipeline S00–S11, Dapr subscriber
    qa-poller/       # Jira/Bitbucket pollers, scheduler
    qa-cli/          # forge-qa binary
    unpack-stub/     # local UnpackToken test double (not prod)
  pkg/
    common/          # enums, structs, IDs, Claims, contract types  (ONLY place for shared types)
    lib/             # multi-cmd domain logic:
                     #   auth db bus pipeline stages skills strategies library queue manualqa memory scout
                     #   applicability steps brief integrity policy evidence bundle ledger render tickets
                     #   connectors/{jira,bitbucket,github,gitlab,localfs} sandbox models vault objstore
                     #   voice/{scenario,tts,mixer,twoway,assert,replay} datasets recording observe code
                     #   notify reports changelog schedules webhooks
    util/            # generic: log otel redact ids clock retry jsonschema fsx
  skills/            # DATA: one folder per skill (skill.yaml, SKILL.md, templates/, examples/, selftest/)
  policies/          # qa.rego (+ tests)
  fixtures/qa/       # systems under test: web-app api-service go-service logger-service voice-mock python-service
  templates/         # comments/*.md notify/*.md reports/*.html.tmpl
  package.json  pnpm-workspace.yaml (catalogs)  turbo.json     # front-end workspace root (FORGEQA/spec/FRONTEND.md)
  apps/
    web/console/     # Vite + React 19 + TanStack Router SPA: routes/ (thin, flat files) api/ modules/ app/ lib/ mount/
  packages/
    contracts/       # Zod schemas generated from api/openapi (pnpm turbo run gen)
    platform/        # http, auth core+adapters, sse, telemetry (OTel wrapper), flags, result, utils
    ui/              # tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns, forms
    testing/         # MSW handlers + fixtures validated by contracts
  services/
    mock-api/        # local API for dev and E2E (contract-validated)
  tooling/           # tsconfig, eslint (import boundaries), tailwind preset, vite preset
  deploy/
    compose/docker-compose.yml  docker-compose.all-in-one.yml
    dapr/            # components: qa-bus (redis|gcp-pubsub), qa-statestore
    otel/            # collector config, monitors.md
    helm/forge-qa/
    terraform/gcp/
    ci/              # bitbucket-pipelines include, github action, gitlab template
  scripts/
    install-schema.sh
    seed-dev.sh
    install.sh upgrade.sh backup.sh uninstall.sh
  images/            # Dockerfiles: qa-api qa-worker qa-poller qa-console all-in-one skill-* (pinned in versions.yaml)
  versions.yaml      # every image/tool digest
  Makefile
```

Ports: qa-api 8080, worker health 8081, poller health 8082, qa-console 3100 (built from apps/web/console), mock-api 8787 (dev only), postgres 5432, minio 9000/9001, redis 6379, dapr sidecar 3500/50001, otel-collector 4317, bifrost/model mock 8090, unpack-stub 8099.

Feature branches: `feature/{TEMP_ID}-slug`. Repo-wide version in `VERSION`.
