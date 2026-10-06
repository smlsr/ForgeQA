#!/usr/bin/env bash
# Reads versions.yaml (the single source of image and tool versions).
#   scripts/versions-env.sh            print NAME_IMAGE=image:tag and NAME_VERSION=v lines (compose .env)
#   scripts/versions-env.sh --get NAME print the tag (image) or version (tool) of NAME
# Image names map to variables with upper-case letters and "-" turned into "_".
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
file="${VERSIONS_FILE:-$root/versions.yaml}"
mode="env"
want=""
if [ "${1:-}" = "--get" ]; then
  mode="get"
  want="${2:?usage: versions-env.sh --get NAME}"
fi

awk -v mode="$mode" -v want="$want" '
  function unq(s) { gsub(/^[ \t]*"|"[ \t]*$/, "", s); gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
  function flush(   var, key) {
    if (name == "") return
    key = name
    var = toupper(name); gsub(/-/, "_", var)
    if (section == "images" && image != "" && tag != "") {
      if (mode == "env") print var "_IMAGE=" image ":" tag
      else if (name == want) { print tag; found = 1 }
    } else if (section == "tools" && version != "") {
      if (mode == "env") print var "_VERSION=" version
      else if (name == want) { print version; found = 1 }
    }
    name = ""; image = ""; tag = ""; version = ""
  }
  /^#/ || /^[ \t]*$/ { next }
  /^images:/ { flush(); section = "images"; next }
  /^tools:/  { flush(); section = "tools"; next }
  /^  - name:/ { flush(); name = unq(substr($0, index($0, ":") + 1)); next }
  /^    image:/   { image = unq(substr($0, index($0, ":") + 1)); next }
  /^    tag:/     { tag = unq(substr($0, index($0, ":") + 1)); next }
  /^    version:/ { version = unq(substr($0, index($0, ":") + 1)); next }
  END {
    flush()
    if (mode == "get" && !found) { print "versions-env: no entry named " want > "/dev/stderr"; exit 1 }
  }
' "$file"
