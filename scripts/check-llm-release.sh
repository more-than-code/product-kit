#!/usr/bin/env bash
# Checks that the server/llm module at a commit can be tagged: its go.mod has no
# replace directive, and it requires github.com/more-than-code/product-kit/server
# at a released version whose server/vX.Y.Z tag exists on origin.
# Used by the tag workflow; run it locally the same way.
# Usage: scripts/check-llm-release.sh <commit>
set -euo pipefail

sha="${1:?usage: check-llm-release.sh <commit>}"
fail() {
  echo "::error::server/llm at $sha: $1"
  exit 1
}

dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
git show "$sha:server/llm/go.mod" > "$dir/go.mod" || fail "no server/llm/go.mod"
mod="$(cd "$dir" && go mod edit -json go.mod)"

if [[ "$(jq '.Replace // [] | length' <<< "$mod")" != 0 ]]; then
  fail "go.mod has a replace directive. Drop it and require the server version it needs (tag server first)."
fi
ver="$(jq -r '.Require // [] | .[] | select(.Path == "github.com/more-than-code/product-kit/server") | .Version' <<< "$mod")"
if [[ -z "$ver" ]]; then
  fail "go.mod does not require github.com/more-than-code/product-kit/server."
fi
if ! [[ "$ver" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  fail "go.mod requires server $ver, not a released version. Require a server/vX.Y.Z tag."
fi
if ! git ls-remote --exit-code --tags origin "refs/tags/server/$ver" > /dev/null; then
  fail "go.mod requires server $ver, but tag server/$ver does not exist."
fi
echo "server/llm at $sha requires server $ver (tagged), with no replace."
