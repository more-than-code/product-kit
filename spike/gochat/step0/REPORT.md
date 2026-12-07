# Step 0 report: Go whole-server streaming on Vercel (2026-12-07)

Verdict: **go, with one condition.** Streaming and the 800 s turn pass. Client disconnect does
**not** cancel the Go request, and the documented opt-in cannot be set for the Go preset today,
so "stop" needs its own design before the agent loop (step 2).

Setup: Vercel project `kit-go-chat-spike` (team "Joe's projects", preset `go`, project default
function timeout 800 s, region syd1, Fluid on), deployment `dpl_5xYuAMac73TmHAzydJ6SyL1Bt5zw`
built from `spike/gochat` (Go 1.24.13 on Vercel, CLI 68.6.0). Client: `step0/client.mjs` (Node
fetch) in a Vercel Sandbox in syd1, through a deployment share link (Vercel Authentication stays on).

| # | Check | Result | Evidence |
|---|---|---|---|
| 1 | Events arrive spaced, no buffering | **pass** | 5 s run: 20 events, gap p50 250 ms, max 255. 780 s run: 3,120 events, gap p50 250, p99 260, max 319 ms. Response headers in ~300 ms (warm). |
| 2 | Stream survives past 300 s, to 800 s | **pass** | `long780`: all 3,120 events and `[DONE]`, 780.3 s. `over900`: cut at 800.3 s, log `Vercel Runtime Timeout Error: Task timed out after 800 seconds`. |
| 3 | Client disconnect cancels the request context | **fail** | Client aborted `cut` at 20 s; Go kept writing with no error, logged alive at 30/60/90 s and `done after 2m0s, 480 events` at the end. `ctx.Done()` never fired. |

## Findings that shape the design

1. **Cancellation.** Vercel's bootstrap proxy (`internals/ipc-proxy/bootstrap/proxy.go`,
   `httputil.ReverseProxy`) would pass a closed connection on as context cancel, and its tests
   assert that. The platform simply does not close the invocation when the browser leaves. Vercel's
   opt-in is `functions[...].supportsCancellation: true` (docs: "Only available in the Node.js
   runtime"). The Go builder would forward it (`getLambdaOptionsFromFunction` -> `createStandaloneLambda`
   spreads `lambdaOptions` into the Lambda), but the CLI refuses any `functions` key for the go
   preset: deployment `dpl_9ed1vhKMJHNAXvPijqJ6eCf8rAHN` failed with `unused_function` ("The pattern
   "main.go" defined in `functions` doesn't match any Serverless Functions inside the `api`
   directory"). `checkUnusedFunctions` in `fs-detectors` skips that check for express, hono, python
   and backends, not go. Not tried: a hand-built Build Output API deployment with
   `supportsCancellation` in `.vc-config.json` (needs the proxy binary uploaded; possible, not cheap).
   Consequence: pressing Stop would not stop the model call; the turn runs to its end and is billed.
   Options for the design thread: (a) an explicit stop route that sets a per-turn flag in shared
   storage (Postgres) which the agent loop checks between stream chunks, since a stop request can
   land on another instance; (b) the Build Output route above; (c) ask Vercel to add go to the
   skip list or a project-level setting. Worth checking what the TypeScript APIs do today (do they
   set `supportsCancellation`? if not, they have the same gap).
2. **800 s cut is a bare EOF.** At the limit the client sees the stream end cleanly with no `[DONE]`
   and no error event. The Go server should set its own turn deadline under 800 s (say 780 s) and
   send `finish` or `error` itself, and clients must treat a stream without `finish` as cut off.
3. **maxDuration** comes from the project default (`resourceConfig.functionDefaultTimeout`), since
   `vercel.json` `functions` is refused for the go preset. Set it per project, not in the repo.
4. **Writes succeed after the client left.** No write error was ever returned, so "write failed"
   cannot stand in for cancellation either.

Not measured yet: cold start (the first request after deploy took ~360 ms to headers including the
share-link redirect); measure against the TypeScript endpoint in step 6.

## Left running

Project `kit-go-chat-spike` (keep for steps 1 to 5; no keys set yet). Sandbox stopped. Share link
expires 2026-12-08 00:26 UTC.
