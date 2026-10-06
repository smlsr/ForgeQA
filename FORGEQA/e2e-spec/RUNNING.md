# Running ADDI E2E (`twoway`)

## Prerequisites

- Go toolchain matching the repo (CI uses Go 1.25.x in Cloud Build)
- ADDI secrets / ADC for vendor APIs and GCS (`gcloud auth application-default login`)
- For full assertions: writable/readable artifact bucket (GCS or local `disk`)
- UDP ports for SIP/RTP (server `:5060`, twoway `-listen`, dynamic RTP)

## CLI flags (`AutomatedSIP/twoway/main.go`)

| Flag | Required | Default | Description |
|------|----------|---------|-------------|
| `-dest` | **yes** | — | Destination SIP URI |
| `-wav` | recommended | — | WAV to play after answer |
| `-listen` | no | `:5080` | Local SIP listen for ADDI callback |
| `-out` | no | `output` | Recording filename prefix |
| `-bucket` | for full test | — | GCS bucket name, or `disk` |
| `-template` | for full test | — | Template JSON (cwd = `AutomatedSIP/twoway`) |
| `-gotest` | no | `false` | Emit gotestsum JSONL events |

Missing `-bucket` or `-template` → connectivity-only run (warns, skips assertions).

### Storage: `-bucket`

| Value | Behavior |
|-------|----------|
| `addi-dev-tests` (or any GCS name) | Read artifacts via GCS ADC |
| `disk` | Read from repo-relative `data/buckets/` (from twoway cwd: `../../data/buckets`) |

**Not supported:** `disk:/custom/path`. Docs that mention `disk:/…` are wrong;
use exact `disk` and ensure `data/buckets` exists and is writable by the server.

Server-side `-disk` / `--forcelocal` alone does **not** guarantee offline
artifact writes; transcription profile storage still targets GCS unless the
loaded profile / publish path is configured for disk. Prefer GCS
`addi-dev-tests` for local full tests unless you know your load profiles write
to `data/buckets`.

## Start ADDI (no-DB e2e mode)

CI (`cloudbuild_e2e.yaml`) runs:

```bash
./Translator --debug=true --nolog=false --forcelocal
```

Local equivalent (repo root):

```bash
GCP_PROJECT_ID=addi-dev-2cf1 SECRET_NAME=addi_server_test ./run.sh -forcelocal
```

No-DB mode loads hardcoded `XServer/XServer_Load_*.go` config. Feature flags
and profiles must be set there — DB/API config changes do not affect e2e.

Scoring artifacts (`*_qa.json`, `*_score.json`) require `qa_scoring` /
`translation_scoring` (or equivalent) enabled on `test_client` in
`XServer_Load_Clients.go`. Every e2e route resolves through `test_subclient` →
`test_client`.

Wait ~30s after start before dialing.

## Single test

```bash
cd AutomatedSIP/twoway
go build -o twoway .
# optional: go install gotest.tools/gotestsum@latest

./twoway \
  -dest sip:12345@127.0.0.1:5060 \
  -listen 127.0.0.1:5080 \
  -wav ../../test_files/test01_20s.wav \
  -bucket addi-dev-tests \
  -template test01_20s.json
```

With JUnit via gotestsum:

```bash
gotestsum --format standard-verbose --junitfile ../../e2e-report-test01.xml \
  --raw-command -- ./twoway \
  -gotest \
  -listen :5081 \
  -out output_test01 \
  -dest sip:12345@127.0.0.1:5060 \
  -wav ../../test_files/test01_20s.wav \
  -bucket addi-dev-tests \
  -template test01_20s.json
```

WSL2 tip: bind an explicit host IP on `-listen` (NAT), e.g. `127.0.0.1:5080`.

## Local parallel suite

From `AutomatedSIP/twoway` (with server already up):

```bash
./runtest_parallel.sh
# or
BUCKET=disk ./runtest_parallel.sh
```

Uses distinct `-listen` ports per case. See [SUITE.md](SUITE.md) for which
tests this script enables (may differ from CI).

## CI / PR gate suite

1. GitHub Actions `.github/workflows/pr_gate.yaml` submits
   `CICD_Testing/cloudbuild_e2e.yaml`.
2. Cloud Build builds Translator + `twoway`, starts server, runs
   `CICD_Testing/run_e2e_tests.sh`.
3. JUnit files `e2e-report-*.xml` are renamed `{BUILD_ID}-…` and uploaded to
   `gs://addi-dev-test-reports/`.
4. Actions downloads and publishes the “E2E Test Results” check.

Substitution defaults:

- `_BUCKET=addi-dev-tests`
- `_REPORT_BUCKET=addi-dev-test-reports`

`run_e2e_tests.sh` assumes `/workspace` paths (Cloud Build layout).

## Root helper (stale)

`run_e2e_local.sh` only runs Tests 1–4 sequentially. Prefer
`runtest_parallel.sh` or invoking `twoway` directly.

## After the call: timing

`WatchForStats` polls every **5s** for up to **480s** for `<tid>_stats.json`,
then loads transcript, QA, and score. Long calls (e.g. ~397s Google ASR) need
that window.

## Debugging failures

1. Assertion name / TRACE in gotestsum or JUnit (`Have:` / `Expected:`).
2. `templateload` failures → missing bucket object (often scoring flags / publish).
3. Cloud Build `translator.log` for the transaction id.
4. Report: `gsutil cp gs://addi-dev-test-reports/<BUILD_ID>-e2e-report-*.xml .`

More CI notes: `.github/workflows/README.md` → “Debugging e2e failures”.
