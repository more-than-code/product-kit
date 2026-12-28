# github.com/more-than-code/product-kit/server/llm release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move.

## v0.7.0 — 2026-12-28

- `anthropic`: what a chat under `server/guardrail` needs from Claude. `TurnModel` makes the model of each turn from what passed the checks and nothing else, `TopicCheck` makes the topic check's call, and `ErrorStatus` reads the HTTP status from a failed call's error, for a log that must not hold the error's text.
- Requires `server` v0.73.0 (before: v0.20.0).
- Not breaking: additions only, no new dependency.

## v0.6.0 — 2026-12-27

- `anthropic`: `CheckKey` asks whether a Claude key works with a model, without sending a message (README, "Check a key before it is saved"). It reads the model's entry, once and for five seconds at most, and answers `ErrKeyRefused`, `ErrModelUnavailable` or `ErrUnavailable`, never with the key or Anthropic's own words.
- Not breaking: additions only, no new dependency, and `server` v0.20.0 as before.

## v0.5.0 — 2026-12-17

- `anthropic`: a step's `Request.Note` (server v0.20.0, from `agent.Options.PrepareStep`) is appended to `Messages` and kept, so no later request edits the history: as a system message after the conversation (no beta header) on Opus 4.8 and later, Fable, Mythos, Sonnet 5.5 and Haiku 5.5; as a text block ending the last user message (or a user message after a paused step) on Sonnet 5, older models, and Sonnet 5.5 with `Fallbacks`, which may fall back to Sonnet 5.
- Requires `server` v0.20.0.
- Not breaking: a request with no note is as before.

## v0.4.0 — 2026-12-14

- `anthropic`: a tool's `SchemaJSON` (server v0.18.0) is sent as its `input_schema` as written, keys in order, in place of `Schema`.
- Requires `server` v0.18.0, so stream parts are written without HTML escaping (`<`, `>`, `&` as is).
- Not breaking: a tool without `SchemaJSON` sends `Schema` as before.

## v0.3.1 — 2026-12-14

- `anthropic`: `Model.Call` sends no cache mark for the conversation or `System`, so a one-shot call is no longer billed a cache write it never reads back. A `SystemBlocks` block with `Cache` keeps its mark. `Stream` is unchanged.
- Not breaking: requests change only in their cache marks; replies and fields are as before.

## v0.3.0 — 2026-12-14

- `anthropic`: `Model.Call` runs one call with no tools and returns a `Reply` (text, finish reason, refused, answering model, usage, and `CutOff` and `Bytes` for a cut-off call), with an optional callback for each text delta.
- `anthropic`: `Fallbacks` sends the server-side refusal fallback (`fallbacks: "default"`, beta `server-side-fallback-2026-07-01`; not for Haiku). Thinking and tool calls before a fallback are not sent back or run, and the answering model is the fallback's.
- `anthropic`: `RefusalText` ends a refused step with that text and finish reason `content-filter` (`FinishContentFilter`).
- `anthropic`: `SystemBlocks` sends the system prompt as blocks, each with or without a cache mark, in place of `System`.
- Not breaking: with the new fields unset, requests and streams are as before.

## v0.2.0 — 2026-12-13

- `anthropic`: reports the answering model and 1-hour cache writes for the usage meter; 1-hour writes seen only in `message_delta` count as 5-minute writes.
- Requires `server` v0.13.0.
- Not breaking.

## v0.1.0 — 2026-12-07

- First release: `anthropic`, the Claude adapter for `server/agent` (streaming, tools, thinking, cache usage), tested on recorded Claude streams. Requires `server` v0.6.0.
