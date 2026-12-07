// Reads recorded UI message streams the way Briefed and Tutored do
// (parseJsonEventStream + uiMessageChunkSchema + readUIMessageStream), at both
// pinned ai versions, and reports schema failures, stream errors and the final
// message. With two files, also checks that both end in the same message.
// Usage: node check.mjs <stream.sse> [reference.sse]
import { readFileSync } from 'node:fs';

async function read(pkg, file) {
  const { parseJsonEventStream, uiMessageChunkSchema, readUIMessageStream } = await import(pkg);
  const body = new Blob([readFileSync(file)]).stream();
  let invalid = 0, aborted = false;
  const chunks = parseJsonEventStream({ stream: body, schema: uiMessageChunkSchema }).pipeThrough(
    new TransformStream({
      transform(part, c) {
        if (!part.success) { invalid++; return; }
        if (part.value?.type === 'abort') aborted = true;
        c.enqueue(part.value);
      },
    }),
  );
  let streamError = null, last = null;
  for await (const m of readUIMessageStream({ stream: chunks, terminateOnError: true, onError: (e) => { streamError = String(e); } })) last = m;
  if (last) last = { ...last, id: '<id>' };
  return { invalid, aborted, streamError, message: last };
}

const [file, ref] = process.argv.slice(2);
let ok = true;
for (const pkg of ['ai77', 'ai14']) {
  const got = await read(pkg, file);
  console.log(`${pkg} ${file}: invalid=${got.invalid} aborted=${got.aborted} error=${got.streamError} parts=${got.message?.parts?.map((p) => p.type).join(',')}`);
  if (got.invalid || got.streamError) ok = false;
  if (ref) {
    const want = await read(pkg, ref);
    const same = JSON.stringify(got.message) === JSON.stringify(want.message);
    console.log(`${pkg} same final message as ${ref}: ${same}`);
    if (!same) { ok = false; console.log(JSON.stringify(got.message), '\n', JSON.stringify(want.message)); }
  }
}
process.exit(ok ? 0 : 1);
