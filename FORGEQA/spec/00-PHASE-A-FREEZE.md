# Phase A — Freeze (FORGE-QA)

## What it is

FORGE-QA takes work (Jira, pasted text, PR, local ticket), makes that work testable, selects skills, authors and runs proof with evidence, classifies product vs env vs flake, then either kicks FAIL to engineering or parks pass/risk in a **manual QA queue**.

One install, many projects. Skills are data. Test reuse is a library of TestAssets. Areas drive regression plans.

## What it is not

- Not an ALM / sprint tool
- Not a replacement for the product-under-test’s own unit CI as the only gate
- Not a SIP stack (twoway is a skill)
- Not a place to store production PII or secret values
- Not Bun/TypeScript runtime (capability specs in `docs/qa-agent*` describe *behavior*; this pack locks **Go + Chi + GORM + Dapr**)

## Golden record (DEMO_GOLDEN_RECORD)

A Cloud Agent assigned a software ticket **fails** if it cannot create and run all required test steps by reviewing code and running tests. Green without evidence is a fail. Weakening tests to go green is a fail.

## Acceptance questions the running system must answer

| Id | Question | Evidence |
|---|---|---|
| Q1 | Did this ticket’s ACs pass, fail, or risk, with artifacts? | `GET /v1/runs/{id}` verdict + evidence refs |
| Q2 | Which project and tenant does this run belong to? | UnpackToken + `project_id` |
| Q3 | Which skills proved which steps? | `run_cases.skill_id` |
| Q4 | Can we reuse a prior TestAsset for this AC? | `GET /v1/library?ac=&area=&skill=` |
| Q5 | What is in the manual QA inbox for this project? | `GET /v1/queue/manual` |
| Q6 | Did a FAIL run enter the manual queue? | Must be **no** |
| Q7 | Can project B read project A’s run by id? | Must 404 |
| Q8 | Does a logger-only ticket invoke Playwright/twoway? | Must be **no** unless skill enabled + applicable |

## Locked spine (fluid only to add features)

| Knob | Value | Assumption if you left it blank |
|---|---|---|
| PRODUCT_NAME | FORGE-QA | given |
| MODULE_NAMES | FORGE-QA (single control plane) | given |
| ONE_SENTENCE_JOB | See above | filled from v2 PRODUCT.md |
| CLOUD | GCP | given |
| SOURCE_CONTROL | Bitbucket | given |
| REPO_SHAPE | ONE monorepo | given |
| JIRA_PROJECT_KEY | **FQA** | assumed — change if wrong |
| SERVICES_REPO | FORGE-QA | given |
| AUTH | Bearer + `UnpackToken(token)` in Chi middleware | given default |
| TENANCY | `tenant_id` required, `subtenant_id` optional | given default |
| OBSERVABILITY | OTel SDK → collector → Datadog; zerolog | given default |
| MESH | Dapr pubsub + invoke | given default |
| LANGUAGE_SERVICES | Go | given default |
| LANGUAGE_UI | React + TypeScript | given default |
| BRAND | FORGE-QA — ink `#182A2E`, paper `#F7FAFA`, teal `#0B6E6E`, ground `#0E1719` | no purple/neon/emoji |
| SoR | Postgres (`qa_*` masters) + GCS/MinIO evidence objects | Jira/Bitbucket are projections |

## Contradictions resolved

1. **v1/v2 tickets said Bun/TS; this path says Go.** Final: Go services + React UI. Capability stages S00–S11 stay. Runtime is `cmd/qa-api`, `cmd/qa-worker`, `cmd/qa-poller`.
2. **Query algebra / CQL** from the generic template does not apply. FORGE-QA is a pipeline + REST, not a fact-query product. Acceptance queries are Q1–Q8 above.
3. **GitHub vs Bitbucket.** SCM default is Bitbucket; GitHub/GitLab remain connector kinds.
4. **LOCKED_SPINE = fluid.** Changes allowed only to add a required feature, not to swap Chi/GORM/Dapr/OTel.

## vFINAL-3 merge note
The Bun/TS design (forge-qa-agent-v1, 75 Q-tickets) is superseded for STACK only. Every capability it
described is carried into this pack (FORGEQA/spec/PIPELINE.md, SKILLS.md, STRATEGIES.md, MEMORY.md,
VOICE-TWOWAY.md, OUTPUTS.md, JIRA.md, INSTALL.md, FORGE-MOUNT.md) and into FORGEQA/tickets/forge-qa-tickets.json.
GitHub and GitLab are first-class connector kinds beside Bitbucket. Acceptance queries extended to Q1–Q12 (FORGEQA/spec/FIXTURES.md).
