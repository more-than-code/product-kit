/* Spike step 5: Briefed's real ChatSession against the Go chat spike. Not part of Briefed. */
import { spawn, type ChildProcess } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { afterAll, beforeAll, beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { ChatSession, STOPPED_NOTE, INTERRUPTED_NOTE } from './chat-session.svelte';

const BIN = process.env.SPIKE_BIN!;
const RECORDED = process.env.SPIKE_RECORDED!;
const realFetch = globalThis.fetch;
const servers: ChildProcess[] = [];
const logs: string[] = [];

function start(port: number, env: Record<string, string> = {}): Promise<void> {
  const p = spawn(BIN, [], { env: { ...process.env, PORT: String(port), ...env } });
  servers.push(p);
  p.stderr.on('data', (d) => logs.push(String(d)));
  return new Promise((r) => p.stderr.once('data', () => r()));
}

function storage(): Storage {
  const store = new Map<string, string>();
  return {
    getItem: (k) => store.get(k) ?? null, setItem: (k, v) => void store.set(k, v),
    removeItem: (k) => void store.delete(k), clear: () => store.clear(),
    key: (i) => [...store.keys()][i] ?? null, get length() { return store.size; }
  };
}

let base = 'http://127.0.0.1:8941';
let fakeWords = 12;
let recorded = false;
const stops: unknown[] = [];

beforeAll(async () => {
  await start(8941);
  await start(8942, { TURN_DEADLINE_SECONDS: '2' });
});
afterAll(() => servers.forEach((p) => p.kill()));

beforeEach(() => {
  vi.stubGlobal('sessionStorage', storage());
  vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => setTimeout(() => cb(0), 0));
  vi.stubGlobal('cancelAnimationFrame', (id: number) => clearTimeout(id));
  /* Briefed's relative paths go to the spike; the body gains the spike's provider choice only. */
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
    if (url === '/api/chat' && recorded) {
      return new Response(readFileSync(RECORDED), { headers: { 'content-type': 'text/event-stream' } });
    }
    if (url === '/api/chat') {
      const body = { ...JSON.parse(String(init?.body)), provider: 'fake', fakeWords };
      return realFetch(base + url, { ...init, body: JSON.stringify(body) });
    }
    if (url.startsWith('/api/chat/turns/')) {
      const res = await realFetch(base + url, init);
      const j = await res.clone().json();
      stops.push(j);
      return res;
    }
    return new Response('{}', { status: 404 });
  }));
});
afterEach(() => { vi.unstubAllGlobals(); recorded = false; base = 'http://127.0.0.1:8941'; });

describe('Briefed ChatSession on the Go spike', () => {
  it('streams text and a tool call to a finished reply', async () => {
    fakeWords = 12;
    const s = new ChatSession({ kind: 'home', session: 's1' });
    await s.send('add 1 and 2');
    expect(s.error).toBeFalsy();
    const last = s.messages.at(-1)!;
    expect(last.role).toBe('assistant');
    expect(last.content.split(' ').length).toBeGreaterThanOrEqual(12);
    console.log('reply:', JSON.stringify(last).slice(0, 300));
  });

  it('a recorded Anthropic turn (reasoning, tool) reads to text', async () => {
    recorded = true;
    const s = new ChatSession({ kind: 'home', session: 's2' });
    await s.send('add 1 and 2');
    expect(s.error).toBeFalsy();
    console.log('recorded reply:', JSON.stringify(s.messages.at(-1)));
    expect(s.messages.at(-1)!.content).toContain('It is 3.');
  });

  it('Stop calls the stop route, which stops the turn on the server', async () => {
    fakeWords = 400;
    const s = new ChatSession({ kind: 'home', session: 's3' });
    const sending = s.send('count');
    await vi.waitFor(() => expect((s.messages.at(-1)?.content ?? '').length).toBeGreaterThan(5), { timeout: 5000 });
    s.stop();
    await sending;
    await vi.waitFor(() => expect(stops.length).toBe(1));
    expect(stops[0]).toMatchObject({ stopped: true });
    expect(s.messages.at(-1)!.content).toContain(STOPPED_NOTE);
    await vi.waitFor(() => expect(logs.join('')).toContain('"end":"stopped"'), { timeout: 3000 });
  });

  it('the server deadline arrives as abort and gets the interrupted note', async () => {
    base = 'http://127.0.0.1:8942';
    fakeWords = 400;
    const s = new ChatSession({ kind: 'home', session: 's4' });
    await s.send('count');
    expect(s.error).toBeFalsy();
    expect(s.messages.at(-1)!.content).toContain(INTERRUPTED_NOTE);
  });
});
