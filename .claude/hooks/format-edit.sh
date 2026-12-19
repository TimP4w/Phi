#!/usr/bin/env bash
# PostToolUse hook: auto-format/vet a single edited file.
#   web/**/*.{ts,tsx} -> prettier --write + eslint --fix
#   backend/**/*.go    -> go vet on the file's package
# Stays silent on success; prints findings to stderr (surfaced to Claude) on failure.
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
file="$(jq -r '.tool_input.file_path // empty')"
[ -n "$file" ] || exit 0
[ -f "$file" ] || exit 0

case "$file" in
  "$repo"/web/*.ts|"$repo"/web/*.tsx)
    cd "$repo/web"
    yarn --silent prettier --write "$file" >/dev/null 2>&1 || true
    yarn --silent eslint --fix "$file" >/dev/null 2>&1 || true
    ;;
  "$repo"/backend/*.go)
    pkg_dir="$(dirname "$file")"
    cd "$repo/backend"
    if ! out="$(CGO_ENABLED=0 go vet "./${pkg_dir#"$repo"/backend/}" 2>&1)"; then
      echo "go vet failed for ${pkg_dir#"$repo"/}:" >&2
      echo "$out" >&2
      exit 2
    fi
    ;;
esac
exit 0
