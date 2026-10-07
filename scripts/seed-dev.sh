#!/usr/bin/env bash
# Upserts the synthetic development data (tenants t1/t2, projects p-hos/p-loom/p-other, fixture
# members, platform model routes pointing at the mock, base-pack skills, environments, one test
# asset and two seeded runs). Pure upsert: running it again changes nothing.
#
#   scripts/seed-dev.sh              seed everything
#   scripts/seed-dev.sh --minimal    first tenant, its first project and the admins only (installers)
#   scripts/seed-dev.sh --qa-yaml FILE   take skills.basePack from FILE
#   scripts/seed-dev.sh --fixtures DIR   read fixtures from DIR instead of fixtures/data
#
# Config: DATABASE_URL (default: the compose database). The role must not be filtered by row level
# security (the table owner or a superuser). Apply the schema first: make schema.
# Exit codes: 0 ok, 1 seeding failed, 2 usage.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export DATABASE_URL="${DATABASE_URL:-postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable}"

case "${1:-}" in
  -h | --help)
    sed -n '2,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    exit 0
    ;;
esac

cd "$root"
exec go run ./pkg/lib/seed/cmd/seed-dev "$@"
