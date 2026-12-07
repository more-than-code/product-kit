#!/bin/sh
# Step 0 runs, from a Vercel Sandbox in the same region.
# BASE: deployment URL; SHARE: its _vercel_share token (from get_access_to_vercel_url).
set -u
curl -s -o /dev/null -c jar.txt "$BASE/health?_vercel_share=$SHARE"
COOKIE=$(sed 's/^#HttpOnly_//' jar.txt | awk '!/^#/ && NF>=7 {printf "%s=%s; ", $6, $7}')
export COOKIE
node client.mjs "$BASE/stream?seconds=5&id=short" > short.log 2>&1
cat short.log
node client.mjs "$BASE/stream?seconds=120&id=cut" 20 > cut.log 2>&1 &
node client.mjs "$BASE/stream?seconds=780&id=long780" > long780.log 2>&1 &
node client.mjs "$BASE/stream?seconds=900&id=over900" > over900.log 2>&1 &
wait
