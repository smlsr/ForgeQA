#!/bin/sh
# Creates the evidence bucket on the compose MinIO. Safe to run again: mc mb
# --ignore-existing succeeds when the bucket is already there. The credentials
# are the local-only ones of docker-compose.yml.
set -eu

endpoint="${MINIO_ENDPOINT:-http://minio:9000}"
bucket="${QA_EVIDENCE_BUCKET:-forge-qa-evidence}"
export MC_CONFIG_DIR="${MC_CONFIG_DIR:-/tmp/mc}"
mc="${MC_BIN:-/opt/bitnami/minio-client/bin/mc}"

"$mc" alias set local "$endpoint" "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null
"$mc" mb --ignore-existing "local/$bucket"
echo "minio-init: bucket $bucket ready"
