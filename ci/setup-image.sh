#!/usr/bin/env bash
# Prepares a golang:1.23 container (Bitbucket Pipelines, scripts/ci-local.sh) or a
# GitHub runner to run `make ci`: Node 22 and pnpm for the front end, the pinned
# Go tools, and the pull-request base branch for the gitleaks range.
# Safe to run twice; every step is skipped when its result is already there.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

sudo_cmd=""
if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then sudo_cmd="sudo"; fi

git config --global --add safe.directory "$root"

node_major() { node -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0; }

if [ "$(node_major)" -lt 22 ]; then
  echo "setup-image: installing Node 22 from nodejs.org"
  case "$(uname -m)" in
    x86_64) node_arch="x64" ;;
    aarch64 | arm64) node_arch="arm64" ;;
    *) echo "setup-image: unsupported architecture $(uname -m)" >&2; exit 1 ;;
  esac
  dist="https://nodejs.org/dist/latest-v22.x"
  tarball="$(curl -fsSL "$dist/SHASUMS256.txt" | awk -v arch="linux-$node_arch.tar.gz" '$2 ~ arch"$" { print $2 }')"
  curl -fsSL "$dist/$tarball" | $sudo_cmd tar -xz -C /usr/local --strip-components=1
fi

if ! command -v make >/dev/null 2>&1; then
  $sudo_cmd apt-get update -qq
  $sudo_cmd apt-get install -y -qq --no-install-recommends make
fi

$sudo_cmd corepack enable

base="${BITBUCKET_PR_DESTINATION_BRANCH:-${GITHUB_BASE_REF:-}}"
if [ -n "$base" ] && ! git rev-parse --verify -q "refs/remotes/origin/$base" >/dev/null; then
  git fetch --no-tags origin "+refs/heads/$base:refs/remotes/origin/$base"
fi

make tools ci-tools

if [ -f package.json ]; then
  pnpm install --frozen-lockfile --prefer-offline
  for manifest in $(grep -l '"@playwright/test"' apps/*/*/package.json packages/*/package.json services/*/package.json tooling/*/package.json 2>/dev/null); do
    (cd "$(dirname "$manifest")" && pnpm exec playwright install --with-deps chromium)
  done
fi
