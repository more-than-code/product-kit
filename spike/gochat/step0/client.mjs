// Step 0 client: reads /stream and reports arrival gaps, so buffering shows up.
// Usage: node client.mjs <url> [abortAfterSeconds]  (COOKIE env: optional Cookie header)
const [url, abortAfter] = process.argv.slice(2);
const ac = new AbortController();
if (abortAfter) setTimeout(() => ac.abort(), Number(abortAfter) * 1000);
const t0 = performance.now();
const res = await fetch(url, { signal: ac.signal, headers: process.env.COOKIE ? { cookie: process.env.COOKIE } : {} });
const firstByte = performance.now() - t0;
console.log(`status=${res.status} type=${res.headers.get('content-type')} headers_ms=${firstByte.toFixed(0)}`);
const dec = new TextDecoder();
let buf = '', events = 0, lastSeq = 0, done = false, prev = null, end = 'eof';
const gaps = [];
let lastReport = 0;
try {
  for await (const chunk of res.body) {
    const now = performance.now();
    buf += dec.decode(chunk, { stream: true });
    let i;
    while ((i = buf.indexOf('\n\n')) >= 0) {
      const ev = buf.slice(0, i); buf = buf.slice(i + 2);
      if (ev === 'data: [DONE]') { done = true; continue; }
      const m = ev.match(/"seq":(\d+)/); if (!m) continue;
      events++; lastSeq = Number(m[1]);
      if (prev !== null) gaps.push(now - prev);
      prev = now;
    }
    if (now - lastReport > 60000) { console.log(`t=${((now - t0) / 1000).toFixed(0)}s events=${events}`); lastReport = now; }
  }
} catch (e) { end = e.name === 'AbortError' ? 'aborted-by-client' : `error: ${e.message}`; }
gaps.sort((a, b) => a - b);
const q = (p) => gaps.length ? gaps[Math.min(gaps.length - 1, Math.floor(p * gaps.length))].toFixed(0) : '-';
console.log(JSON.stringify({ end, done, events, lastSeq, total_s: ((performance.now() - t0) / 1000).toFixed(1),
  gap_ms: { min: q(0), p50: q(0.5), p99: q(0.99), max: q(1) } }));
