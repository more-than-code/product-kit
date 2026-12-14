# github.com/more-than-code/product-kit/server/llm release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move.

## v0.2.0 — 2026-12-13

- `anthropic`: reports the answering model and 1-hour cache writes for the usage meter; 1-hour writes seen only in `message_delta` count as 5-minute writes.
- Requires `server` v0.13.0.
- Not breaking.

## v0.1.0 — 2026-12-07

- First release: `anthropic`, the Claude adapter for `server/agent` (streaming, tools, thinking, cache usage), tested on recorded Claude streams. Requires `server` v0.6.0.
