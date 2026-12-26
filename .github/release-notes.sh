#!/usr/bin/env bash
# Prints the section of one version from CHANGELOG.md, without its heading.
# Usage: release-notes.sh 1.2.3
set -euo pipefail

version=${1:?version missing}
notes=$(awk -v version="$version" '
  /^## / { found = ($2 == version || $2 == "[" version "]"); next }
  found
' CHANGELOG.md)
if ! grep -q '^[-*] ' <<< "$notes"; then
  echo "::error file=CHANGELOG.md::No release notes: CHANGELOG.md needs a section \"## $version\" with at least one list item" >&2
  exit 1
fi
printf '%s\n' "$notes" | sed '/./,$!d'
