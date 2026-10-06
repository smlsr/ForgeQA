# ADDI E2E Spec Pack (QA Agent)

Verified against code on `dev/1.5.1`. Use this pack to drive a QA agent that
**runs** the existing `twoway` harness and/or **authors** new templates and tools.

## What to read

| Doc | Purpose |
|-----|---------|
| **[RUNNING.md](RUNNING.md)** | How to start the server, build `twoway`, run single/parallel/CI suites |
| **[SCRIPTING.md](SCRIPTING.md)** | Template DSL: sources, locations, operations, artifact field maps |
| **[SUITE.md](SUITE.md)** | Current test catalog, SIP dests, ports, which runners enable which tests |
| **[examples/](examples/)** | Sample artifacts + representative templates |

## Related in-repo sources of truth

| Path | Role |
|------|------|
| `AutomatedSIP/twoway/` | `twoway` CLI + live templates |
| `AutomatedSIP/template/` | Template loader / assertion engine |
| `CICD_Testing/run_e2e_tests.sh` | Cloud Build / PR-gate parallel runner |
| `CICD_Testing/cloudbuild_e2e.yaml` | CI build + server start |
| `CICD_Testing/E2E_TESTS.md` | Suite overview (kept in sync with this pack) |
| `ADDICONFIG/XStats.go` | STATS JSON field names (`XStat*JSON`) |
| `ADDICONFIG/TranscriptionElement.go` | TRANSCRIPT element fields |
| `test_files/` | WAV inputs + sample artifact text dumps |

## Mental model

```
WAV + SIP dest + template JSON
        │
        ▼
   twoway (AutomatedSIP/twoway)
        │  INVITE → ADDI (no-DB Load_* config)
        │  callback ← ADDI
        │  play WAV / DTMF / hangup
        ▼
   bucket artifacts:
     <tid>.json          TRANSCRIPT
     <tid>_stats.json    STATS
     <tid>_qa.json       QA        (needs qa_scoring / translation_scoring)
     <tid>_score.json    SCORE     (same)
        │
        ▼
   template assertions → pass/fail (+ optional gotestsum / JUnit)
```

## Quick start

```bash
# Terminal 1 — ADDI (repo root)
GCP_PROJECT_ID=addi-dev-2cf1 SECRET_NAME=addi_server_test ./run.sh -forcelocal

# Terminal 2 — twoway
cd AutomatedSIP/twoway
go build -o twoway .
./twoway \
  -dest sip:12345@127.0.0.1:5060 \
  -listen 127.0.0.1:5080 \
  -wav ../../test_files/test01_20s.wav \
  -bucket addi-dev-tests \
  -template test01_20s.json
```

See [RUNNING.md](RUNNING.md) for parallel suites, disk storage, and CI.
