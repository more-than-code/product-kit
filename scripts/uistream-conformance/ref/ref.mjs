// Writes the TypeScript SDK's UI message stream for a fixed tool turn, the reference the Go writer must match.
// Usage: AI_PKG=ai77 node ref/ref.mjs > ../../server/uistream/testdata/ts77-tool-turn.sse (ai77 = ai@7.0.77, ai14 = ai@7.0.14)
const pkg = process.env.AI_PKG ?? 'ai77';
const { streamText, tool, stepCountIs } = await import(pkg);
const { MockLanguageModelV4, convertArrayToReadableStream } = await import(pkg + '/test');
import { z } from 'zod';
const usage = { inputTokens: { total: 10, noCache: 10, cacheRead: 0, cacheWrite: 0 }, outputTokens: { total: 5, text: 5, reasoning: 0 } };
let call = 0;
const model = new MockLanguageModelV4({
  doStream: async () => {
    call++;
    const parts = call === 1 ? [
      { type: 'stream-start', warnings: [] },
      { type: 'reasoning-start', id: 'r1' }, { type: 'reasoning-delta', id: 'r1', delta: 'Think.' }, { type: 'reasoning-end', id: 'r1' },
      { type: 'text-start', id: 't1' }, { type: 'text-delta', id: 't1', delta: 'Adding ' }, { type: 'text-delta', id: 't1', delta: 'now.' }, { type: 'text-end', id: 't1' },
      { type: 'tool-input-start', id: 'call_1', toolName: 'add' }, { type: 'tool-input-delta', id: 'call_1', delta: '{"a":1,' }, { type: 'tool-input-delta', id: 'call_1', delta: '"b":2}' }, { type: 'tool-input-end', id: 'call_1' },
      { type: 'tool-call', toolCallId: 'call_1', toolName: 'add', input: '{"a":1,"b":2}' },
      { type: 'finish', finishReason: { unified: 'tool-calls', raw: 'tool_use' }, usage },
    ] : [
      { type: 'stream-start', warnings: [] },
      { type: 'text-start', id: 't2' }, { type: 'text-delta', id: 't2', delta: 'It is 3.' }, { type: 'text-end', id: 't2' },
      { type: 'finish', finishReason: { unified: 'stop', raw: 'end_turn' }, usage },
    ];
    return { stream: convertArrayToReadableStream(parts) };
  },
});
const result = streamText({
  model, prompt: 'add 1 and 2', stopWhen: stepCountIs(5),
  tools: { add: tool({ inputSchema: z.object({ a: z.number(), b: z.number() }), execute: async ({ a, b }) => ({ sum: a + b }) }) },
});
const res = result.toUIMessageStreamResponse();
process.stdout.write(await res.text());
