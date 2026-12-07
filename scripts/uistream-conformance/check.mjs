// Reads every golden UI message stream under server/ (testdata/*.sse) the way
// the apps' clients do (parseJsonEventStream + uiMessageChunkSchema +
// readUIMessageStream), with every ai version in package.json (aiNN aliases).
// A stream must have no invalid chunk. A stream error is expected only in a
// file whose name contains "error", and an abort only in one whose name
// contains "stopped" or "abort".
// Usage: node check.mjs [root]   (root defaults to ../../server)
import { readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';

const here = new URL('.', import.meta.url).pathname;
const root = resolve(process.argv[2] ?? join(here, '../../server'));
const versions = Object.keys(JSON.parse(readFileSync(join(here, 'package.json'))).dependencies).filter((d) => /^ai\d+$/.test(d));

function streams(dir) {
  const out = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) out.push(...streams(p));
    else if (e.name.endsWith('.sse') && dir.endsWith('testdata')) out.push(p);
  }
  return out;
}

async function read(pkg, file) {
  const { parseJsonEventStream, uiMessageChunkSchema, readUIMessageStream } = await import(pkg);
  const body = new Blob([readFileSync(file)]).stream();
  let invalid = 0;
  let aborted = false;
  const chunks = parseJsonEventStream({ stream: body, schema: uiMessageChunkSchema }).pipeThrough(
    new TransformStream({
      transform(part, c) {
        if (!part.success) {
          invalid++;
          return;
        }
        if (part.value?.type === 'abort') aborted = true;
        c.enqueue(part.value);
      },
    }),
  );
  let streamError = null;
  let last = null;
  try {
    for await (const m of readUIMessageStream({ stream: chunks, terminateOnError: true, onError: (e) => (streamError = String(e)) })) last = m;
  } catch (e) {
    streamError ??= String(e);
  }
  return { invalid, aborted, streamError, parts: last?.parts?.map((p) => p.type) ?? [] };
}

const files = streams(root).sort();
if (files.length === 0 || versions.length === 0) {
  console.error(`nothing to check: ${files.length} streams, ${versions.length} ai versions`);
  process.exit(1);
}
let failed = 0;
for (const file of files) {
  const name = file.slice(root.length + 1);
  const base = name.split('/').pop();
  const wantError = base.includes('error');
  const wantAbort = base.includes('stopped') || base.includes('abort');
  for (const pkg of versions) {
    const got = await read(pkg, file);
    const ok = got.invalid === 0 && !!got.streamError === wantError && got.aborted === wantAbort && got.parts.length > 0;
    if (!ok) failed++;
    console.log(`${ok ? 'ok  ' : 'FAIL'} ${pkg} ${name}: invalid=${got.invalid} aborted=${got.aborted} error=${got.streamError} parts=${got.parts.join(',')}`);
  }
}
console.log(`${files.length} streams x ${versions.length} ai versions, ${failed} failed`);
process.exit(failed ? 1 : 0);
