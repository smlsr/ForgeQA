#!/usr/bin/env bash
# Pins every images[] entry of versions.yaml to the sha256 digest its registry reports.
#   scripts/pin-digests.sh            resolve image:tag for each entry and rewrite its digest line
#   scripts/pin-digests.sh --check    list entries without a sha256 digest and exit 1 when there are any
# Run it after `make images-push`; the file is only written when every entry resolved.
# VERSIONS_FILE      the file to read and rewrite (default: versions.yaml at the repo root)
# PIN_DIGEST_CMD     command that prints the digest of the reference passed as its argument
#                    (default: docker buildx imagetools inspect REF --format '{{.Manifest.Digest}}')
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
file="${VERSIONS_FILE:-$root/versions.yaml}"
mode="pin"
case "${1:-}" in
  "") ;;
  --check) mode="check" ;;
  *) echo "usage: pin-digests.sh [--check]" >&2; exit 2 ;;
esac

# name<TAB>image:tag<TAB>digest for every entry of the images section.
entries() {
  awk '
    function unq(s) { gsub(/^[ \t]*"|"[ \t]*$/, "", s); gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
    function flush() { if (name != "") print name "\t" image ":" tag "\t" digest; name = ""; image = ""; tag = ""; digest = "" }
    /^#/ || /^[ \t]*$/ { next }
    /^images:/ { section = "images"; next }
    /^[a-z]+:/ { flush(); section = ""; next }
    section != "images" { next }
    /^  - name:/ { flush(); name = unq(substr($0, index($0, ":") + 1)); next }
    /^    image:/  { image = unq(substr($0, index($0, ":") + 1)); next }
    /^    tag:/    { tag = unq(substr($0, index($0, ":") + 1)); next }
    /^    digest:/ { digest = unq(substr($0, index($0, ":") + 1)); next }
    END { flush() }
  ' "$file"
}

digest_ok() { [[ "$1" =~ ^sha256:[0-9a-f]{64}$ ]]; }

if [ "$mode" = "check" ]; then
  missing=0
  while IFS=$'\t' read -r name ref digest; do
    if ! digest_ok "$digest"; then
      echo "pin-digests: $name ($ref) has no sha256 digest" >&2
      missing=1
    fi
  done < <(entries)
  exit "$missing"
fi

resolve() {
  if [ -n "${PIN_DIGEST_CMD:-}" ]; then
    $PIN_DIGEST_CMD "$1"
  else
    docker buildx imagetools inspect "$1" --format '{{.Manifest.Digest}}'
  fi
}

map="$(mktemp)"
out="$(mktemp)"
trap 'rm -f "$map" "$out"' EXIT

while IFS=$'\t' read -r name ref _; do
  digest="$(resolve "$ref" | tr -d '[:space:]')" || { echo "pin-digests: cannot resolve $ref ($name); $file left unchanged" >&2; exit 1; }
  if ! digest_ok "$digest"; then
    echo "pin-digests: $ref ($name) resolved to '$digest', not a sha256 digest; $file left unchanged" >&2
    exit 1
  fi
  printf '%s\t%s\n' "$name" "$digest" >> "$map"
done < <(entries)

awk -v map="$map" '
  BEGIN { while ((getline line < map) > 0) { split(line, f, "\t"); digest[f[1]] = f[2] } }
  /^images:/ { section = "images" }
  /^[a-z]+:/ && !/^images:/ { section = "" }
  section == "images" && /^  - name:/ { v = substr($0, index($0, ":") + 1); gsub(/^[ \t]*"|"[ \t]*$/, "", v); gsub(/^[ \t]+|[ \t]+$/, "", v); current = v }
  section == "images" && /^    digest:/ && (current in digest) { print "    digest: \"" digest[current] "\""; next }
  { print }
' "$file" > "$out"
cat "$out" > "$file"
echo "pin-digests: pinned $(wc -l < "$map" | tr -d ' ') images in $file"
