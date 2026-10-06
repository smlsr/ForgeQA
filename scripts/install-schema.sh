#!/usr/bin/env bash
# Applies db/migrations/NNN_*.sql in order, one transaction per file, and records
# each applied version in qa_schema_migrations so re-runs are no-ops.
#
#   scripts/install-schema.sh                 apply every pending migration
#   scripts/install-schema.sh --to 003        apply pending migrations up to and including 003
#   scripts/install-schema.sh --dry-run       print the plan, change nothing
#   scripts/install-schema.sh --verify        check every table and column named in the
#                                             SCHEMA documents exists; exit 3 listing the missing ones
#
# Config: DATABASE_URL (required). Optional: MIGRATIONS_DIR (default db/migrations),
# SCHEMA_DOCS_DIR (default docs/technical/contracts), COMPOSE_FILE, COMPOSE_ENV.
# Exit codes: 0 ok, 1 usage, 2 DATABASE_URL missing, 3 verify failed, 4 apply failed.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
migrations_dir="${MIGRATIONS_DIR:-$root/db/migrations}"
docs_dir="${SCHEMA_DOCS_DIR:-$root/docs/technical/contracts}"
compose_file="${COMPOSE_FILE:-$root/deploy/compose/docker-compose.yml}"
compose_env="${COMPOSE_ENV:-$root/deploy/compose/.env}"
schema_docs=(SCHEMA.md SCHEMA-ADDENDUM.md SCHEMA-ADDENDUM-2.md)

dry_run=0
verify=0
to=""

usage() {
  sed -n '2,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

die() { # die <exit-code> <message>
  local code="$1"
  shift
  echo "install-schema: $*" >&2
  exit "$code"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) dry_run=1 ;;
    --verify) verify=1 ;;
    --to)
      [ $# -ge 2 ] || die 1 "--to needs a version, for example --to 003"
      to="$2"
      shift
      ;;
    --to=*) to="${1#--to=}" ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      usage >&2
      die 1 "unknown argument: $1"
      ;;
  esac
  shift
done

if [ -n "$to" ] && ! [[ "$to" =~ ^[0-9]{3}$ ]]; then
  die 1 "--to expects a three digit version such as 003, got '$to'"
fi

[ -n "${DATABASE_URL:-}" ] || die 2 "DATABASE_URL is not set (example: postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable)"

# psql lives on the host when installed; otherwise run the one in the compose postgres container.
PSQL=()
if command -v psql >/dev/null 2>&1; then
  PSQL=(psql -X -q -v ON_ERROR_STOP=1 -d "$DATABASE_URL")
  echo "install-schema: using host psql"
elif command -v docker >/dev/null 2>&1; then
  if [ ! -f "$compose_env" ]; then
    "$root/scripts/versions-env.sh" >"$compose_env"
  fi
  # Inside the container the database is on localhost:5432 whatever port the host maps.
  container_url="$(printf '%s' "$DATABASE_URL" | sed -E 's#^([a-z]+://[^@/]*@)[^/?]*#\1localhost:5432#')"
  PSQL=(docker compose --env-file "$compose_env" -f "$compose_file" exec -T postgres
    psql -X -q -v ON_ERROR_STOP=1 -d "$container_url")
  echo "install-schema: using docker compose exec postgres psql"
else
  die 4 "neither psql nor docker is available"
fi

# Prints host/db only; the URL carries the password.
describe_target() {
  printf '%s' "$DATABASE_URL" | sed -E 's#^[a-z]+://([^@/]*@)?([^/?]*)/?([^?]*).*#\2/\3#'
}

sql() { "${PSQL[@]}" -tA -c "$1"; }

# ---------------------------------------------------------------- verify

# Emits "table|column" pairs from the schema documents. Column "*" means the table itself.
# SCHEMA.md and SCHEMA-ADDENDUM.md list `### qa_table` followed by a column line;
# SCHEMA-ADDENDUM-2.md lists markdown tables: table, then columns (Altered) or purpose and key columns (New tables).
doc_pairs() {
  local doc="$1"
  [ -f "$docs_dir/$doc" ] || die 3 "schema document not found: $docs_dir/$doc"
  awk -v doc="$doc" '
    function trim(s) { gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
    function split_top(s, out,   i, c, depth, cur, n) {
      n = 0; depth = 0; cur = ""
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (c == "(" || c == "{" || c == "[") depth++
        else if (c == ")" || c == "}" || c == "]") depth--
        if (c == "," && depth == 0) { out[++n] = cur; cur = "" }
        else cur = cur c
      }
      out[++n] = cur
      return n
    }
    function columns(tables, cells,   items, n, i, w, ntab, tabs) {
      sub(/ — [^.]*\. /, ", ", cells)
      gsub(/;/, ",", cells)
      gsub(/[a-z]+: /, "", cells)
      n = split_top(cells, items)
      for (i = 1; i <= n; i++) {
        w = trim(items[i]); sub(/[ \t(].*$/, "", w); sub(/\[\]$/, "", w)
        if (w ~ /^[a-z][a-z0-9_]*$/ && !(w in ignore)) print tables "|" w
      }
    }
    # Shorthand in SCHEMA-ADDENDUM-2.md that stands for several columns (tokens = tokens_in, tokens_out;
    # prices = price_in_micros_per_1k, price_out_micros_per_1k): not a column name itself.
    BEGIN { split("tokens,prices", ig, ","); for (k in ig) ignore[ig[k]] = 1 }
    doc != "SCHEMA-ADDENDUM-2.md" {
      if ($0 ~ /^### qa_[a-z0-9_]+/) { table = $2; print table "|*"; next }
      if ($0 ~ /^#/) { table = ""; next }
      line = trim($0)
      if (table == "" || line == "") next
      if (line ~ /^(UNIQUE|INDEX|PRIMARY|—|-|\*)/) next
      columns(table, line)
      next
    }
    /^## / { section = $0; next }
    section ~ /^## (Altered|New tables)/ && /^\|/ {
      n = split($0, f, "|")
      cell = trim(f[2])
      if (cell !~ /^qa_/) next
      nt = split(cell, tabs, "/")
      all = ""
      for (i = 1; i <= nt; i++) { t = trim(tabs[i]); print t "|*"; all = all (all == "" ? "" : ",") t }
      # one row can name several tables ("qa_tenants / qa_projects"): a column must exist in at least one
      gsub(/,/, "|", all)
      columns(all, section ~ /^## New tables/ ? f[4] : f[3])
    }
  ' "$docs_dir/$doc"
}

run_verify() {
  local pairs values doc missing err
  err="$(mktemp)"
  pairs="$(for doc in "${schema_docs[@]}"; do doc_pairs "$doc"; done | sort -u)"
  [ -n "$pairs" ] || die 3 "no tables found in the schema documents under $docs_dir"
  values="$(printf '%s\n' "$pairs" | awk -F'|' '{
      n = split($0, p, "|"); t = p[1]; c = p[n]
      for (i = 2; i < n; i++) t = t "|" p[i]
      printf "%s('\''%s'\'','\''%s'\'')", (NR > 1 ? "," : ""), t, c
    }')"
  local tables_total
  tables_total="$(printf '%s\n' "$pairs" | awk -F'|' '$NF == "*"' | wc -l | tr -d ' ')"
  if ! missing="$(printf '%s\n' "WITH want(t, c) AS (VALUES $values)
    SELECT CASE WHEN c = '*' THEN 'table ' || t ELSE 'column ' || replace(t, '|', ' or ') || '.' || c END
    FROM want w
    WHERE NOT EXISTS (
      SELECT 1 FROM information_schema.columns i
      WHERE i.table_schema = current_schema()
        AND i.table_name = ANY (string_to_array(w.t, '|'))
        AND (w.c = '*' OR i.column_name = w.c))
    UNION ALL
    SELECT 'function qa_set_tenant(text, text)'
    WHERE NOT EXISTS (
      SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
      WHERE n.nspname = current_schema() AND p.proname = 'qa_set_tenant' AND p.pronargs = 2)
    ORDER BY 1;" | "${PSQL[@]}" -tA -f - 2>"$err")"; then
    echo "install-schema: verify could not query the database: $(cat "$err")" >&2
    rm -f "$err"
    exit 3
  fi
  rm -f "$err"
  if [ -n "$missing" ]; then
    echo "install-schema: verify failed, missing:" >&2
    printf '%s\n' "$missing" | sed 's/^/  /' >&2
    exit 3
  fi
  echo "install-schema: verify ok ($tables_total tables, every documented column, qa_set_tenant)"
}

if [ "$verify" -eq 1 ]; then
  run_verify
  exit 0
fi

# ---------------------------------------------------------------- apply

files=()
while IFS= read -r f; do files+=("$f"); done < <(find "$migrations_dir" -maxdepth 1 -type f -name '[0-9][0-9][0-9]_*.sql' | sort)
[ "${#files[@]}" -gt 0 ] || die 4 "no migrations found in $migrations_dir"

echo "install-schema: target $(describe_target)"

applied=""
if [ "$dry_run" -eq 1 ]; then
  # A dry run never creates anything: without the table every version is pending.
  if has_table="$(sql "SELECT to_regclass('qa_schema_migrations') IS NOT NULL" 2>&1)"; then
    if [ "$has_table" = "t" ]; then
      applied="$(sql "SELECT version FROM qa_schema_migrations")"
    fi
  else
    die 4 "cannot reach the database: $has_table"
  fi
else
  if ! out="$(sql "CREATE TABLE IF NOT EXISTS qa_schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())" 2>&1)"; then
    die 4 "cannot create qa_schema_migrations: $out"
  fi
  applied="$(sql "SELECT version FROM qa_schema_migrations")"
fi

applied_count=0
for file in "${files[@]}"; do
  base="$(basename "$file" .sql)"
  version="${base%%_*}"
  # 10# keeps leading zeros from being read as octal
  if [ -n "$to" ] && [ "$((10#$version))" -gt "$((10#$to))" ]; then
    echo "  $base: beyond --to $to, left for a later run"
    continue
  fi
  if printf '%s\n' "$applied" | grep -qx "$version"; then
    echo "  $base: nothing to apply (already recorded)"
    continue
  fi
  if [ "$dry_run" -eq 1 ]; then
    echo "  $base: would apply"
    continue
  fi
  echo "  $base: applying"
  # The version row goes in first: a concurrent run that raced past the check above fails on the
  # primary key instead of replaying a file that has no IF NOT EXISTS.
  if ! out="$({
    printf "INSERT INTO qa_schema_migrations (version) VALUES ('%s');\n" "$version"
    cat "$file"
    printf '\n'
  } | "${PSQL[@]}" --single-transaction -f - 2>&1)"; then
    printf '%s\n' "$out" | sed 's/^/    /' >&2
    die 4 "$base failed and was rolled back"
  fi
  applied_count=$((applied_count + 1))
done

if [ "$dry_run" -eq 1 ]; then
  echo "install-schema: dry run, nothing changed"
elif [ "$applied_count" -eq 0 ]; then
  echo "install-schema: nothing to apply"
else
  echo "install-schema: applied $applied_count migration(s)"
fi
