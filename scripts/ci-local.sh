#!/usr/bin/env bash
# Runs the CI pipeline locally in a golang:1.23 container with postgres:16 and
# redis:7 beside it, the same image and services as bitbucket-pipelines.yml.
#   scripts/ci-local.sh          run setup-image and `make ci` in the container
#   scripts/ci-local.sh --list   print the ordered steps and exit (no Docker needed)
# The step list comes from `make ci-steps`, so it cannot drift from `make ci`.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

if [ "${1:-}" = "--list" ]; then
  echo "setup-image"
  make -s ci-steps
  exit 0
fi

command -v docker >/dev/null || { echo "ci-local: docker is required" >&2; exit 1; }

image="golang:1.23"
net="ci-local-$$"

cleanup() {
  docker rm -f "$net-postgres" "$net-redis" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker network create "$net" >/dev/null
docker run -d --rm --name "$net-postgres" --network "$net" \
  -e POSTGRES_DB=forgeqa -e POSTGRES_USER=forgeqa -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16 >/dev/null
docker run -d --rm --name "$net-redis" --network "$net" redis:7 >/dev/null

# The repo is mounted at its host path so `docker run -v "$(CURDIR)":/work` in
# mk/docs.mk resolves on the host daemon.
docker run --rm --network "$net" \
  -v "$root:$root" -w "$root" \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$(command -v docker):/usr/local/bin/docker:ro" \
  -e CI=true -e CI_GITLEAKS_RANGE="${CI_GITLEAKS_RANGE:-}" \
  "$image" bash -c '
    bash ci/setup-image.sh
    rc=0
    make ci || rc=$?
    chown -R '"$(id -u):$(id -g)"' reports coverage .turbo node_modules 2>/dev/null || true
    exit $rc
  '
