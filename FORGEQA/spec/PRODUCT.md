# PRODUCT.md — FORGE-QA

## Problem

Teams ship without a QA process: tickets lack Given/When/Then, tests are invented per PR, evidence lives in Slack, FAIL still reaches a human “looks good.” Voice and API products need different harnesses; installing Playwright for a logger change is waste and risk.

## Users

Author, engineer, QA agent, manual QA approver, project admin, platform admin.

## Year one

- Multi-project tenancy on one install
- Intake: Jira (Bitbucket-hosted projects), paste, PR, local file, schedule
- Completeness gate (Why/What/AC-n). Optional sections not required if already expanded
- Skills registry + base pack clone per project
- TestAsset library + reuse
- Areas + regression plans + schedule
- Pipeline S00–S11 worker
- Evidence objects + verdict
- Manual QA queue (FAIL never enters)
- Console + CLI
- Reports
- Scout → project memory proposals
- Bitbucket + Jira connectors
- Local compose on GCP-shaped config

## Year one (added in vFINAL-3 merge — previously lost)
- Phases A/B/C runnable independently; English test steps with AI rework loop, revisions, accept → Jira
- Code brief (whole repo), clarification loop, applicability engine (nothing mandatory)
- Skills registry + import + selftest + built-in packs (UI, API, contract, perf, security, a11y, visual, AI, observability, injectors, CLI, synthetic data, recording, twoway voice, custom verifier)
- Strategies + learning proposals + approved library with provenance
- Voice: TTS, WAV authoring, twoway compile/run/replay/promote, route catalog, extensible artifact registry
- Work ledger per PR/ticket/stage/model/skill; monthly report; weekly changelog
- Screen recording with chapters; synthetic datasets; observability verifiers; custom verifier tools
- Web-managed config, secret vault, setup wizard, config revisions, repo sync; installers (all-in-one/compose/k8s/GCP)
- GitHub + GitLab first-class beside Bitbucket; Forge mount with parity suite

## Later

- Forge Console mount
- GoFeature.org flags
- Per-project air-gap install
- Voice studio beyond twoway skill

## Domain grains

Tenant → Project → Connector | Skill pin | Memory | Area | TestAsset → Version → Run → StageResult | RunCase | Verdict | QueueItem | Artifact key.

## Ingest

Not transcripts-as-SoR. Inputs: Jira issue JSON, pasted markdown, PR metadata, local ticket file, schedule trigger. Stored on `qa_tickets_local.payload` and/or connector fetch. Evidence videos/logs are artifacts, not query documents.

## Query algebra

None. REST + SSE. Acceptance Q1–Q8 in freeze file.

## Output

Jira comment/fields (projection), PR check, evidence zip, work ledger, queue item, reports JSON.

## Dataset lifecycle

Test fixtures named in skill + `environment.testData`. Pins on TestAsset versions. TTL on evidence objects (default 90d, project override). Stale = fingerprint mismatch. Audit `qa_audit`.
