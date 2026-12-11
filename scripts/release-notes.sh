#!/usr/bin/env bash
# Prints release notes for a tag from its Conventional Commits.
# GitHub's generated notes list merged pull requests only, and most work lands
# as direct commits, so they came out as a bare compare link.
#
# usage: scripts/release-notes.sh <tag> [repo]
set -euo pipefail

tag="$1"
repo="${2:-OpenSlash/tandemesh}"
# Notes written by hand, as for a release that people read first, win.
written="$(dirname "$0")/../.github/release-notes/$tag.md"
if [ -f "$written" ]; then
  cat "$written"
  exit 0
fi

# A release covers everything since the last one, its candidates included.
case "$tag" in
*-*) candidates=() ;;
*) candidates=(--exclude '*-*') ;;
esac
prev="$(git describe --tags --abbrev=0 ${candidates[@]+"${candidates[@]}"} "$tag^" 2>/dev/null || true)"
range="${prev:+$prev..}$tag"

section() {
  local title="$1" pattern="$2" lines
  lines="$(git log --no-merges --format='%s' "$range" |
    grep -E "^($pattern)(\([a-z-]+\))?: " |
    sed -E 's/^[a-z]+\(([a-z-]+)\)!?: (.*)$/- **\1:** \2/; s/^[a-z]+!?: (.*)$/- \1/' || true)"
  [ -n "$lines" ] && printf '## %s\n\n%s\n\n' "$title" "$lines"
  return 0
}

breaking="$(git log --no-merges --format='%s' "$range" | grep -E '^[a-z]+(\([a-z-]+\))?!: ' |
  sed -E 's/^[a-z]+\(([a-z-]+)\)!: (.*)$/- **\1:** \2/; s/^[a-z]+!: (.*)$/- \1/' || true)"
[ -n "$breaking" ] && printf '## Breaking changes\n\n%s\n\n' "$breaking"

section "Features" "feat"
section "Fixes" "fix"
section "Performance" "perf"

if [ -n "$prev" ]; then
  printf '**Full changelog:** https://github.com/%s/compare/%s...%s\n' "$repo" "$prev" "$tag"
fi
