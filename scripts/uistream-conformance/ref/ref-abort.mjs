// The TypeScript SDK's stream for a turn stopped mid-text (streamText with abortSignal), the reference for Go's Stop.
// Usage: AI_PKG=ai77 node ref/ref-abort.mjs > ../../server/uistream/testdata/ts77-abort.sse
const pkg = process.env.AI_PKG ?? 'ai77';
const { streamText } = await import(pkg);
const { MockLanguageModelV4 } = await import(pkg + '/test');
const ac = new AbortController();
const model = new MockLanguageModelV4({
  doStream: async ({ abortSignal }) => ({
    stream: new ReadableStream({
      async start(c) {
        c.enqueue({ type: 'stream-start', warnings: [] });
        c.enqueue({ type: 'text-start', id: 't1' });
        c.enqueue({ type: 'text-delta', id: 't1', delta: 'Partial ' });
        setTimeout(() => ac.abort(), 20);
        abortSignal?.addEventListener('abort', () => c.error(abortSignal.reason));
      },
    }),
  }),
});
const result = streamText({ model, prompt: 'x', abortSignal: ac.signal });
process.stdout.write(await result.toUIMessageStreamResponse().text());
