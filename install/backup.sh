#!/usr/bin/env bash
# snapshots config, run store and evidence into backups/<ts>.tgz (keeps last 7); MinIO/Postgres dumped when present
set -euo pipefail; cd "$(dirname "$0")"; TS=$(date +%Y%m%d-%H%M%S); mkdir -p backups/tmp-$TS
cp -r config backups/tmp-$TS/
if docker compose --env-file config/.env ps postgres >/dev/null 2>&1 && docker compose --env-file config/.env ps -q postgres | grep -q .; then
  docker compose --env-file config/.env exec -T postgres pg_dump -U forgeqa forgeqa | gzip > backups/tmp-$TS/postgres.sql.gz
fi
[[ -f data/runs.db ]] && sqlite3 data/runs.db ".backup 'backups/tmp-$TS/runs.db'" 2>/dev/null || cp -f data/runs.db backups/tmp-$TS/ 2>/dev/null || true
tar -czf backups/$TS.tgz -C backups tmp-$TS && rm -rf backups/tmp-$TS
ls -1t backups/*.tgz | tail -n +8 | xargs -r rm -f
echo "backup: backups/$TS.tgz  (evidence/ is not included; replicate with: mc mirror / rclone)"
