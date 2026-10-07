# forge-qa — install automation (local Linux server or cloud)

Everything here stands up the **standalone** QA Agent. In Forge, the agent is deployed by `forge-infra` (group `5-apps`, chart wiring in Q-043); nothing here is needed.

## Prerequisites
- Linux x86_64/aarch64 (Ubuntu 22.04/24.04, Debian 12, RHEL 9 family); root; outbound internet.
- 8 GiB RAM / 40 GB disk minimum (all-in-one); 16 GiB / 200 GB recommended for compose with parallel Playwright/voice runs.
- Externals you must own: a Jira service user + API token, a GitHub token or App, and an OpenAI-compatible model endpoint (Bifrost, vLLM, or the bundled Ollama profile on a GPU box).
- Images `ghcr.io/ttec/forge-qa*` are produced by the Q-043/Q-047 builds; point `--version` at a released tag.

## One server (recommended first install)
```
git clone https://github.com/ttec/forge.git && cd forge/install
sudo ./install.sh                                  # all-in-one: one container, SQLite, fs evidence, embedded console, pollers, no inbound ports
sudo ./install.sh --mode compose --with temporal    # Postgres + MinIO + console (+ Temporal/Bifrost/Ollama profiles)
sudo ./install.sh --mode compose --domain qa.example.com --tls   # public HTTPS via Caddy for Jira/GitHub webhooks
```
The installer: preflight → Docker → interactive (or `--non-interactive` from env) config → `config/forge-qa.yaml` + `config/.env` → systemd unit `forge-qa` → pull → start → `forge-qa doctor` → prints console URL and admin token.
Lifecycle: `systemctl status|restart forge-qa`, `/opt/forge-qa/upgrade.sh 1.1.0`, `/opt/forge-qa/backup.sh`, `/opt/forge-qa/uninstall.sh [--purge]`.

## Cloud VM
- **GCP:** `cd cloud/gcp && cp terraform.tfvars.example terraform.tfvars && terraform init && terraform apply` — creates IP, firewall, Ubuntu 24.04 VM; cloud-init runs `install.sh` non-interactively; outputs the console URL.
- **Any other provider / on-prem hypervisor:** pass `cloud/cloud-init/forge-qa.yaml` (with values substituted) as user-data.
- **Kubernetes:** `sudo ./install.sh --mode k8s [--kubeconfig ~/.kube/config] --domain qa.example.com --tls` — single-node k3s if no kubeconfig, then Helm chart with `k8s/values.yaml`; sandboxes run as Jobs (set `sandbox.runtimeClassName: gvisor` when the cluster has it).

## After install
1. In each repo: `forge-qa init` → `.forge/qa/*` (or copy `examples/.forge/qa`).
2. Jira: `docker exec forge-qa forge-qa doctor --jira-fields` prints/creates the custom fields; add the Automation rule for `Ready for QA → POST /intake/jira` only if you enabled webhooks (pollers work without it).
3. Open the console → Config → Integrations → Test connection for Jira, GitHub, model, evidence, E2E, TTS.
4. Run the fixture: `docker exec forge-qa forge-qa run HOS-1 --dry-run`.

## What is *not* automated
Creating the Jira service user, the GitHub App, the model-vendor accounts, DNS delegation for `--domain`, and the E2E/SIP environment — the installer prints exact values for each where it can (`forge-qa doctor` and `EXTERNAL-CHECKLIST` at the end of the run).
