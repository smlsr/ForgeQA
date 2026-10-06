# INSTALL.md — stand-up automation (vFINAL-3)

Goal: a new Linux server or cloud project runs FORGE-QA with one command and reaches a green
`forge-qa doctor`. Reference scripts from the previous iteration are in `install/` (written for the
earlier Bun runtime — the I-tickets re-target them to the Go binaries and are normative).

## Modes
| mode | what runs | when |
|---|---|---|
| `all-in-one` | one container `forge-qa:latest` running `forge-qa serve --all` (api + worker + poller + embedded console) + sidecars postgres:16, minio, redis, dapr, otel-collector via compose | single Linux box, POC, small team |
| `compose` | separate containers qa-api, qa-worker (N), qa-poller, qa-console, postgres, minio, redis, dapr placement + sidecars, otel-collector | one server, more load |
| `k8s` | Helm chart `deploy/helm/forge-qa` (Deployments, HPA for worker, Jobs for skills when sandbox=k8s-job, ExternalSecrets, Ingress) | cluster |
| `gcp` | Terraform `deploy/terraform/gcp`: Cloud Run (api, poller) + GKE Autopilot or Cloud Run Jobs (worker/sandboxes) + Cloud SQL Postgres + GCS + Pub/Sub (Dapr component) + Memorystore + Secret Manager + Artifact Registry + OTel collector | production |
| `cli-local` | `forge-qa run --local` uses embedded Postgres (fergusstrange/embedded-postgres) + fs evidence + docker sandbox | developer laptop, CI job |

## `install.sh` (I-001)
`curl -fsSL https://…/install.sh | sudo bash -s -- --mode all-in-one --domain qa.example.com --admin-email …`
Steps: detect OS (Ubuntu 22/24, Debian 12, RHEL 9), install docker + compose plugin if missing,
create `/opt/forge-qa/{compose,data,evidence,backups}`, write `.env` from flags/prompts (generates
vault master key + minio creds; prints nothing secret), pull pinned images (`versions.yaml`),
`docker compose up -d`, wait for `/readyz`, run `install-schema.sh` and `seed-dev.sh --minimal`,
create first tenant + admin API key (printed once), print console URL. Idempotent re-run = upgrade
check. `--dry-run` prints the plan. Exit codes documented.

## Companion scripts
- `upgrade.sh` — pull new tag, backup, migrate (`install-schema.sh` idempotent), restart, verify `/readyz`, rollback on failure.
- `backup.sh` — `pg_dump` + evidence rsync/`mc mirror` to `--dest`; retention; restore instructions.
- `uninstall.sh` — stop, optional purge of data with explicit `--purge` confirmation.
- `systemd/forge-qa.service` — `docker compose up` unit with restart policy; `forge-qa doctor` ExecStartPost.
- `cloud-init/forge-qa.yaml` — user-data that runs `install.sh` on first boot (GCE/EC2/Hetzner).
- `deploy/terraform/gcp/*` — variables for project, region, domain, sizes; outputs URLs; state bucket.
- `deploy/helm/forge-qa/` — values.yaml with every CONFIG-KEYS env, secretRefs via ExternalSecrets.

## `forge-qa doctor`
Checks: DB reachable + schema version, bus publish/subscribe roundtrip, object store put/get,
vault decrypt, UnpackToken mode, model route probe, connectors probe, sandbox kind works
(docker `hello-world`), console served, `/readyz` 200. Prints a table; exit non-zero on failure.

## CI-tested (I-004)
GitHub Actions / Bitbucket Pipelines job spins a clean Ubuntu VM (or docker-in-docker), runs
`install.sh --mode all-in-one --non-interactive`, then the system-works gate
(`FORGEQA/plan/CURSOR_PLAN.md`), then `uninstall.sh --purge`.
