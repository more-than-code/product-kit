// The stop measurement: how many stops reach the instance holding the turn.
// node stops.mjs <base> <mode: spaced|ramp|burst> [n=50]
// Env COOKIE: the deployment's _vercel_jwt cookie line.
const [base, mode = 'spaced', n = '50'] = process.argv.slice(2);
const headers = { 'content-type': 'application/json', cookie: process.env.COOKIE ?? '' };

async function turn() {
	const turnId = crypto.randomUUID();
	const res = await fetch(`${base}/api/chat`, {
		method: 'POST', headers,
		body: JSON.stringify({ provider: 'fake', fakeWords: 200, turnId, messages: [{ role: 'user', parts: [{ type: 'text', text: 'count' }] }] }),
	});
	const t = { turnId, status: res.status, instance: res.headers.get('x-spike-instance'), end: null };
	const reader = res.body.getReader();
	const dec = new TextDecoder();
	let buf = '', first;
	const firstChunk = new Promise((r) => (first = r));
	t.done = (async () => {
		for (;;) {
			const { value, done } = await reader.read();
			if (done) break;
			buf += dec.decode(value, { stream: true });
			first();
			let i;
			while ((i = buf.indexOf('\n\n')) >= 0) {
				const line = buf.slice(0, i); buf = buf.slice(i + 2);
				if (!line.startsWith('data: ') || line === 'data: [DONE]') continue;
				const c = JSON.parse(line.slice(6));
				if (c.type === 'abort') t.end = 'abort:' + c.reason;
				if (c.type === 'finish') t.end ??= 'finish';
			}
		}
		first();
	})();
	await firstChunk;
	return t;
}

async function stop(t) {
	const res = await fetch(`${base}/api/chat/turns/${t.turnId}/stop`, { method: 'POST', headers });
	const body = await res.json().catch(() => ({}));
	t.stop = { status: res.status, stopped: body.stopped, instance: body.instance };
}

const turns = [];
if (mode === 'burst') {
	turns.push(...(await Promise.all(Array.from({ length: +n }, turn))));
	await new Promise((r) => setTimeout(r, 2000));
	await Promise.all(turns.map(stop));
} else if (mode === 'ramp') {
	// One new turn a second, each stopped 3 s after its first chunk: up to ~50 turns running at once.
	await Promise.all(Array.from({ length: +n }, async (_, i) => {
		await new Promise((r) => setTimeout(r, i * 1000));
		const t = await turn();
		await new Promise((r) => setTimeout(r, 3000));
		await stop(t);
		turns.push(t);
	}));
} else {
	for (let i = 0; i < +n; i++) {
		const t = await turn();
		await new Promise((r) => setTimeout(r, 1000));
		await stop(t);
		turns.push(t);
	}
}
await Promise.all(turns.map((t) => t.done));
const same = turns.filter((t) => t.stop.instance === t.instance).length;
const stopped = turns.filter((t) => t.stop.stopped).length;
const aborted = turns.filter((t) => t.end === 'abort:stopped').length;
const instances = new Set(turns.map((t) => t.instance));
const stopInstances = new Set(turns.map((t) => t.stop.instance));
console.log(JSON.stringify({ mode, n: turns.length, stop_reached_turn_instance: same, stopped_true: stopped, stream_ended_stopped: aborted,
	turn_instances: instances.size, stop_instances: stopInstances.size,
	misses: turns.filter((t) => t.end !== 'abort:stopped').map((t) => ({ turn: t.instance, stop: t.stop, end: t.end })) }, null, 1));
