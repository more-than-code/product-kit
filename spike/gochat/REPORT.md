# Go chat spike report, steps 1 to 5 (2026-12-07, final)

Status: done. Every check passes, live on Vercel with Anthropic, except the OpenAI turn, which was
dropped (Joe, 2026-12-07: OpenAI is used only for speech, not chat) and the comparison with
Briefed's TypeScript endpoint, which needs a signed-in Briefed session this environment does not
have. Step 0: `step0/REPORT.md`.

Deployment for the live checks: `dpl_D1KBXaYVXmMpx2A3nKDj6Gf4DnyV` (branch head 6336fd8, preset
`go`, syd1, project default timeout 800 s), built straight from this branch (`create_deployment`
`gitSource` with `rootDirectory spike/gochat`). Client: a Vercel Sandbox in syd1 through a share
link. Live turns use the fake provider (`"provider":"fake"`), which runs the real loop, tool and
stream writer with canned words.

| Step | Check | Result | Evidence |
|---|---|---|---|
| 1 | Go writer emits the AI SDK UI message stream | **pass** | `uistream/uistream_test.go`: a tool turn byte-identical to `ai` 7.0.77 and 7.0.14 output; `conformance/check.mjs` reads every Go stream with 0 invalid chunks and the same final message at both versions |
| 2 | Anthropic loop: stream, adaptive thinking (summarized), effort, cached system, eager tool input, web search 20260318, tool round trip, usage | **pass** (live) | live table below; `TestAnthropicToolTurn` against a recorded Messages SSE also asserts the request shape and that the thinking signature and `tool_result` go back in the second call |
| 2 | Stop route (`POST /api/chat/turns/{turn}/stop`, client UUID, early stop kept 60 s) | **pass** (local and live) | `TestStopEndsTurn`; live 50-stop runs below; stream ends `abort` `stopped` |
| 2 | Server ends its own turn at 780 s | **pass** (local and live) | `TestDeadlineEndsTurn`; live 850 s fake turn ended at 780 s with `abort` `deadline` then `[DONE]` |
| 3 | OpenAI Chat Completions turn through the same loop | **dropped** (passes locally only) | Joe: OpenAI is for speech only. `TestOpenAIToolTurn` passes against a recorded stream; the adapter stays on this branch and is not lifted into the kit (see finding 8) |
| 4 | The save completes after the client leaves | **pass** (live) | client left at 3 s (curl exit 28); log `turn.saved` `end:finish` `duration_ms:10001` |
| 5 | Briefed web client | **pass** | Briefed's real `ChatSession` (bfd-webapp be4dee4) in Vitest against the local spike: text and tool turn, recorded Anthropic turn with reasoning, Stop calls the stop route and the server stops the turn, server deadline shows Briefed's interrupted note (`step5/briefed-session.test.ts`) |
| 5 | Tutored web client | **pass** (reader) | ChatCanvas uses `parseJsonEventStream` + `uiMessageChunkSchema` + `readUIMessageStream` at `ai` 7.0.14, which is what `check.mjs` runs; the component itself was not mounted |
| 5 | Tutored Flutter client | **pass** | mobile's own `sse.dart` + `UiMessageStreamReducer` (ttd-mobileapp, Dart 3.14.2 standalone) over all four Go streams: text and tool parts, `[DONE]` seen; it ignores reasoning, `abort` and `source-url` (`step5/tutored-mobile-check.dart`) |

## Live Anthropic turns (claude-haiku-5-5, deployment dpl_7HsuQDp51195L4koPWCttkaoyTDF)

Client `live/live.mjs` in a syd1 Sandbox; key `KIT_ANTHROPIC_API_KEY` (Preview, Sensitive). Times
are from the client: headers, first text delta, total. Usage comes from the server's `turn.saved` log.

| Turn | Result | Headers | First text | Total | Usage (cache read / write) |
|---|---|---|---|---|---|
| Tool: add 17 and 25 (effort medium), first request to a new deployment | `add {"a":17,"b":25}` -> `{"sum":42}`, "The sum of 17 and 25 is 42." | 416 ms (cold) | 1,948 ms | 1,983 ms | 6,384 / 6,464 |
| Second turn, same chat, tool again | `add {"a":42,"b":100}` -> 142 | 303 ms | 2,614 ms | 2,639 ms | 12,802 / 114 (cache hit) |
| Web search (effort low) | 4 server tool parts (web search runs inside code execution), all completed; 20 `source-url` parts; reasoning streamed; answer cites go.dev | 64 ms | 8,662 ms | 8,662 ms | 19,566 / 1,440, 2 searches |
| Stop after 2.5 s (600-word story) | stream ends `abort` `stopped` at 3.1 s; saved `end:stopped` with reasoning and 583 chars of text | 307 ms | 1,777 ms | 3,087 ms | |
| 5 short turns (effort low) | all `finish:stop` | 42-293 ms (median 45) | 610-873 ms (median 622) | median 708 ms | 6,364 / 0 |

The Go server adds little: warm headers in about 45 ms, cold about 420 ms. Time to first text is
the model's. Haiku at effort medium or low did not think on the tool turns (adaptive thinking chose
not to); it did think on web search and the story, and those reasoning parts streamed.

Comparison with Briefed's TypeScript endpoint: **not run.** Its `/api/chat` needs a signed-in
Briefed session, and this environment has none. A like-for-like check needs someone signed in to
time the same short prompt on Briefed Free (also claude-haiku-5-5); the Go numbers above are the side
to compare against.

## The stop measurement (decides the shared flag)

`stops/stops.mjs` starts fake turns with a client turn id, posts the stop, and compares the
instance that ran the turn (`X-Spike-Instance`) with the one that answered the stop.

| Run | Turns | Instances running turns | Stops that reached the turn |
|---|---|---|---|
| spaced: one turn at a time, stop after 1 s | 50 | 1 | **50 / 50** |
| spaced, again later | 20 | 1 | **20 / 20** |
| ramp: one new turn a second, each stopped after 3 s (up to ~50 running) | 50 | 2 | **47 / 50** |
| burst: 50 turns at once, stop after 2 s | 50 | 44 | **1 / 50** |

A missed stop lets the turn run to its end (the misses ended `finish`). At low traffic the
in-process registry works; as soon as Vercel adds instances it misses, and a cold burst spreads
turns over almost one instance each. So the stop needs a shared flag (the Postgres one from the
design) before real traffic; the `turns.Registry` interface already has the shape for it.

## Findings

1. **maxDuration is a project setting** (`functionDefaultTimeout` 800), not in the repo: the go
   preset refuses `vercel.json` `functions`.
2. **Disconnect never cancels**, and writes to a gone client never fail (`client_gone` stays false in
   the save log), as step 0 found. Tutored web and Flutter only abort the fetch on Stop, so with this
   server their turn runs on after Stop: adding the stop route call is a contract addition for the
   Tutored port.
3. **800 s cut is a bare EOF**; the server's 780 s deadline sends `abort` `deadline` itself.
4. **openai-go v3.75+ needs Go 1.26**; the spike pins v3.74.0 to keep `go 1.25.0` (the kit's limit).
5. **Web search results**: Briefed's client reads sources from a tool output `{sources:[{url,title}]}`;
   the spike maps Anthropic's web search to `tool-output-available` plus `source-url` parts. The
   kit's agent package should let the app shape provider tool output.
6. **Request bodies are the app's**: Briefed and Tutored send different `messages` shapes (Tutored's
   assistant `content` can be an array of its own parts). The kit should own the stream and loop,
   not the request body.
7. Deploys from the branch need `rootDirectory` on every `create_deployment` call; it was not kept
   as a project setting.
8. **OpenAI chat adapter dropped.** Joe says OpenAI is speech only. Note for the design: ttd-backend
   `src/llm.ts` (f9dd357) still defaults chat to `gpt-5.6-luna` through an OpenAI-compatible gateway
   (`LLM_BASE_URL`), with any `claude-` id routed to Anthropic. If production sets Claude ids for
   every plan, the Tutored port needs only the Anthropic adapter; confirm the production model ids
   at the port.
9. **Web search 20260318 runs its searches from a code execution step.** The live run showed
   `code_execution` server tool parts whose results were not mapped, so they stayed at
   `input-available`. Fixed in 7630294 (any `*_tool_result` block with a `tool_use_id` becomes
   `tool-output-available`); re-run live: 4 of 4 parts completed. The kit adapter needs this.
10. **Usage on a stopped turn is short**: output tokens are counted only when `message_delta`
    arrives, so a stopped turn logs output 2. Billing-grade usage on Stop needs an estimate or the
    count from the deltas.
11. **Cache works with no extra code**: system prompt, tool definitions and web search come to about
    6.4k cached tokens; the second turn read 12.8k from cache.
12. The key is read as `KIT_ANTHROPIC_API_KEY` first, then `ANTHROPIC_API_KEY`, so the project can
    keep the standard name for other tools.

## Size

Non-test Go: `uistream` 163 lines, `agent` 588 (loop, Anthropic, OpenAI, fake, toy tools), `turns` 66,
`main` package 285.
