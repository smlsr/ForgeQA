#!/usr/bin/env bash
# Acceptance checks for P-006 (scripts/install-schema.sh). Each AC is a function named
# ac<N>_<slug>; every check runs against its own scratch database on the server that
# DATABASE_URL points at, and drops it afterwards.
#
#   DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
#     tasks/P-006/acceptance.sh
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="$root/scripts/install-schema.sh"
: "${DATABASE_URL:?DATABASE_URL must point at a postgres server that may create databases}"

base_url="${DATABASE_URL%%\?*}"
query="${DATABASE_URL#"$base_url"}"
server_url="${base_url%/*}"
admin_url="$server_url/postgres$query"
fail=0
scratch=""

db_url() { printf '%s/%s%s' "$server_url" "$1" "$query"; }
adm() { psql -X -q -tA -v ON_ERROR_STOP=1 -d "$admin_url" -c "$1"; }
q() { psql -X -q -tA -v ON_ERROR_STOP=1 -d "$(db_url "$scratch")" -c "$1"; }

new_db() {
  scratch="qa_ac_$$_$RANDOM"
  adm "CREATE DATABASE $scratch" >/dev/null
  export DATABASE_URL
  DATABASE_URL="$(db_url "$scratch")"
}
drop_db() {
  [ -n "$scratch" ] && adm "DROP DATABASE IF EXISTS $scratch WITH (FORCE)" >/dev/null
  scratch=""
}
trap drop_db EXIT

check() { # check <description> <command...>
  local desc="$1"
  shift
  if "$@"; then
    echo "  ok   $desc"
  else
    echo "  FAIL $desc"
    fail=1
  fi
}

run() { "$script" "$@" >"$out" 2>&1; }
out="$(mktemp)"

ac1_empty_database_gets_every_documented_table() {
  new_db
  check "plain run exits 0" run
  check "--verify exits 0" run --verify
  check "qa_schema_migrations records 001..004" test "$(q "SELECT string_agg(version, ',' ORDER BY version) FROM qa_schema_migrations")" = "001,002,003,004"
  q "ALTER TABLE qa_projects DROP COLUMN archived" >/dev/null
  run --verify
  check "--verify exits 3 when a column is missing" test $? -eq 3
  check "--verify names the missing column" grep -q 'qa_projects.archived' "$out"
  drop_db
}

ac2_second_run_is_a_noop() {
  new_db
  run
  q "INSERT INTO qa_tenants (id, name) VALUES ('t1', 'T'); INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p1', 't1', 'K', 'P')" >/dev/null
  local before after
  before="$(q "SELECT count(*) FROM qa_projects")"
  run
  check "second run exits 0" test $? -eq 0
  for v in 001_init 002_screens 003_manual_qa 004_full_pipeline; do
    check "second run says nothing to apply for $v" grep -q "$v: nothing to apply" "$out"
  done
  check "second run ends with 'nothing to apply'" grep -q '^install-schema: nothing to apply$' "$out"
  after="$(q "SELECT count(*) FROM qa_projects")"
  check "qa_projects row count unchanged ($before)" test "$before" = "$after" -a "$after" = 1
  drop_db
}

ac3_to_stops_at_the_requested_version() {
  new_db
  run --to 002
  check "--to 002 exits 0" test $? -eq 0
  check "only 001 and 002 recorded" test "$(q "SELECT string_agg(version, ',' ORDER BY version) FROM qa_schema_migrations")" = "001,002"
  check "qa_projects (001) exists" test "$(q "SELECT to_regclass('qa_projects') IS NOT NULL")" = t
  check "qa_strategies (002) exists" test "$(q "SELECT to_regclass('qa_strategies') IS NOT NULL")" = t
  check "qa_manual_reviews (003) does not exist" test "$(q "SELECT to_regclass('qa_manual_reviews') IS NULL")" = t
  check "004 reports it was left for a later run" grep -q '004_full_pipeline: beyond --to 002' "$out"
  run
  check "plain run exits 0" test $? -eq 0
  check "plain run applies 003" grep -q '003_manual_qa: applying' "$out"
  check "plain run applies 004" grep -q '004_full_pipeline: applying' "$out"
  check "plain run does not replay 001" grep -q '001_init: nothing to apply' "$out"
  check "qa_manual_reviews exists afterwards" test "$(q "SELECT to_regclass('qa_manual_reviews') IS NOT NULL")" = t
  drop_db
}

ac4_no_automigrate_in_go_sources() {
  local hits
  hits="$(cd "$root" && grep -rn AutoMigrate cmd/ pkg/ --include=*.go 2>/dev/null | grep -v _test.go | grep -v '//')"
  check "grep finds zero AutoMigrate calls" test -z "$hits"
  check "scripts/forbidden.sh passes" "$root/scripts/forbidden.sh"
}

ac5_tenant_function_and_constraints() {
  new_db
  run
  run
  check "applying twice exits 0" test $? -eq 0
  check "unique (tenant_id, key) on qa_projects" test "$(q "SELECT count(*) FROM pg_constraint c WHERE c.conrelid = 'qa_projects'::regclass AND c.contype = 'u' AND (SELECT array_agg(a.attname::text ORDER BY a.attname) FROM pg_attribute a WHERE a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)) = ARRAY['key','tenant_id']")" = 1
  q "INSERT INTO qa_tenants (id, name) VALUES ('t1', 'T'); INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p1', 't1', 'K', 'P')" >/dev/null
  check "duplicate (tenant_id, key) is rejected" test -n "$(psql -X -q -tA -d "$DATABASE_URL" -c "INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p2', 't1', 'K', 'Q')" 2>&1 >/dev/null)"
  check "qa_set_tenant exists" test "$(q "SELECT count(*) FROM pg_proc WHERE proname = 'qa_set_tenant'")" = 1
  local inside after
  inside="$(psql -X -q -tA -d "$DATABASE_URL" <<'SQL' | tr '\n' ' '
BEGIN;
SELECT qa_set_tenant('t1', 's1');
SELECT current_setting('app.tenant_id') || '/' || current_setting('app.subtenant_id');
COMMIT;
SQL
)"
  check "inside the transaction tenant and subtenant are set" test "$(echo "$inside" | grep -o 't1/s1')" = t1/s1
  after="$(q "SELECT coalesce(current_setting('app.tenant_id', true), '') || '|' || coalesce(current_setting('app.subtenant_id', true), '')")"
  check "after commit both are empty" test "$after" = "|"
  local allowed unexpected
  allowed="$(grep -hoE '^### qa_[a-z0-9_]+' "$root"/docs/technical/contracts/SCHEMA*.md | awk '{print $2}'
    grep -hoE '^\| (qa_[a-z0-9_]+( / qa_[a-z0-9_]+)*) \|' "$root/docs/technical/contracts/SCHEMA-ADDENDUM-2.md" | tr -d '|' | tr '/' '\n' | tr -d ' '
    printf '%s\n' qa_schema_migrations qa_manual_reviews qa_manual_ac_results qa_manual_evidence qa_artifacts)"
  unexpected="$(q "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1" | grep -vxFf <(printf '%s\n' "$allowed"))"
  check "no table outside the spec (${unexpected:-none})" test -z "$unexpected"
  drop_db
}

exit_codes_and_failure_isolation() {
  (
    unset DATABASE_URL
    "$script" >"$out" 2>&1
    exit $?
  )
  check "missing DATABASE_URL exits 2" test $? -eq 2

  new_db
  local bad
  bad="$(mktemp -d)"
  cp "$root/db/migrations/001_init.sql" "$bad/001_init.sql"
  printf 'CREATE TABLE qa_half (id TEXT);\nSELECT * FROM table_that_does_not_exist;\n' >"$bad/002_broken.sql"
  MIGRATIONS_DIR="$bad" run
  check "a failing migration exits 4" test $? -eq 4
  check "001 stays recorded" test "$(q "SELECT string_agg(version, ',') FROM qa_schema_migrations")" = 001
  check "the failed file is rolled back entirely" test "$(q "SELECT to_regclass('qa_half') IS NULL")" = t
  rm -rf "$bad"
  drop_db

  new_db
  run --dry-run
  check "--dry-run exits 0" test $? -eq 0
  check "--dry-run prints the plan" grep -q '001_init: would apply' "$out"
  check "--dry-run creates nothing" test "$(q "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'")" = 0
  run --to abc
  check "--to rejects a malformed version with exit 1" test $? -eq 1
  drop_db
}

for t in ac1_empty_database_gets_every_documented_table ac2_second_run_is_a_noop \
  ac3_to_stops_at_the_requested_version ac4_no_automigrate_in_go_sources \
  ac5_tenant_function_and_constraints exit_codes_and_failure_isolation; do
  echo "$t"
  "$t"
done
rm -f "$out"

if [ "$fail" -ne 0 ]; then
  echo "acceptance: FAILED"
  exit 1
fi
echo "acceptance: all checks passed"
