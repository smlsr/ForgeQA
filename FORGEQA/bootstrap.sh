#!/usr/bin/env bash
# FORGEQA/bootstrap.sh — Day 0 setup for the ADDI/HOS-FORGEQA repo. Run ONCE from the repo root:
#
#     ./FORGEQA/bootstrap.sh            install rules + seed live contracts, tasks/ and docs/ templates (never overwrites existing files)
#     ./FORGEQA/bootstrap.sh --rules    refresh only .cursor/rules/forge-qa, AGENTS.md and CLAUDE.md (after a pack update)
#     ./FORGEQA/bootstrap.sh --check    show which live contracts differ from the frozen pack copies (read-only)
#
# FORGEQA/ is the read-only spec pack. Code and live contracts live at the repo root, outside FORGEQA/.
set -euo pipefail

PACK="FORGEQA"
if [[ ! -d "$PACK/spec" || ! -f "$PACK/bootstrap.sh" ]]; then
  echo "Run from the repo root (the folder that contains $PACK/)." >&2; exit 2
fi
MODE="${1:-all}"

# pack source → live location at the repo root (keep in sync with FORGEQA/tools/ticket-gen/layout.py SEED + TEMPLATE_SEED)
SEED=(
  "spec/openapi:api/openapi"
  "spec/sql:db/migrations"
  "spec/fixtures:fixtures/data"
  "spec/BUS_EVENTS.md:docs/technical/contracts/BUS_EVENTS.md"
  "spec/CONFIG-KEYS.md:docs/technical/contracts/CONFIG-KEYS.md"
  "spec/SCHEMA.md:docs/technical/contracts/SCHEMA.md"
  "spec/SCHEMA-ADDENDUM.md:docs/technical/contracts/SCHEMA-ADDENDUM.md"
  "spec/SCHEMA-ADDENDUM-2.md:docs/technical/contracts/SCHEMA-ADDENDUM-2.md"
  "spec/PORTS.md:docs/technical/contracts/PORTS.md"
  "spec/OTEL.md:docs/technical/contracts/OTEL.md"
  "examples:examples"
  "install:install"
  "repo-root/tasks:tasks"
  "repo-root/docs:docs"
)

install_rules() {
  mkdir -p .cursor/rules/forge-qa
  rm -f .cursor/rules/forge-qa/*.mdc
  cp "$PACK/repo-root/.cursor/rules/forge-qa/"*.mdc .cursor/rules/forge-qa/
  cp "$PACK/repo-root/AGENTS.md" AGENTS.md
  cp "$PACK/repo-root/CLAUDE.md" CLAUDE.md
  echo "rules   .cursor/rules/forge-qa/ ($(ls .cursor/rules/forge-qa/*.mdc | wc -l | tr -d ' ') files) + AGENTS.md + CLAUDE.md"
}

seed() {  # copy pack files that do not exist yet; never overwrite (live files belong to the code)
  local src="$PACK/$1" dst="$2" added=0 kept=0
  if [[ -f "$src" ]]; then
    if [[ -e "$dst" ]]; then kept=1; else mkdir -p "$(dirname "$dst")"; cp "$src" "$dst"; added=1; fi
  else
    while IFS= read -r -d '' f; do
      rel="${f#"$src"/}"
      if [[ -e "$dst/$rel" ]]; then kept=$((kept+1)); else mkdir -p "$(dirname "$dst/$rel")"; cp "$f" "$dst/$rel"; added=$((added+1)); fi
    done < <(find "$src" -type f -print0)
  fi
  printf 'seed    %-34s ← %-28s added %s, kept %s\n' "$dst" "$PACK/$1" "$added" "$kept"
}

check() {
  for pair in "${SEED[@]}"; do
    src="$PACK/${pair%%:*}"; dst="${pair#*:}"
    if [[ ! -e "$dst" ]]; then echo "missing $dst (run ./$PACK/bootstrap.sh)"; continue; fi
    if diff -rq "$src" "$dst" >/dev/null 2>&1; then echo "same    $dst"; else echo "changed $dst (owned by code since bootstrap — expected)"; fi
  done
}

case "$MODE" in
  --rules) install_rules ;;
  --check) check ;;
  all)
    install_rules
    for pair in "${SEED[@]}"; do seed "${pair%%:*}" "${pair#*:}"; done
    echo "done    commit $PACK/ and the files above on Main; then start agents with 'Implement P-001' (see $PACK/plan/BUILD_PLAN.md)"
    ;;
  *) echo "usage: ./$PACK/bootstrap.sh [--rules|--check]" >&2; exit 2 ;;
esac
