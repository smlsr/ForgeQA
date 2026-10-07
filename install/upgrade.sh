#!/usr/bin/env bash
# usage: ./upgrade.sh <version>   (run from the install dir)
set -euo pipefail; cd "$(dirname "$0")"; V="${1:?version}"
./backup.sh
sed -i "s/^FORGE_QA_VERSION=.*/FORGE_QA_VERSION=${V}/" config/.env
docker compose --env-file config/.env pull && systemctl restart forge-qa
for i in $(seq 1 40); do curl -fsS "http://localhost:$(grep FORGE_QA_PORT config/.env | cut -d= -f2)/health" >/dev/null 2>&1 && { echo "upgraded to ${V}"; exit 0; }; sleep 3; done
echo "health check failed after upgrade; rollback: edit config/.env FORGE_QA_VERSION and systemctl restart forge-qa" >&2; exit 1
