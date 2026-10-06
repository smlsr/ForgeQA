from common import *

TICKETS = []
A = TICKETS.append

A(T("I-001", "CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/jira/export", "backend", ["cli"],
  why="Engineers and CI need the whole product from a terminal: start runs and phases, gate a pasted ticket, review and accept steps, answer questions, manage memory, skills, strategies and the library, run integrity locally as a pre-commit, export bundles, diagnose an install and bootstrap Jira — with JSON output for scripts and API-key auth for pipelines.",
  what="Create `cmd/qa-cli` (binary `forge-qa`, cobra + viper; config precedence flags > env (FORGE_QA_URL, FORGE_QA_API_KEY, FORGE_QA_PROJECT) > `~/.forge-qa/config.yaml` > `./forge-qa.yaml`; `--output json|table`; `--project`; exit codes 0 ok / 1 error / 2 verdict fail / 3 risk / 4 awaiting): commands `run <ticket> [--mode] [--from S09] [--ref] [--wait] [--allow-costly]`, `phase A|B|C <ticket>`, `gate <file|->` (local parse + structural gate without a server, and `--remote` to POST a ticket), `ticket new|link|show`, `steps show|comment|rework \"…\"|accept|reject|diff <rev1> <rev2>`, `answer <clarificationId> <n> \"…\"`, `approve <approvalId> [--reject --reason]`, `enable|disable <kind> <ticket>`, `runs list|show|watch (SSE)|cancel|resume|export --zip`, `outputs show <run> <kind>|reapply <run>`, `queue work|manual [list|accept|reject|submit]`, `memory list|add|confirm|reject|render|import`, `scout run|show|apply`, `skills list|catalog|enable|disable|pin|import|selftest <key>|manifest`, `strategies list|show|put|proposals [approve|reject]|propose \"…\"`, `library list|search|approve|retire`, `datasets list|generate|download`, `voice scenarios|compile|run|replay|promote|routes`, `areas`, `regression plans|run`, `schedules`, `config get|put|revisions|rollback|sync`, `secrets set|list|delete`, `connectors list|add|probe`, `api-keys create|revoke`, `integrity [--staged] [--scope]` (local, uses pkg/lib/integrity with the repo's qa.yaml), `doctor` (spec/INSTALL.md checks), `jira setup --project <key> [--apply]`, `serve` (I-002), `version`, shell completion. Every remote command uses the generated Go client from OpenAPI (`pkg/client` generated with oapi-codegen, checked in with drift test). Man-page style help with examples on every command.",
  acs=[
    ac(1, "happy", "Given a running compose stack seeded with fixtures and FORGE_QA_API_KEY set, when `forge-qa run HOS-1 --wait --output json`, then it starts the run, streams stage events to stderr, waits for run.finished and prints the verdict JSON with exit code 0 for pass, 2 for fail, 3 for risk."),
    ac(2, "happy", "Given examples/pasted-ticket.md, when `forge-qa gate examples/pasted-ticket.md`, then the structural gate runs locally without a server and prints the missing list (empty for the example) with exit 0; `forge-qa gate --remote` POSTs and prints the ref."),
    ac(3, "negative", "Given a repo with a staged change deleting a test, when `forge-qa integrity --staged`, then it exits 1 listing test_removed with the test name (usable as a pre-commit hook)."),
    ac(4, "edge", "Given `forge-qa steps rework <id> \"add the ES locale to AC-2\" --scope AC-2 --wait`, when run, then it POSTs the rework, waits for the new revision event and prints the diff summary; without a server it fails fast with a connection error naming FORGE_QA_URL."),
    ac(5, "edge", "Given `forge-qa doctor` against a stack with the bus down, when run, then the table shows bus FAIL with the error and exit 1; with all ok, exit 0."),
    ac(6, "happy", "Given `go test ./cmd/qa-cli/... ./pkg/client/...`, when run, then every command has a unit test against an httptest server (golden output for table and json), config precedence, exit codes, completion and the client drift test pass."),
  ],
  services=["cmd/qa-cli", "pkg/client"],
  apiContract="consumes the full API; generated client from /openapi.json",
  configKeys=["FORGE_QA_URL", "FORGE_QA_API_KEY", "FORGE_QA_PROJECT"],
  vendors=["cobra", "viper", "oapi-codegen"],
  blockedBy=["A-024", "P-009", "W-018"], labels=["wave:2"], priority="Highest",
  links=[INSTALL, OPENAPI_EXT],
))

A(T("I-002", "All-in-one: serve --all with embedded console, images, compose, release", "backend", ["install"],
  why="A single Linux box or a laptop must run the whole product with one process or one compose command: API, worker and poller in-process, the console embedded in the binary, pinned images for everything else, and a release process that tags the repo-wide version and publishes images so installers have something to pull.",
  what="Add `forge-qa serve --all|--api|--worker|--poller` in cmd/qa-cli wiring the three processes' run loops in one Go process (shared DB pool, in-process bus fan-out still via Dapr sidecar; when `--bus inprocess` is set for dev/all-in-one, use an in-memory bus implementation of pkg/lib/bus with the same semantics incl. dedupe and redelivery), embedded console via `go:embed apps/web/console/dist` served at `/` with SPA fallback and correct caching headers, `/readyz` aggregated; `run --local` uses `fergusstrange/embedded-postgres` + fs object store + docker sandbox + inprocess bus for one-off CLI runs (writes to ~/.forge-qa/local). Images: `images/qa-api`, `qa-worker`, `qa-poller`, `qa-console` (nginx static), `forge-qa` (all-in-one, includes twoway mock, docker CLI for sandbox via socket mount) — multi-stage, non-root, SBOM (syft) attached, signed (cosign) in CI; compose files: `deploy/compose/docker-compose.yml` (full: separate processes + postgres, minio, redis, dapr placement + sidecars, otel-collector, unpack-stub) and `docker-compose.all-in-one.yml` (forge-qa + postgres + minio + redis + otel-collector); `make release VERSION=x.y.z` bumps VERSION, tags, builds and pushes images with the version and `latest`, generates CHANGELOG.md from merged tickets' release notes (C-011 changelog for the repo itself), and writes `versions.yaml` digests. Console served by the API in all-in-one shares the same origin (no CORS).",
  acs=[
    ac(1, "happy", "Given `docker compose -f deploy/compose/docker-compose.all-in-one.yml up`, when the stack is healthy, then GET http://localhost:8080/ serves the console (200 HTML with the app shell), /readyz is 200, and `forge-qa run HOS-1 --wait` completes a fixture run end to end (worker and poller in-process)."),
    ac(2, "happy", "Given `forge-qa run --local examples/pasted-ticket.md --phase A`, when run on a machine with docker, then embedded Postgres starts, the gate runs, the bundle is written under ~/.forge-qa/local and the process exits with the gate result code, leaving no containers behind."),
    ac(3, "edge", "Given the in-process bus with a handler that fails once, when an event is published, then it is redelivered and deduped exactly like the Dapr path (shared test suite from P-010 runs against both implementations)."),
    ac(4, "negative", "Given `make release VERSION=0.2.0` on a dirty tree, when run, then it refuses; on a clean tree it tags v0.2.0, builds all five images, signs them, and versions.yaml gains their digests (dry-run mode asserts the command plan)."),
    ac(5, "happy", "Given `go test ./cmd/qa-cli/... -run Serve|Local` and the image smoke tests, when run, then serve modes, SPA fallback, readiness aggregation, local mode lifecycle and image non-root/SBOM checks pass."),
  ],
  services=["cmd/qa-cli", "images", "deploy/compose", "Makefile"],
  apiContract="serves console at / in all-in-one; no API change",
  configKeys=["QA_MODE"], vendors=["embedded-postgres", "syft", "cosign"],
  blockedBy=["I-001", "U-013", "C-007", "K-013"], labels=["wave:3"], priority="Highest",
  links=[INSTALL],
))

A(T("I-003", "install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re-target)", "backend", ["install"],
  why="Standing the product up on a fresh Linux server or a cloud VM must be one command with sensible prompts, idempotent re-runs, safe upgrades with backups and a clean uninstall. The previous scripts targeted a different runtime; they must be re-written for the Go binaries and images with a doctor check at the end.",
  what="Rewrite `scripts/install.sh` per spec/INSTALL.md: flags `--mode all-in-one|compose|k8s`, `--domain`, `--admin-email`, `--non-interactive`, `--dry-run`, `--version`; OS detection (Ubuntu 22/24, Debian 12, RHEL 9), docker + compose plugin install if missing, `/opt/forge-qa/{compose,data,evidence,backups}` layout, `.env` generation (vault master key, minio creds, api secrets — printed never; stored 0600), image pulls by digest from versions.yaml, compose up, wait `/readyz`, `install-schema.sh`, `seed-dev.sh --minimal`, first tenant + admin API key printed once, optional Caddy/nginx TLS with the domain (Let's Encrypt), print console URL and next steps; exit codes documented; re-run = upgrade check. `upgrade.sh` (pull new digests, backup, migrate, restart, verify, rollback on failed readyz), `backup.sh` (`pg_dump` + evidence `mc mirror`/rsync to `--dest`, retention N, `--restore` mode), `uninstall.sh` (stop, `--purge` with typed confirmation), `systemd/forge-qa.service` (compose unit, Restart=always, `ExecStartPost=forge-qa doctor`), `cloud/cloud-init/forge-qa.yaml` (user-data running install.sh non-interactively with metadata-supplied flags), `install/README.md` with a 5-minute quick start and a troubleshooting table. Shell tests with bats for argument parsing and dry-run plans; a CI job runs the real installer in a clean Ubuntu container (I-007).",
  acs=[
    ac(1, "happy", "Given a clean Ubuntu 24.04 VM with sudo, when `curl … | sudo bash -s -- --mode all-in-one --non-interactive --admin-email a@b.c`, then within 10 minutes /readyz is 200, the console URL is printed, an admin API key is printed once, and `forge-qa doctor` exits 0."),
    ac(2, "edge", "Given the installer is run a second time, when it detects the existing install, then it performs the upgrade path (no data loss: seeded project still present) and exits 0."),
    ac(3, "happy", "Given `backup.sh --dest /mnt/b`, when run, then a timestamped folder with the pg_dump and the evidence mirror exists; `backup.sh --restore <folder>` on a fresh install restores the projects and artifacts (verified by GET /v1/projects and an artifact download)."),
    ac(4, "negative", "Given `uninstall.sh --purge` without the typed confirmation, when run, then nothing is deleted and exit 1; with the confirmation, the data directories are removed."),
    ac(5, "happy", "Given `bats scripts/tests/*.bats` and `go test ./scripts/...` (wrapper), when run, then argument parsing, dry-run plans, .env generation (no secrets printed), exit codes and the systemd/cloud-init templates render correctly."),
  ],
  services=["scripts", "install", "deploy/systemd", "deploy/cloud-init"],
  apiContract="none", vendors=["docker compose", "Caddy (optional TLS)", "bats"],
  blockedBy=["I-002", "P-006", "P-014"], labels=["wave:3"],
  links=[INSTALL, {"title": "previous scripts (reference)", "url": "install/install.sh"}],
))

A(T("I-004", "Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA", "backend", ["install"],
  why="Teams running Kubernetes need a chart that deploys api, worker and poller with Dapr sidecars, scales workers, runs skill executions as Jobs instead of docker-in-docker, pulls secrets from their secret manager and exposes the console behind an ingress — using the same CONFIG-KEYS as every other mode.",
  what="Create `deploy/helm/forge-qa`: Deployments qa-api (HPA on CPU/RPS), qa-worker (HPA on queue depth via KEDA optional), qa-poller (1 replica, leader election), qa-console (or served by api), Dapr annotations and components (pubsub gcp.pubsub|redis, statestore), otel-collector DaemonSet/Deployment with Datadog exporter values, ExternalSecrets for every secret ref (names from CONFIG-KEYS), ConfigMap from values for env, Ingress (TLS), NetworkPolicies (worker egress only to allow-listed hosts + egress proxy), PodSecurity (non-root, read-only rootfs), PVC for imported skills, Jobs: `install-schema` hook (pre-upgrade), `seed` (optional). `pkg/lib/sandbox/k8sjob`: Sandbox implementation creating a Job per session in namespace `forge-qa-sandbox` with the skill image, workspace PVC (or emptyDir + git clone init container), egress proxy sidecar, resource limits, TTL, log/artifact collection via a shared volume and `kubectl cp`-equivalent API streaming; policy checks identical to docker mode. `helm test` hooks run the system-works gate. Values documented in values.yaml with every CONFIG-KEYS entry.",
  acs=[
    ac(1, "happy", "Given a kind cluster in CI, when `helm install forge-qa deploy/helm/forge-qa -f ci-values.yaml` runs, then all pods become Ready, `helm test` passes the system-works gate (POST /v1/projects 201, POST /v1/runs 202, Q7 404, Q6 absent)."),
    ac(2, "happy", "Given QA_SANDBOX_KIND=k8s-job, when S08 runs the fake harness on the go-service fixture, then a Job is created with the skill image, the write-scope policy denies out-of-scope writes, artifacts are collected, and the Job is deleted after TTL."),
    ac(3, "negative", "Given a NetworkPolicy and a sandbox Job trying to reach example.com, when the request is made, then it is blocked (proxy 403 / policy drop) while proxy.golang.org is reachable."),
    ac(4, "edge", "Given `helm upgrade` with a new image version, when run, then the pre-upgrade hook applies pending migrations idempotently before the rollout and the rollout is healthy."),
    ac(5, "happy", "Given `helm lint`, `helm unittest` (values rendering goldens) and `go test -tags k8s ./pkg/lib/sandbox/k8sjob/...`, when run in CI, then all pass."),
  ],
  services=["deploy/helm/forge-qa", "pkg/lib/sandbox/k8sjob", "ci"],
  apiContract="none", vendors=["Helm", "kind", "KEDA (optional)", "ExternalSecrets", "Dapr on Kubernetes"],
  blockedBy=["I-002", "P-017"], labels=["wave:3"],
  links=[INSTALL, CONFIG],
))

A(T("I-005", "GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, secrets", "backend", ["install"],
  why="Production on GCP must be reproducible from code: managed Postgres, buckets with lifecycle for evidence TTL, Pub/Sub as the Dapr bus, Memorystore for locks/cache, Secret Manager for secret refs, Artifact Registry for images, a collector shipping to Datadog, and the services deployed with least-privilege service accounts.",
  what="Create `deploy/terraform/gcp` (modules: network, sql, storage, pubsub, redis, secrets, registry, runtime): Cloud SQL Postgres 16 (private IP, backups, PITR), GCS buckets (evidence with lifecycle rules matching evidence.ttlDays, tts-cache, bundles) with uniform access, Pub/Sub topics per bus type + subscriptions per consumer (Dapr gcp.pubsub component values emitted), Memorystore Redis (statestore), Secret Manager entries for every `store:` ref used by connectors (created empty; values set out-of-band), Artifact Registry, service accounts per process with IAM (api: sql client + storage object admin on buckets + pubsub publisher; worker: + jobs runner; poller: + pubsub subscriber), runtime option A Cloud Run (api, poller) + GKE Autopilot (worker + sandbox jobs) or option B all on GKE (variable `runtime`), OTel collector on GKE with Datadog exporter (API key from Secret Manager), Cloud Armor + HTTPS LB + managed cert for the console/API domain, Cloud Scheduler not needed (poller schedules). Variables documented (`terraform.tfvars.example`), remote state bucket bootstrap script, `make tf-plan|tf-apply`, outputs (URLs, connection names). Cost note per size (small/medium). CI runs `terraform fmt -check`, `validate`, `tflint` and a `plan` against a sandbox project when credentials exist.",
  acs=[
    ac(1, "happy", "Given valid variables, when `terraform plan` runs, then it plans Cloud SQL, three buckets with lifecycle rules, Pub/Sub topics for every type in BUS_EVENTS.md (a test parses the catalog and compares), Memorystore, Secret Manager secrets for every store: ref in CONFIG-KEYS.md, service accounts with the documented roles and the runtime resources for the selected option."),
    ac(2, "happy", "Given `terraform apply` in the sandbox project (manual CI job), when complete, then the outputs include the API URL and `forge-qa doctor --url <api>` exits 0 after schema install via the Cloud Run job."),
    ac(3, "negative", "Given a service account definition granting roles/owner, when the policy test (OPA/conftest on the plan JSON) runs, then it fails the build (least privilege enforced)."),
    ac(4, "edge", "Given evidence.ttlDays=30 in variables, when the plan renders the evidence bucket, then the lifecycle rule deletes objects at age 30 and the bundles bucket keeps 400 days."),
    ac(5, "happy", "Given `make tf-lint` (fmt, validate, tflint, conftest) and `go test ./deploy/terraform/...` (plan-JSON unit tests for the bus/secret/lifecycle assertions), when run in CI, then they pass."),
  ],
  services=["deploy/terraform/gcp", "Makefile", "ci"],
  apiContract="none", vendors=["Terraform", "Google Cloud (Cloud SQL, GCS, Pub/Sub, Memorystore, Secret Manager, Cloud Run, GKE Autopilot, Artifact Registry)", "conftest"],
  blockedBy=["I-004"], labels=["wave:3"], priority="Medium",
  links=[INSTALL, BUS, CONFIG],
))

A(T("I-006", "CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge-qa ci mode", "backend", ["install"],
  why="Teams that cannot receive webhooks still want Phase C on every PR: their pipeline calls the QA agent, waits for the verdict and fails the build on FAIL. One CLI mode plus three thin CI wrappers make the product work in zero-inbound environments and give every SCM the same experience.",
  what="Add `forge-qa ci` to the CLI: detects the CI environment (Bitbucket/GitHub/GitLab env vars) to find repo, branch, head sha, PR id and ticket key (from branch/title; `--ticket` override), POSTs the run (phase C, ref from CI, trigger ci) with an Idempotency-Key derived from head sha, waits with SSE (timeout `--timeout 60m`), prints a markdown summary to stdout (and to `$GITHUB_STEP_SUMMARY` when present), writes `forge-qa-verdict.json` and downloads the bundle zip when `--artifacts`, exits 0 pass / 2 fail / 3 risk (configurable `--risk-exit 0`); optional `--comment` to upsert the PR comment itself when the server has no SCM connector. Wrappers: `deploy/ci/bitbucket-pipelines-include.yml` (pipe `ttec/forge-qa-pipe` definition + docs), `deploy/ci/github-action/action.yml` (composite; inputs url, api-key, project, ticket, timeout, artifacts; outputs overall, run-url), `deploy/ci/gitlab-ci-template.yml` (job template with artifacts: reports). Examples in examples/ for each. Docs section in INSTALL.md 'zero-inbound mode'.",
  acs=[
    ac(1, "happy", "Given GitHub Actions env vars for a PR on branch feature/HOS-9-x and a fixture server, when `forge-qa ci --artifacts` runs, then it POSTs /v1/runs with ticketRef HOS-9, ref.prUrl and Idempotency-Key, waits, writes forge-qa-verdict.json, appends a markdown summary to $GITHUB_STEP_SUMMARY and exits 0 for the pass fixture."),
    ac(2, "negative", "Given the fixture verdict is fail, when `forge-qa ci` runs, then exit code 2 and the summary shows the failed ACs; with `--risk-exit 0` and a risk verdict, exit 0."),
    ac(3, "edge", "Given the same head sha run twice (pipeline retry), when the second `forge-qa ci` runs, then the Idempotency-Key makes the server return the existing run and the CLI attaches to it instead of starting a new pass."),
    ac(4, "edge", "Given no ticket key in branch or title and no --ticket, when run, then exit 1 with a clear message listing where it looked."),
    ac(5, "happy", "Given `go test ./cmd/qa-cli/... -run CI` and the wrapper tests (action.yml schema, pipeline include lint, gitlab template lint), when run, then all pass."),
  ],
  services=["cmd/qa-cli", "deploy/ci", "examples"],
  apiContract="consumes POST /v1/runs, SSE, bundle export",
  blockedBy=["I-001", "C-003", "C-004", "C-005"], labels=["wave:3"],
  links=[INSTALL, {"title": "action usage", "url": "examples/github-action-usage.yml"}],
))

A(T("I-007", "Installer CI on clean VM, system-works gate script, forge-qa doctor checks", "backend", ["install"],
  why="An installer that is not exercised in CI rots. A job must run the real install on a clean machine, execute the system-works gate from the plan, run the acceptance queries, upgrade, back up, restore and uninstall — and `forge-qa doctor` must be the single diagnostic everyone runs first.",
  what="Add `scripts/system-works.sh` (the gate checks from plan/BUILD_PLAN.md (G2–G8) as executable assertions with an API key: /healthz 200, /readyz 200, POST /v1/projects 201, POST /v1/runs 202, GET /v1/runs/{id} 200 with tok-t1-qa and 404 with tok-t1-loom, fail run absent from /v1/queue/manual, logger fixture run has no playwright/twoway cases (Q8), one qa: label in the Jira mock, parity check placeholder for F-003) printing a table and exiting non-zero on any failure; implement `forge-qa doctor` fully (spec/INSTALL.md list: DB reachable + schema version + RLS enabled, bus roundtrip, object store canary, vault decrypt, UnpackToken mode, model route probe, connectors probe, sandbox kind works (`hello-world`), console served, versions.yaml digests pinned, disk space for evidence, clock skew) with `--json` output; CI workflow `install-e2e`: Ubuntu container/VM → install.sh all-in-one non-interactive → system-works.sh → upgrade.sh (same version, no-op) → backup.sh → uninstall.sh --purge → install again → restore → system-works.sh; nightly schedule plus on changes under scripts/, images/, deploy/. Publish the run time and a badge.",
  acs=[
    ac(1, "happy", "Given the install-e2e workflow on a clean Ubuntu runner, when it runs, then every step passes: install, system-works gate (all rows PASS), upgrade no-op, backup, purge, reinstall, restore and gate again, within 30 minutes."),
    ac(2, "negative", "Given a deliberately broken migration file in a scratch branch, when the workflow runs, then install fails at install-schema with the migration name and the job is red."),
    ac(3, "happy", "Given `forge-qa doctor --json` on a healthy stack, when run, then every check has ok=true with latency; with the object store credentials wrong, then the objstore check is ok=false with the error and exit 1."),
    ac(4, "edge", "Given system-works.sh against a stack where a fail run leaked into the manual queue (simulated by inserting a row), when run, then the Q6 row prints FAIL and the script exits 1."),
    ac(5, "happy", "Given `bats scripts/tests/system-works.bats` and `go test ./cmd/qa-cli/... -run Doctor`, when run, then assertion parsing, exit codes and every doctor check (with fakes) pass."),
  ],
  services=["scripts", "cmd/qa-cli", "ci"],
  apiContract="none",
  blockedBy=["I-003", "E-001"], labels=["wave:4"],
  links=[INSTALL, {"title": "BUILD_PLAN gates G0–G8", "url": "plan/BUILD_PLAN.md"}],
))
