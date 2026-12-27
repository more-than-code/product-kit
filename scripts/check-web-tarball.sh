#!/usr/bin/env bash
# Checks a packed package built from Svelte (.tgz of web or site) installs as plain files: the built dist
# is in it, with the files named after the tarball, and package.json has no script that would run on install (prepare, preinstall, install,
# postinstall), so products need neither git nor a build step.
set -euo pipefail
tgz="$1"
shift
files="$(tar -tzf "$tgz")"
for f in package.json dist/index.js dist/index.d.ts "$@"; do
	grep -qx "package/$f" <<<"$files" || { echo "missing $f in $tgz" >&2; exit 1; }
done
if grep -q '^package/src/' <<<"$files"; then
	echo "$tgz ships src/; only dist belongs in the package" >&2
	exit 1
fi
scripts="$(tar -xzOf "$tgz" package/package.json | jq -r '.scripts // {} | keys[]')"
for s in prepare preinstall install postinstall; do
	if grep -qx "$s" <<<"$scripts"; then
		echo "package.json in $tgz has a $s script; installs must not build" >&2
		exit 1
	fi
done
echo "ok: $tgz"
