#!/usr/bin/env bash
# Prints the changes of one release from a changelog in the kit's format (server/release):
# the "- " lines under "## vVERSION — YYYY-MM-DD", up to the next "## " heading.
# Fails when the release has no entry or no changes, so a tag never goes out without notes.
# Usage: scripts/release-notes.sh <CHANGELOG.md> <X.Y.Z>
set -euo pipefail
file="${1:?changelog file}"
version="${2:?version X.Y.Z}"
notes="$(awk -v head="## v$version — " '
	index($0, head) == 1 { on = 1; next }
	on && /^## / { exit }
	on && /^- / { print }
' "$file")"
if [[ -z "$notes" ]]; then
	echo "::error::$file has no changes under \"## v$version — YYYY-MM-DD\"." >&2
	exit 1
fi
printf '%s\n' "$notes"
