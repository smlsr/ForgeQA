# Fixtures (vFINAL-3)

## Token / seed / acceptance bodies (`fixtures/data/`)
| File | Use |
|---|---|
| tokens.json | UnpackToken stubs (tok-t1-admin, tok-t1-qa, tok-t1-approver, tok-t1-viewer, tok-t1-loom, tok-t2-qa, tok-expired) |
| seed-projects.json | t1 {p-hos, p-loom}, t2 {p-other} isolation |
| run-pass.json | Q1 HIT: verdict pass + skills per case |
| run-fail-not-queued.json | Q6: overall=fail, no queue row |
| idor-run.json | Q7: run on p-hos, tok-t1-loom GET → 404, body free of HOS fields |
| manual-evidence-meta.json | manual evidence upload metadata |
| FORGEQA/tickets/*.md, FORGEQA/tickets/*.json | 12 gate fixtures (6 pass / 6 fail, one distinct missing item each), 30 AC sufficiency samples (15 good / 15 bad), expanded JSON tickets (HOS-42 voice, HOS-77 logger, PRD-01/03) |
| failures/*.log | 20 failure logs for S10 classification (≥18 must classify correctly) |
| events/*.json | Jira / Bitbucket / GitHub / GitLab webhook payloads with valid + invalid signatures |
| twoway/*.json | sample TRANSCRIPT/STATS/QA/SCORE artifacts + templates (from FORGEQA/e2e-spec/examples) |

## Systems under test (`fixtures/qa/`) — tiny real projects the pipeline runs against in CI
| dir | stack | exercises |
|---|---|---|
| web-app | React + Vite, 3 routes, one shared component, a11y issue on one page | playwright-ui, axe, lostpixel, recording |
| api-service | Node/Hono REST with openapi.yaml, one breaking-change branch | playwright-api, schemathesis, spectral-oasdiff, pact |
| go-service | Go Chi service + Redis stream consumer + Postgres table, Makefile, go tests with `@ac` tags | gotest-unit, redis-inject, db-seed-and-query, observability, k6 |
| logger-service | Go consumer → stdout/Loki-like sink, NO UI, NO voice paths | Q8: no browser/SIP skills selected |
| voice-mock | fake `twoway` binary + fake bucket producing the four artifacts from a WAV | twoway-voice-e2e end-to-end without SIP |
| python-service | FastAPI + pytest | pytest-unit, python-api-pytest |

Each fixture has `.forge/qa/{qa.yaml, areas.yaml, thresholds.yaml, environments.yaml, MEMORY.md}`
and a `docker-compose.yml` so `make e2e` boots them. Each ships at least one intentional bug branch
(`bug/*`) so FAIL paths are exercised, and one flaky test toggled by env for classification tests.

## Acceptance query bodies
Q1 HIT `GET /v1/runs/run-1` Bearer tok-t1-qa → 200 overall=pass, cases[].skillKey present.
Q6 HIT after worker finishes `run-fail-1`, `GET /v1/queue/manual` (X-Forge-Project p-hos) excludes it.
Q7 MISS `GET /v1/runs/run-1` Bearer tok-t1-loom → 404 `{code:not_found, message:"run not found"}`, body must not contain `HOS-1` or `hos.logs.raw`.
Q8 logger-service ticket → `qa_run_cases.skill_key ∉ {playwright-ui, twoway-voice-e2e}`; no such image pulled (sandbox log).
Q9 parity: fixture ticket via standalone worker and via Temporal activity → normalized bundles identical.
Q10 sandbox write to `src/x.go` during S08 → OPA deny logged + post-hoc diff violation → run RISK/FAIL, change reverted.
Q11 fixture branch deleting a test → integrity `test_removed` → not PASS.
Q12 after any S11, exactly one `qa:*` exclusive label on the fixture Jira mock.
