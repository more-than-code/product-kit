// Live provider turns against the deployment, with timings.
// node live.mjs <base> <provider>   Env COOKIE: the deployment's _vercel_jwt cookie line.
const [base, provider = 'anthropic'] = process.argv.slice(2);
const headers = { 'content-type': 'application/json', cookie: process.env.COOKIE ?? '' };
const user = (text) => ({ role: 'user', parts: [{ type: 'text', text }] });

async function turn(label, messages, extra = {}, stopAfterMs = 0) {
	const turnId = crypto.randomUUID();
	const t0 = performance.now();
	const res = await fetch(`${base}/api/chat`, { method: 'POST', headers, body: JSON.stringify({ provider, turnId, messages, ...extra }) });
	const r = { label, status: res.status, headersMs: Math.round(performance.now() - t0), instance: res.headers.get('x-spike-instance'), types: {}, invalid: 0, text: '' };
	if (stopAfterMs) setTimeout(() => fetch(`${base}/api/chat/turns/${turnId}/stop`, { method: 'POST', headers }).then((x) => x.json()).then((j) => (r.stop = j)), stopAfterMs);
	const reader = res.body.getReader();
	const dec = new TextDecoder();
	let buf = '';
	for (;;) {
		const { value, done } = await reader.read();
		if (done) break;
		buf += dec.decode(value, { stream: true });
		let i;
		while ((i = buf.indexOf('\n\n')) >= 0) {
			const line = buf.slice(0, i); buf = buf.slice(i + 2);
			if (line === 'data: [DONE]') { r.done = true; continue; }
			let c;
			try { c = JSON.parse(line.slice(6)); } catch { r.invalid++; continue; }
			r.firstChunkMs ??= Math.round(performance.now() - t0);
			r.types[c.type] = (r.types[c.type] ?? 0) + 1;
			if (c.type === 'text-delta') { r.firstTextMs ??= Math.round(performance.now() - t0); r.text += c.delta; }
			if (c.type === 'reasoning-delta') r.firstReasoningMs ??= Math.round(performance.now() - t0);
			if (c.type === 'tool-input-available') (r.tools ??= []).push(c.toolName + ' ' + JSON.stringify(c.input));
			if (c.type === 'tool-output-available') (r.outputs ??= []).push(JSON.stringify(c.output).slice(0, 120));
			if (c.type === 'source-url') (r.sources ??= []).push(c.url);
			if (c.type === 'finish' || c.type === 'abort' || c.type === 'error') r.end = c.type + ':' + (c.finishReason ?? c.reason ?? c.errorText);
		}
	}
	r.totalMs = Math.round(performance.now() - t0);
	r.text = r.text.slice(0, 200);
	console.log(JSON.stringify(r));
	return r;
}

const q1 = 'Use the add tool to add 17 and 25, then tell me the sum in one sentence.';
const a = await turn('tool', [user(q1)], { effort: 'medium' });
await turn('tool-second-turn', [user(q1), { role: 'assistant', parts: [{ type: 'text', text: a.text }] }, user('Now add 100 to that, with the tool again.')], { effort: 'medium' });
await turn('web-search', [user('Search the web: what is the latest stable Go release? Answer in one sentence with the version.')], { effort: 'low' });
await turn('stop', [user('Write a 600-word story about a lighthouse keeper.')], { effort: 'low' }, 2500);
for (let i = 0; i < 5; i++) await turn('ttft-' + i, [user('Say hello in five words.')], { effort: 'low' });
