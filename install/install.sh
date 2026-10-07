#!/usr/bin/env bash
# forge-qa installer — local Linux server or cloud VM (Ubuntu 22.04/24.04, Debian 12, RHEL 9 family)
# Modes:  all-in-one (default; one container, SQLite, fs evidence, embedded console)
#         compose    (Postgres + MinIO + console + optional Temporal/Bifrost/Ollama)
#         k8s        (single-node k3s + Helm chart; or use an existing cluster with --kubeconfig)
# Usage:  sudo ./install.sh [--mode all-in-one|compose|k8s] [--dir /opt/forge-qa] [--version 1.0.0]
#                           [--port 8080] [--domain qa.example.com] [--tls] [--non-interactive] [--with temporal,bifrost,ollama]
set -euo pipefail

MODE="all-in-one"; DIR="/opt/forge-qa"; VERSION="${FORGE_QA_VERSION:-latest}"; PORT=8080; DOMAIN=""; TLS=0; NONINT=0; WITH=""; KUBECONFIG_PATH=""
IMAGE_AIO="ghcr.io/ttec/forge-qa"          # built by Q-047 (tag: <version>-all-in-one)
IMAGE_AGENT="ghcr.io/ttec/forge-qa-agent"  # built by Q-043
IMAGE_CONSOLE="ghcr.io/ttec/forge-qa-console"
while [[ $# -gt 0 ]]; do case "$1" in
  --mode) MODE="$2"; shift 2;; --dir) DIR="$2"; shift 2;; --version) VERSION="$2"; shift 2;; --port) PORT="$2"; shift 2;;
  --domain) DOMAIN="$2"; shift 2;; --tls) TLS=1; shift;; --non-interactive) NONINT=1; shift;; --with) WITH="$2"; shift 2;;
  --kubeconfig) KUBECONFIG_PATH="$2"; shift 2;; -h|--help) sed -n 2,8p "$0"; exit 0;; *) echo "unknown arg $1"; exit 2;; esac; done

log(){ printf '\033[1;34m[forge-qa]\033[0m %s\n' "$*"; }
die(){ printf '\033[1;31m[forge-qa] ERROR:\033[0m %s\n' "$*" >&2; exit 1; }
need_root(){ [[ $EUID -eq 0 ]] || die "run as root (sudo)"; }
ask(){ local var="$1" prompt="$2" def="${3:-}"; if [[ $NONINT -eq 1 ]]; then printf -v "$var" '%s' "${!var:-$def}"; else read -r -p "$prompt [${def}]: " v; printf -v "$var" '%s' "${v:-$def}"; fi; }
rand(){ head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "${1:-32}"; }

preflight(){
  need_root
  . /etc/os-release; log "OS: $PRETTY_NAME  mode: $MODE  dir: $DIR  version: $VERSION"
  [[ "$(uname -m)" =~ x86_64|aarch64 ]] || die "unsupported arch $(uname -m)"
  local mem_gb; mem_gb=$(awk '/MemTotal/ {printf "%d", $2/1024/1024}' /proc/meminfo)
  [[ $mem_gb -ge 8 ]] || log "WARNING: ${mem_gb} GiB RAM; 8+ recommended (16+ for compose mode with Playwright runs)"
  local disk_gb; disk_gb=$(df -BG --output=avail "$(dirname "$DIR")" | tail -1 | tr -dc '0-9')
  [[ $disk_gb -ge 40 ]] || log "WARNING: ${disk_gb} GB free; 40+ recommended for evidence (videos/traces)"
  ss -ltn | awk '{print $4}' | grep -q ":${PORT}$" && die "port ${PORT} already in use"
  command -v curl >/dev/null || (apt-get update -y && apt-get install -y curl) || true
}

install_docker(){
  if command -v docker >/dev/null && docker compose version >/dev/null 2>&1; then log "Docker present: $(docker --version)"; return; fi
  log "installing Docker Engine + compose plugin"
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker
  docker compose version >/dev/null 2>&1 || die "docker compose plugin missing"
}

write_config(){
  mkdir -p "$DIR"/{config,data,evidence,logs,backups}
  if [[ -f "$DIR/config/forge-qa.yaml" ]]; then log "keeping existing $DIR/config/forge-qa.yaml"; return; fi
  ask JIRA_BASE_URL  "Jira base URL (https://you.atlassian.net)"    "${JIRA_BASE_URL:-}"
  ask JIRA_USER      "Jira service user email"                       "${JIRA_USER:-forge-qa@example.com}"
  ask JIRA_TOKEN     "Jira API token (input hidden in logs)"         "${JIRA_TOKEN:-}"
  ask GITHUB_TOKEN   "GitHub token or App private key path"          "${GITHUB_TOKEN:-}"
  ask MODEL_ENDPOINT "OpenAI-compatible model endpoint (Bifrost/vLLM/Ollama)" "${MODEL_ENDPOINT:-http://ollama:11434/v1}"
  ask MODEL_KEY      "Model endpoint key (blank for local)"          "${MODEL_KEY:-}"
  ask MODEL_DEFAULT  "Concrete model for all qa-* logical models"    "${MODEL_DEFAULT:-anthropic/claude-sonnet-4-6}"
  ask PROJECT_KEY    "Jira project key to watch"                     "${PROJECT_KEY:-HOS}"
  ask REPO_URL       "First repo URL"                                "${REPO_URL:-}"
  ask ADMIN_EMAIL    "Console admin email (token login)"             "${ADMIN_EMAIL:-admin@example.com}"
  ADMIN_TOKEN="$(rand 40)"; WEBHOOK_SECRET="$(rand 32)"; MINIO_USER="forgeqa"; MINIO_PASS="$(rand 24)"; PG_PASS="$(rand 24)"
  cat > "$DIR/config/.env" <<ENV
FORGE_QA_VERSION=${VERSION}
FORGE_QA_PORT=${PORT}
FORGE_QA_DIR=${DIR}
FORGE_QA_DOMAIN=${DOMAIN}
FORGE_QA_ADMIN_EMAIL=${ADMIN_EMAIL}
FORGE_QA_ADMIN_TOKEN=${ADMIN_TOKEN}
JIRA_BASE_URL=${JIRA_BASE_URL}
JIRA_USER=${JIRA_USER}
JIRA_TOKEN=${JIRA_TOKEN}
JIRA_WEBHOOK_SECRET=${WEBHOOK_SECRET}
GITHUB_TOKEN=${GITHUB_TOKEN}
GH_WEBHOOK_SECRET=${WEBHOOK_SECRET}
FORGE_QA_MODEL_ENDPOINT=${MODEL_ENDPOINT}
FORGE_QA_MODEL_KEY=${MODEL_KEY}
FORGE_QA_MODEL_DEFAULT=${MODEL_DEFAULT}
POSTGRES_PASSWORD=${PG_PASS}
MINIO_ROOT_USER=${MINIO_USER}
MINIO_ROOT_PASSWORD=${MINIO_PASS}
COMPOSE_PROFILES=${WITH//,/,}
ENV
  chmod 600 "$DIR/config/.env"
  local store evidence
  if [[ "$MODE" == "all-in-one" ]]; then store='{ kind: sqlite, path: /data/runs.db }'; evidence='{ store: fs, path: /evidence, prefix: qa/, signedUrlTtlMinutes: 720 }'
  else store='{ kind: postgres, urlRef: env:FORGE_QA_DATABASE_URL }'; evidence='{ store: s3, endpoint: http://minio:9000, bucket: forge-qa-evidence, prefix: qa/, authRef: env:MINIO_CREDS, signedUrlTtlMinutes: 720 }'; fi
  cat > "$DIR/config/forge-qa.yaml" <<YAML
# generated by install.sh — edit freely; secrets stay in .env and are referenced with env:
runtime:
  store: ${store}
  temporal: { enabled: $([[ "$WITH" == *temporal* ]] && echo true || echo false), address: temporal:7233 }
  sandbox: { kind: docker, image: ${IMAGE_AGENT}:${VERSION}, resources: { cpu: 4, memGi: 8 }, ttlMinutes: 120, egressAllow: [registry.npmjs.org, proxy.golang.org, pypi.org, files.pythonhosted.org] }
  pollers: { enabled: true, jira: { jql: 'project = ${PROJECT_KEY} AND labels = agent:qa AND status = "Ready for QA"', intervalSec: 15, maxBackoffSec: 120 }, prs: { intervalSec: 60 }, comments: { intervalSec: 30 } }
  webhooks: { enabled: $([[ -n "$DOMAIN" ]] && echo true || echo false), jiraSecretRef: env:JIRA_WEBHOOK_SECRET, githubSecretRef: env:GH_WEBHOOK_SECRET }
  auth: { mode: token, adminEmailRef: env:FORGE_QA_ADMIN_EMAIL, adminTokenRef: env:FORGE_QA_ADMIN_TOKEN }   # switch to oidc later (docs/qa/standalone-install.md)
  console: { embedded: $([[ "$MODE" == "all-in-one" ]] && echo true || echo false), publicUrl: $([[ -n "$DOMAIN" ]] && echo "https://${DOMAIN}" || echo "http://$(hostname -I | awk '{print $1}'):${PORT}") }
tenants:
  - id: default
    name: Default
    jira: { baseUrl: ${JIRA_BASE_URL}, user: ${JIRA_USER}, authRef: env:JIRA_TOKEN }
    scm: [ { kind: github, authRef: env:GITHUB_TOKEN } ]
    evidence: ${evidence}
    models:
      endpoint: ${MODEL_ENDPOINT}
      authRef: env:FORGE_QA_MODEL_KEY
      logical: { qa-planner-200k: ${MODEL_DEFAULT}, qa-judge-64k: ${MODEL_DEFAULT}, qa-author-200k: ${MODEL_DEFAULT}, qa-analyst-200k: ${MODEL_DEFAULT}, qa-voice-writer-200k: ${MODEL_DEFAULT}, qa-explorer-200k: ${MODEL_DEFAULT}, qa-researcher-200k: ${MODEL_DEFAULT}, qa-embed: ${MODEL_DEFAULT} }
    projects:
      - key: ${PROJECT_KEY}
        repos: [ "${REPO_URL}" ]
        defaultsFrom: .forge/qa
YAML
  log "wrote $DIR/config/forge-qa.yaml and .env"
}

install_aio(){
  cat > "$DIR/docker-compose.yml" <<YML
services:
  forge-qa:
    image: ${IMAGE_AIO}:\${FORGE_QA_VERSION}-all-in-one
    container_name: forge-qa
    restart: unless-stopped
    command: ["forge-qa", "up", "--config", "/config/forge-qa.yaml", "--port", "8080"]
    env_file: [config/.env]
    ports: ["\${FORGE_QA_PORT}:8080"]
    volumes:
      - ./config:/config
      - ./data:/data
      - ./evidence:/evidence
      - ./logs:/logs
      - /var/run/docker.sock:/var/run/docker.sock      # sandbox containers (sibling); remove for --sandbox host
    healthcheck: { test: ["CMD", "curl", "-fsS", "http://localhost:8080/health"], interval: 15s, timeout: 5s, retries: 20 }
YML
  [[ $TLS -eq 1 && -n "$DOMAIN" ]] && add_caddy
}

install_compose(){
  cp "$(dirname "$0")/docker-compose.qa.yml" "$DIR/docker-compose.yml"
  [[ $TLS -eq 1 && -n "$DOMAIN" ]] && add_caddy
}

add_caddy(){
  cat >> "$DIR/docker-compose.yml" <<YML
  caddy:
    image: caddy:2
    restart: unless-stopped
    ports: ["80:80", "443:443"]
    volumes: ["./config/Caddyfile:/etc/caddy/Caddyfile", "./data/caddy:/data"]
YML
  local upstream="forge-qa:8080"; [[ "$MODE" == "compose" ]] && upstream="qa-console:3000"
  cat > "$DIR/config/Caddyfile" <<CADDY
${DOMAIN} {
  reverse_proxy ${upstream}
  handle_path /intake/* { reverse_proxy qa-agent:8080 }
}
CADDY
  log "TLS via Caddy (Let's Encrypt) for ${DOMAIN}; ports 80/443 must be reachable"
}

install_systemd(){
  sed "s#__DIR__#${DIR}#g" "$(dirname "$0")/systemd/forge-qa.service" > /etc/systemd/system/forge-qa.service
  systemctl daemon-reload; systemctl enable forge-qa
}

start_and_verify(){
  log "pulling images"; (cd "$DIR" && docker compose --env-file config/.env pull)
  log "starting"; systemctl start forge-qa
  local i; for i in $(seq 1 60); do curl -fsS "http://localhost:${PORT}/health" >/dev/null 2>&1 && break; sleep 3; done
  curl -fsS "http://localhost:${PORT}/health" >/dev/null || { journalctl -u forge-qa -n 50 --no-pager; die "service did not become healthy"; }
  log "running forge-qa doctor"; docker exec forge-qa forge-qa doctor --standalone || log "doctor reported issues above (Jira/GitHub/model connectivity) — fix in $DIR/config and run: systemctl restart forge-qa"
  . "$DIR/config/.env"
  cat <<DONE

  forge-qa is up.
  Console:   ${FORGE_QA_DOMAIN:+https://${FORGE_QA_DOMAIN}}${FORGE_QA_DOMAIN:-http://$(hostname -I | awk '{print $1}'):${PORT}}
  API:       .../openapi.json     Health: .../health
  Admin:     ${ADMIN_EMAIL}  token: see ${DIR}/config/.env (FORGE_QA_ADMIN_TOKEN)
  Webhooks:  Jira → .../intake/jira   GitHub → .../intake/github   (secret in .env; pollers are on regardless)
  Next:      forge-qa init in each repo (.forge/qa/*), create Jira custom fields: docker exec forge-qa forge-qa doctor --jira-fields
  Manage:    systemctl status|restart forge-qa   ·  ${DIR}/upgrade.sh <version>  ·  ${DIR}/backup.sh  ·  ${DIR}/uninstall.sh
DONE
}

install_k8s(){
  if [[ -z "$KUBECONFIG_PATH" ]]; then
    command -v k3s >/dev/null || { log "installing k3s (single node)"; curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="--disable traefik" sh -; }
    export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
  else export KUBECONFIG="$KUBECONFIG_PATH"; fi
  command -v helm >/dev/null || curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
  write_config
  kubectl create namespace forge-qa --dry-run=client -o yaml | kubectl apply -f -
  kubectl -n forge-qa create secret generic forge-qa-env --from-env-file="$DIR/config/.env" --dry-run=client -o yaml | kubectl apply -f -
  kubectl -n forge-qa create configmap forge-qa-config --from-file="$DIR/config/forge-qa.yaml" --dry-run=client -o yaml | kubectl apply -f -
  helm upgrade --install forge-qa oci://ghcr.io/ttec/charts/forge-qa --version "$VERSION" -n forge-qa \
    -f "$(dirname "$0")/k8s/values.yaml" --set image.tag="$VERSION" --set ingress.host="$DOMAIN" --set ingress.tls="$([[ $TLS -eq 1 ]] && echo true || echo false)" --wait --timeout 15m
  kubectl -n forge-qa rollout status deploy/forge-qa-agent
  log "k8s install complete: kubectl -n forge-qa get pods; console via ingress host ${DOMAIN:-<port-forward svc/forge-qa-console 3000>}"
}

main(){
  preflight
  case "$MODE" in
    all-in-one) install_docker; write_config; install_aio; install_systemd; start_and_verify;;
    compose)    install_docker; write_config; install_compose; install_systemd; start_and_verify;;
    k8s)        install_k8s;;
    *) die "unknown mode $MODE";;
  esac
  cp "$(dirname "$0")"/{upgrade.sh,backup.sh,uninstall.sh} "$DIR"/ 2>/dev/null || true; chmod +x "$DIR"/*.sh 2>/dev/null || true
}
main "$@"
