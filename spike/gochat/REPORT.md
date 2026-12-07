# Go chat spike report, steps 1 to 5 (2026-12-07, interim)

Status: everything that needs no model key is done and passing. Live Anthropic and OpenAI turns
(and real time-to-first-token) wait on `ANTHROPIC_API_KEY` and `OPENAI_API_KEY` in the Vercel
project `kit-go-chat-spike`; Joe has put that off for now. Step 0: `step0/REPORT.md`.

Deployment for the live checks: `dpl_D1KBXaYVXmMpx2A3nKDj6Gf4DnyV` (branch head 6336fd8, preset
`go`, syd1, project default timeout 800 s), built straight from this branch (`create_deployment`
`gitSource` with `rootDirectory spike/gochat`). Client: a Vercel Sandbox in syd1 through a share
link. Live turns use the fake provider (`"provider":"fake"`), which runs the real loop, tool and
stream writer with canned words.

| Step | Check | Result | Evidence |
|---|---|---|---|
| 1 | Go writer emits the AI SDK UI message stream | **pass** | `uistream/uistream_test.go`: a tool turn byte-identical to `ai` 7.0.77 and 7.0.14 output; `conformance/check.mjs` reads every Go stream with 0 invalid chunks and the same final message at both versions |
| 2 | Anthropic loop: stream, adaptive thinking (summarized), effort, cached system, eager tool input, web search 20260318, tool round trip, usage | **pass locally**; live waits on key | `TestAnthropicToolTurn` against a recorded Messages SSE: thinking signature and `tool_result` carried into the second call; request shape asserted |
| 2 | Stop route (`POST /api/chat/turns/{turn}/stop`, client UUID, early stop kept 60 s) | **pass** (local and live) | `TestStopEndsTurn`; live 50-stop runs below; stream ends `abort` `stopped` |
| 2 | Server ends its own turn at 780 s | **pass** (local and live) | `TestDeadlineEndsTurn`; live 850 s fake turn ended at 780 s with `abort` `deadline` then `[DONE]` |
| 3 | OpenAI Chat Completions turn (Tutored's setup: gpt-5.6-luna, reasoning effort none with tools, include_usage) through the same loop | **pass locally**; live waits on key | `TestOpenAIToolTurn` against a recorded Chat Completions SSE: tool call carried back as a `tool` message; both `ai` versions read the stream |
| 4 | The save completes after the client leaves | **pass** (live) | client left at 3 s (curl exit 28); log `turn.saved` `end:finish` `duration_ms:10001` |
| 5 | Briefed web client | **pass** | Briefed's real `ChatSession` (bfd-webapp be4dee4) in Vitest against the local spike: text and tool turn, recorded Anthropic turn with reasoning, Stop calls the stop route and the server stops the turn, server deadline shows Briefed's interrupted note (`step5/briefed-session.test.ts`) |
| 5 | Tutored web client | **pass** (reader) | ChatCanvas uses `parseJsonEventStream` + `uiMessageChunkSchema` + `readUIMessageStream` at `ai` 7.0.14, which is what `check.mjs` runs; the component itself was not mounted |
| 5 | Tutored Flutter client | **pass** | mobile's own `sse.dart` + `UiMessageStreamReducer` (ttd-mobileapp, Dart 3.14.2 standalone) over all four Go streams: text and tool parts, `[DONE]` seen; it ignores reasoning, `abort` and `source-url` (`step5/tutored-mobile-check.dart`) |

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

## Size

Non-test Go: `uistream` 163 lines, `agent` 579 (loop, Anthropic, OpenAI, fake, toy tools), `turns` 66,
`main` package 281.

## Waits on the keys

Live Anthropic turn (text, reasoning, tool, web search, cache read on the second turn), live OpenAI
turn, real time-to-first-token and cold start compared with the TypeScript endpoints.
