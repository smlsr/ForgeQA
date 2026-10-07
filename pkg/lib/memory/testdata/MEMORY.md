# QA MEMORY — humanifyos-voice (rendered by forge-qa; edit here when sync: both, or in the console)

## overview
- Go monorepo; `cmd/addi` is the translation server, `cmd/logger` is the structured log/metrics collector; both deploy as separate services. [human]

## build_run
- Build: `make build`; run locally with `GCP_PROJECT_ID=addi-dev-2cf1 SECRET_NAME=addi_server_test ./run.sh -forcelocal`; wait ~30 s before dialing. [human]
- `cmd/logger` runs with `go run ./cmd/logger --config configs/logger.local.yaml`; health at `:9102/healthz`. [clarification, HOS-77]

## test_commands
- Unit/integration: `gotestsum --format testname ./...` (JUnit via `--junitfile`). Coverage: `go test -coverprofile=coverage.out ./...`. [human]
- Voice E2E: `AutomatedSIP/twoway` per e2e/RUNNING.md; only when the ticket touches the voice path. [human]

## environments
- `staging` is shared — never run k6/ZAP against it (see do_not). `preview` is per-PR at `https://pr-{pr}.preview.hos.ttec.internal`. [human]

## services_topology
- `cmd/logger` consumes Kafka topic `hos.logs.raw`, writes to Loki and Prometheus remote-write; correlation id header `X-Request-Id` propagates to log field `req_id`. [clarification, HOS-77]

## data_and_fixtures
- Synthetic order/customer datasets: `fixtures/qa/datasets/orders-baseline.json` (seed 20260917). No production recordings, ever. [human]

## conventions
- Tests live beside packages (`*_test.go`); `@ac AC-n` and `@area <slug>` comments map tests to ACs/areas. [human]

## known_flakes
- `TestSIPReinviteRace` fails ~30% under gVisor; quarantined, tracked in HOS-61. [run_learning, proposed → confirmed]

## glossary
- "leg" = one SIP session of a two-leg call; "route" = SIP dest user selecting no-DB config. [human]

## decisions
- Translation exact-match assertions are disallowed; use ContainsAnyI/RegexMatch (ASR variance). [decision, HOS-42]

## qa_answers
- Q: How are logger metrics exposed? A: Prometheus at `:9102/metrics`; counters `logger_events_total{topic,status}`. [clarification, HOS-77]

## voice
- Default route for ES caller ↔ EN agent: `12345-deepl`; channel mapping caller=left/agent=right (unconfirmed). [human]

## do_not
- Do not run perf/security tools against `staging`. Do not edit `XServer/**`. Do not assert `dtmf_count` on routes without DTMF in the WAV. [human]
