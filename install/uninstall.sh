#!/usr/bin/env bash
# usage: ./uninstall.sh [--purge]   (--purge deletes data/ and evidence/)
set -euo pipefail; cd "$(dirname "$0")"
systemctl stop forge-qa 2>/dev/null || true; systemctl disable forge-qa 2>/dev/null || true; rm -f /etc/systemd/system/forge-qa.service; systemctl daemon-reload
docker compose --env-file config/.env down -v --remove-orphans 2>/dev/null || true
docker ps -aq --filter label=forge.qa.sandbox=true | xargs -r docker rm -f
if [[ "${1:-}" == "--purge" ]]; then read -r -p "Delete ALL data and evidence in $(pwd)? type YES: " c; [[ "$c" == "YES" ]] && { cd ..; rm -rf "$(pwd)/$(basename "$OLDPWD")"; echo purged; }; else echo "removed service and containers; data/ evidence/ config/ kept"; fi
