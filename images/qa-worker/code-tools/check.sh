#!/bin/sh
# Verifies the code-analysis tools that S03 impact analysis calls inside the qa-worker image:
# oasdiff (OpenAPI base versus head), ripgrep (text search), git (merge base, diff) and the
# tree-sitter grammars of the five supported languages. Tool versions are pinned in
# versions.yaml (image qa-worker); images/smoke_test.go keeps that file and the Dockerfile in step.
#
#   images/qa-worker/code-tools/check.sh
#
# GRAMMARS_FILE overrides /opt/tree-sitter/GRAMMARS. Exit 0 when every tool answers, 1 otherwise.
set -u

grammars="${GRAMMARS_FILE:-/opt/tree-sitter/GRAMMARS}"
status=0

check() {
	name=$1
	shift
	if out=$("$@" 2>&1); then
		printf '%s: %s\n' "$name" "$(printf '%s\n' "$out" | head -n 1)"
	else
		printf '%s: not available\n' "$name" >&2
		status=1
	fi
}

check oasdiff oasdiff --version
check ripgrep rg --version
check git git --version

for lang in go python javascript typescript java; do
	if [ -f "$grammars" ] && grep -q "^tree-sitter-$lang " "$grammars"; then
		printf 'tree-sitter-%s: %s\n' "$lang" "$(grep "^tree-sitter-$lang " "$grammars" | head -n 1 | cut -d' ' -f2)"
	else
		printf 'tree-sitter-%s: grammar missing from %s\n' "$lang" "$grammars" >&2
		status=1
	fi
done

exit "$status"
