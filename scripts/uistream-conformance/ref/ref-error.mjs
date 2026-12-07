// The TypeScript SDK's stream for a turn whose model call fails mid-text, the reference for Go's error path.
// Usage: AI_PKG=ai77 node ref/ref-error.mjs > ../../server/uistream/testdata/ts77-error.sse
process.on('unhandledRejection', () => {});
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
        setTimeout(() => { c.enqueue({ type: 'error', error: new Error('boom') }); c.close(); }, 20);
        
      },
    }),
  }),
});
const result = streamText({ model, prompt: 'x', abortSignal: ac.signal });
process.stdout.write(await result.toUIMessageStreamResponse().text());
