#!/bin/sh
# The 780 s turn deadline: a fake turn of 850 s must end with abort "deadline".
set -u
COOKIE=$(sed 's/^#HttpOnly_//' jar.txt | awk '!/^#/ && NF>=7 {printf "%s=%s; ", $6, $7}')
start=$(date +%s)
curl -s -N -m 900 -H "cookie: $COOKIE" -H 'content-type: application/json' \
  -d '{"provider":"fake","fakeWords":3400,"turnId":"780780ab-0000-4000-8000-000000000780","messages":[{"role":"user","parts":[{"type":"text","text":"long"}]}]}' \
  "$BASE/api/chat" > deadline.log; echo "exit $? after $(( $(date +%s) - start )) s"
tail -c 300 deadline.log
