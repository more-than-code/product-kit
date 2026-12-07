#!/bin/sh
# Stop measurement and step 4, from a Vercel Sandbox in syd1.
# BASE: deployment URL; SHARE: its _vercel_share token.
set -u
curl -s -o /dev/null -c jar.txt "$BASE/health?_vercel_share=$SHARE"
COOKIE=$(sed 's/^#HttpOnly_//' jar.txt | awk '!/^#/ && NF>=7 {printf "%s=%s; ", $6, $7}')
export COOKIE
# Step 4: leave a turn after its first chunk; the log must show it saved.
curl -s -N -m 3 -H "cookie: $COOKIE" -H 'content-type: application/json' \
  -d '{"provider":"fake","fakeWords":40,"turnId":"4a4a4a4a-0000-4000-8000-000000000004","messages":[{"role":"user","parts":[{"type":"text","text":"leave"}]}]}' \
  "$BASE/api/chat" > leave.log; echo "leave exit $?"
node stops.mjs "$BASE" spaced 50 > spaced.json 2>&1; cat spaced.json
node stops.mjs "$BASE" burst 50 > burst.json 2>&1; cat burst.json
