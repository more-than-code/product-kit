// The shared chat screen: the session, the conversation, the box and the panel.
import { flushSync, mount, tick, unmount, type ComponentProps } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ChatSession, messageText, type ChatMessage, type ChatSessionOptions } from "../lib/components/chat/index.js";
import { linkRule } from "../lib/components/chat/links.js";
import { forcePhone } from "../lib/phone.js";
import ChatFixture from "./ChatFixture.svelte";

type Chunk = Record<string, unknown>;
type Call = { url: string; body: Record<string, unknown> | undefined; signal?: AbortSignal | null };

const encoder = new TextEncoder();
const sse = (chunk: Chunk | string) => encoder.encode(`data: ${typeof chunk === "string" ? chunk : JSON.stringify(chunk)}\n\n`);

/** A reply written by the test, a chunk at a time. */
function live() {
	let controller!: ReadableStreamDefaultController<Uint8Array>;
	const body = new ReadableStream<Uint8Array>({ start: (c) => void (controller = c) });
	return {
		body,
		response: new Response(body, { headers: { "Content-Type": "text/event-stream" } }),
		write: (...chunks: (Chunk | string)[]) => chunks.forEach((chunk) => controller.enqueue(sse(chunk))),
		end: () => controller.close(),
		fail: () => controller.error(new Error("connection lost")),
	};
}
const start = (metadata?: Chunk): Chunk => ({ type: "start", messageId: "reply-1", ...(metadata && { messageMetadata: metadata }) });
const says = (text: string, id = "t1"): Chunk[] => [{ type: "text-start", id }, { type: "text-delta", id, delta: text }, { type: "text-end", id }];
const finish = (extra: Chunk = {}): Chunk => ({ type: "finish", finishReason: "stop", ...extra });
const calls = (toolName: string, output?: unknown): Chunk[] => [
	{ type: "tool-input-available", toolCallId: `call-${toolName}`, toolName, input: { id: "h1" } },
	...(output === undefined ? [] : [{ type: "tool-output-available", toolCallId: `call-${toolName}`, output }]),
];
function whole(...chunks: (Chunk | string)[]): Response {
	const reply = live();
	reply.write(...chunks, "[DONE]");
	reply.end();
	return reply.response;
}
const refused = (status: number, body: unknown, headers: Record<string, string> = {}) => new Response(JSON.stringify(body), { status, headers });

/** A session whose requests get `answers` in turn; the Stop route always answers 204. */
function session(answers: (Response | Error | (() => Response))[], options: Partial<ChatSessionOptions> = {}) {
	const asked: Call[] = [];
	const stops: string[] = [];
	const made = new ChatSession({
		url: "/api/chat",
		fetch: (async (input: RequestInfo | URL, init?: RequestInit) => {
			const url = String(input);
			if (url.endsWith("/stop")) {
				stops.push(url);
				return new Response(null, { status: 204 });
			}
			asked.push({ url, body: JSON.parse(String(init?.body)), signal: init?.signal });
			const answer = answers.shift();
			if (!answer) throw new Error("no answer left");
			if (answer instanceof Error) throw answer;
			const response = typeof answer === "function" ? answer() : answer;
			if (!response.ok || !response.body) return response;
			// A real fetch ends the body when its signal aborts.
			const reader = response.body.getReader();
			const body = new ReadableStream<Uint8Array>({
				start: (c) => init?.signal?.addEventListener("abort", () => c.error(new DOMException("stopped", "AbortError"))),
				async pull(c) {
					const { done, value } = await reader.read();
					if (init?.signal?.aborted) return;
					if (done) c.close();
					else c.enqueue(value);
				},
			});
			return new Response(body, { headers: response.headers });
		}) as typeof fetch,
		...options,
	});
	return { chat: made, asked, stops };
}
const idle = (chat: ChatSession) => vi.waitFor(() => expect(chat.busy).toBe(false));
const last = (chat: ChatSession) => chat.messages.at(-1)!;

describe("ChatSession", () => {
	it("sends the question with a turn id and keeps the reply", async () => {
		const ended = vi.fn();
		const { chat, asked } = session([whole(start(), ...says("**web-01** is offline."), finish())], { onend: ended });
		expect(chat.send("  What is wrong?  ")).toBe(true);
		expect(chat.busy).toBe(true);
		expect(messageText(chat.messages[0]!)).toBe("What is wrong?");
		await idle(chat);
		expect(asked[0]!.body).toEqual({ turn_id: expect.stringMatching(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/), text: "What is wrong?" });
		expect(chat.messages).toHaveLength(2);
		expect(last(chat)).toMatchObject({ id: "reply-1", role: "assistant" });
		expect(messageText(last(chat))).toBe("**web-01** is offline.");
		expect(last(chat).metadata?.end).toBeUndefined();
		expect(chat.problem).toBeUndefined();
		expect(ended).toHaveBeenCalledOnce();
	});

	it("shows the reply while it is written", async () => {
		const reply = live();
		const { chat } = session([reply.response]);
		chat.send("Hi");
		reply.write(start(), { type: "text-start", id: "t" }, { type: "text-delta", id: "t", delta: "Hel" });
		await vi.waitFor(() => expect(messageText(last(chat))).toBe("Hel"));
		expect(chat.busy).toBe(true);
		reply.write({ type: "text-delta", id: "t", delta: "lo" }, finish());
		reply.end();
		await idle(chat);
		expect(messageText(last(chat))).toBe("Hello");
	});

	it("sends nothing for blank text or while a reply runs", async () => {
		const reply = live();
		const { chat, asked } = session([reply.response]);
		expect(chat.send("  \n ")).toBe(false);
		expect(chat.send("One")).toBe(true);
		expect(chat.send("Two")).toBe(false);
		expect(chat.retry()).toBe(false);
		await vi.waitFor(() => expect(asked).toHaveLength(1));
		expect(chat.messages).toHaveLength(1);
		reply.end();
		await idle(chat);
	});

	it.each([
		["the server's refusal", [start(), ...says("I can only help with Example."), finish({ messageMetadata: { end: "refused" } })], "refused"],
		["the server's deadline", [start(), ...says("Half"), { type: "abort", reason: "deadline" }], "deadline"],
		["a stop from another tab", [start(), ...says("Half"), { type: "abort", reason: "stopped" }], "stopped"],
		["the model's output limit", [start(), ...says("Half"), finish({ finishReason: "length" })], "length"],
		["an error part", [start(), ...says("Half"), { type: "error", errorText: "secret detail" }], "error"],
		["a stream that is cut off", [start(), ...says("Half")], "error"],
	])("keeps what was written and how it ended: %s", async (_, chunks, end) => {
		const { chat } = session([whole(...(chunks as Chunk[]))]);
		chat.send("Go");
		await idle(chat);
		expect(last(chat).metadata?.end).toBe(end);
		expect(messageText(last(chat))).not.toBe("");
		expect(chat.problem).toEqual(end === "error" ? { kind: "failed" } : undefined);
		expect(JSON.stringify(chat.messages)).not.toContain("secret detail");
	});

	it("keeps what was written when the connection is lost", async () => {
		const reply = live();
		const { chat } = session([reply.response]);
		chat.send("Go");
		reply.write(start(), ...says("Half"));
		await vi.waitFor(() => expect(messageText(last(chat))).toBe("Half"));
		reply.fail();
		await idle(chat);
		expect(messageText(last(chat))).toBe("Half");
		expect(chat.problem).toEqual({ kind: "failed" });
	});

	it("skips a part it does not know and one that is not JSON", async () => {
		const { chat } = session([whole(start(), "{oops", { type: "from-the-future", x: 1 }, ...says("Fine"), finish())]);
		chat.send("Go");
		await idle(chat);
		expect(messageText(last(chat))).toBe("Fine");
		expect(chat.problem).toBeUndefined();
	});

	it("tries a failed reply again in its place, telling the server it is the same question", async () => {
		const { chat, asked } = session([whole(start(), ...says("Half")), whole(start(), ...says("All of it"), finish())]);
		chat.send("Go");
		await idle(chat);
		expect(chat.retry()).toBe(true);
		await idle(chat);
		expect(asked[1]!.body).toMatchObject({ text: "Go", retry: true });
		expect(asked[1]!.body!.turn_id).not.toBe(asked[0]!.body!.turn_id);
		expect(chat.messages.map(messageText)).toEqual(["Go", "All of it"]);
	});

	it("counts a question as asked when the request itself is lost or the server breaks", async () => {
		const { chat, asked } = session([new TypeError("Failed to fetch"), refused(500, {}), whole(start(), ...says("Yes"), finish())]);
		chat.send("Go");
		await idle(chat);
		expect(chat.problem).toEqual({ kind: "failed" });
		expect(chat.messages).toHaveLength(1);
		chat.retry();
		await idle(chat);
		expect(chat.messages[0]!.metadata?.unsent).toBeUndefined();
		chat.retry();
		await idle(chat);
		expect(asked[2]!.body).toMatchObject({ retry: true });
		expect(messageText(last(chat))).toBe("Yes");
	});

	it.each([
		[401, { error: "unauthorized" }, "signed_out"],
		[409, { error: "chat_busy" }, "busy"],
		[413, {}, "too_long"],
		[400, { code: "message_too_long", msg: "x", payload: {} }, "too_long"],
		[402, { error: "usage_limit" }, "limit"],
		[429, { error: "rate_limited" }, "limit"],
		[403, { error: "forbidden" }, "failed"],
	])("marks a question refused with %i %j as not sent (%s)", async (status, body, kind) => {
		const { chat } = session([refused(status, body)]);
		chat.send("Go");
		await idle(chat);
		expect(chat.problem?.kind).toBe(kind);
		expect(chat.messages).toHaveLength(1);
		expect(chat.messages[0]!.metadata?.unsent).toBe(true);
		expect(chat.draft).toBe(kind === "too_long" ? "Go" : "");
	});

	it("leaves an unsent question out of the conversation a product sends, and sends it anew on a retry", async () => {
		const body = vi.fn(({ text, retry, messages }: { text: string; retry: boolean; messages: ChatMessage[] }) => ({ text, retry, before: messages.map(messageText) }));
		const { chat, asked } = session([refused(403, {}), whole(start(), ...says("A"), finish()), whole(start(), ...says("B"), finish())], { body });
		chat.send("One");
		await idle(chat);
		chat.retry();
		await idle(chat);
		expect(asked[1]!.body).toEqual({ text: "One", retry: false, before: [] });
		expect(chat.messages[0]!.metadata?.unsent).toBeUndefined();
		chat.send("Two");
		await idle(chat);
		expect(asked[2]!.body).toEqual({ text: "Two", retry: false, before: ["One", "A"] });
	});

	it("goes on with a stored conversation, and offers another try when its last reply failed", () => {
		const { chat } = session([], { messages: [{ id: "1", role: "user", parts: [{ type: "text", text: "Q" }] }, { id: "2", role: "assistant", parts: [], metadata: { end: "error" } }] });
		expect(chat.messages).toHaveLength(2);
		expect(chat.problem).toEqual({ kind: "failed" });
	});

	describe("stop", () => {
		it("ends the reply at once, keeps it, and tells the server which turn", async () => {
			const reply = live();
			const { chat, asked, stops } = session([reply.response]);
			chat.send("Go");
			reply.write(start(), ...says("Half"));
			await vi.waitFor(() => expect(messageText(last(chat))).toBe("Half"));
			chat.stop();
			await idle(chat);
			expect(last(chat).metadata?.end).toBe("stopped");
			expect(messageText(last(chat))).toBe("Half");
			expect(chat.problem).toBeUndefined();
			expect(stops).toEqual([`/api/chat/turns/${asked[0]!.body!.turn_id}/stop`]);
		});

		it("does nothing with no reply running", () => {
			const { chat, stops } = session([]);
			chat.stop();
			expect(stops).toEqual([]);
		});

		it("waits for the stopped turn to let go before the next question", async () => {
			vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
			const { chat, asked } = session([live().response, refused(409, { error: "chat_busy" }), refused(409, { error: "chat_busy" }), whole(start(), ...says("Next"), finish())]);
			chat.send("One");
			await vi.advanceTimersByTimeAsync(10);
			chat.stop();
			await vi.advanceTimersByTimeAsync(10);
			expect(chat.busy).toBe(false);
			chat.send("Two");
			await vi.advanceTimersByTimeAsync(2100);
			expect(asked).toHaveLength(4);
			expect(new Set(asked.slice(1).map((call) => call.body!.turn_id)).size).toBe(1);
			vi.useRealTimers();
			await idle(chat);
			expect(messageText(last(chat))).toBe("Next");
		});

		it("stops waiting for the old turn when stopped again", async () => {
			const { chat, asked } = session([live().response, refused(409, { error: "chat_busy" })]);
			chat.send("One");
			await vi.waitFor(() => expect(asked).toHaveLength(1));
			chat.stop();
			await idle(chat);
			chat.send("Two");
			await vi.waitFor(() => expect(asked).toHaveLength(2));
			chat.stop();
			await idle(chat);
			expect(asked).toHaveLength(2);
			// The server never took it.
			expect(chat.messages.at(-1)).toMatchObject({ role: "user", metadata: { unsent: true } });
			expect(chat.problem?.kind).toBe("busy");
		});

		it("ends the reply at once also where the product's fetch leaves the signal out", async () => {
			const reply = live();
			const { chat } = session([], { fetch: (async (url: RequestInfo | URL) => (String(url).endsWith("/stop") ? new Response(null, { status: 204 }) : reply.response)) as typeof fetch });
			chat.send("Go");
			reply.write(start(), ...says("Half"));
			await vi.waitFor(() => expect(messageText(last(chat))).toBe("Half"));
			chat.stop();
			await idle(chat);
			expect(last(chat).metadata?.end).toBe("stopped");
		});
	});

	it("starts an empty conversation, and nothing of the old reply comes into it", async () => {
		const reply = live();
		const { chat, stops } = session([reply.response, whole(start(), ...says("New"), finish())]);
		chat.draft = "typed";
		chat.send("Old");
		reply.write(start(), ...says("Old answer"));
		await vi.waitFor(() => expect(chat.messages).toHaveLength(2));
		chat.clear();
		expect(chat.messages).toEqual([]);
		expect(chat.busy).toBe(false);
		expect(chat.draft).toBe("typed");
		expect(stops).toHaveLength(1);
		chat.send("New question");
		await idle(chat);
		expect(chat.messages.map(messageText)).toEqual(["New question", "New"]);
	});

	describe("a conversation cleared while its question is on the way", () => {
		/** The old question is answered by `old` only once the new one's reply has begun. */
		async function clearedAt(old: (go: Promise<void>) => Promise<Response>, reached: (chat: ChatSession) => Promise<void>) {
			let go!: () => void;
			const gate = new Promise<void>((done) => (go = done));
			const next = live();
			let asked = 0;
			const ended = vi.fn();
			const chat = new ChatSession({
				url: "/api/chat",
				onend: ended,
				fetch: (async (url: RequestInfo | URL) => {
					if (String(url).endsWith("/stop")) return new Response(null, { status: 204 });
					return asked++ === 0 ? old(gate) : next.response;
				}) as typeof fetch,
			});
			chat.send("Old");
			await reached(chat);
			chat.clear();
			chat.send("New");
			next.write(start(), { type: "text-start", id: "t" }, { type: "text-delta", id: "t", delta: "Ne" });
			await vi.waitFor(() => expect(chat.messages.map(messageText)).toEqual(["New", "Ne"]));
			go();
			await new Promise((done) => setTimeout(done, 60));
			expect(chat.messages.map(messageText)).toEqual(["New", "Ne"]);
			expect(chat.messages[0]!.metadata?.unsent).toBeUndefined();
			expect(chat.busy).toBe(true);
			expect(chat.problem).toBeUndefined();
			expect(chat.restingUntil).toBeUndefined();
			next.write({ type: "text-delta", id: "t", delta: "w" }, finish());
			next.end();
			await idle(chat);
			expect(chat.messages.map(messageText)).toEqual(["New", "New"]);
			expect(ended).toHaveBeenCalledOnce();
		}
		const soon = () => new Promise<void>((done) => setTimeout(done, 20));

		it("ignores an answer that comes late", () => clearedAt(async (go) => (await go, whole(start(), ...says("Old answer"), finish())), soon));

		it("ignores a refusal whose text is still being read", () =>
			clearedAt(async (go) => {
				const late = refused(429, {}, { "Retry-After": "60" });
				late.json = async () => (await go, { error: "chat_limit" });
				return late;
			}, soon));

		it("ignores a frame of the old reply that was still to be drawn", async () => {
			const frames: FrameRequestCallback[] = [];
			vi.stubGlobal("requestAnimationFrame", (draw: FrameRequestCallback) => frames.push(draw));
			vi.stubGlobal("cancelAnimationFrame", () => {});
			const reply = live();
			const { chat } = session([reply.response]);
			chat.send("Old");
			reply.write(start(), ...says("Old answer"));
			await vi.waitFor(() => expect(frames.length).toBeGreaterThan(0));
			chat.clear();
			frames.forEach((draw) => draw(0));
			vi.unstubAllGlobals();
			expect(chat.messages).toEqual([]);
		});
	});

	describe("limits", () => {
		beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"], now: new Date("2026-12-27T10:00:00Z") }));
		afterEach(() => void vi.useRealTimers());

		it.each([
			["a field of the answer", { error: "limit_reached", resetsAt: "2026-12-27T11:00:00Z" }, {}],
			["the code, msg and payload envelope", { code: "limit_reached", msg: "", payload: { resets_at: "2026-12-27T11:00:00Z" } }, {}],
			["Retry-After in seconds", { error: "rate_limited" }, { "Retry-After": "3600" }],
			["Retry-After as a date", { error: "rate_limited" }, { "Retry-After": "Sun, 27 Dec 2026 11:00:00 GMT" }],
		])("rests until the time in %s", async (_, body, headers) => {
			const { chat, asked } = session([refused(429, body, headers as Record<string, string>)]);
			chat.send("Go");
			await vi.advanceTimersByTimeAsync(10);
			expect(chat.restingUntil).toBe(Date.parse("2026-12-27T11:00:00Z"));
			expect(chat.send("Again")).toBe(false);
			expect(chat.retry()).toBe(false);
			chat.clear();
			expect(chat.restingUntil).toBeDefined();
			expect(chat.problem).toBeUndefined();
			await vi.advanceTimersByTimeAsync(3_600_000);
			expect(chat.restingUntil).toBeUndefined();
			expect(asked).toHaveLength(1);
		});

		it("waits for a limit further away than a timer can count", async () => {
			const timer = vi.spyOn(globalThis, "setTimeout");
			const { chat } = session([refused(429, { resetsAt: "2027-02-27T10:00:00Z" })]);
			chat.send("Go");
			await vi.advanceTimersByTimeAsync(10);
			expect(Math.max(...timer.mock.calls.map(([, ms]) => ms ?? 0))).toBe(2 ** 31 - 1);
			await vi.advanceTimersByTimeAsync(61 * 86_400_000);
			expect(chat.restingUntil).toBeDefined();
			await vi.advanceTimersByTimeAsync(86_400_000);
			expect(chat.restingUntil).toBeUndefined();
			timer.mockRestore();
		});

		it("does not lock the box when no time, a past one or nonsense is given", async () => {
			for (const answer of [refused(429, {}), refused(429, { resetsAt: "2020-01-01T00:00:00Z" }), refused(429, { resetsAt: "soon" }), refused(429, {}, { "Retry-After": "later" })]) {
				const { chat } = session([answer]);
				chat.send("Go");
				await vi.advanceTimersByTimeAsync(10);
				expect(chat.problem?.kind).toBe("limit");
				expect(chat.restingUntil).toBeUndefined();
			}
		});
	});
});

/** A server that can read the conversation back and forget it, beside `ask`, which answers a question. */
function keeper(server: { read?: Response | Error; forget?: (Response | Error)[]; ask?: () => Response | Promise<Response> }) {
	const sent: { url: string; body?: Record<string, unknown> }[] = [];
	const chat = new ChatSession({
		url: "/api/ask",
		fetch: (async (input: RequestInfo | URL, init?: RequestInit) => {
			const url = String(input);
			sent.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
			const answer = url.endsWith("/conversation") ? server.read : url.endsWith("/forget") ? server.forget?.shift() : (server.ask ?? answered)();
			if (!answer) throw new Error("no answer left");
			if (answer instanceof Error) throw answer;
			return answer;
		}) as typeof fetch,
	});
	return { chat, sent, forgets: () => sent.filter((call) => call.url === "/api/ask/forget").length };
}
const answered = () => whole(start(), ...says("Nothing."), finish());
const kept = (keep: string, messages: unknown[] = []) => new Response(JSON.stringify({ messages, keep, ...(keep !== "off" && { keep_days: 30 }) }));
const earlier = [
	{ id: "t1:question", role: "user", parts: [{ type: "text", text: "What does it cost?" }] },
	{ id: "t1", role: "assistant", parts: [{ type: "text", text: "Not" }], metadata: { end: "stopped" } },
];
const gone = () => refused(401, { error: "no_session" });
const forgot = () => new Response('{"keep":"no"}');

describe("a conversation that the server reads back and may keep", () => {
	beforeEach(() => {
		sessionStorage.clear();
		document.documentElement.lang = "en";
	});

	it("shows the earlier messages, and changes nothing else where nothing is kept", async () => {
		const { chat, sent } = keeper({ read: kept("off", earlier) });
		await chat.load();
		expect(chat.messages).toEqual(earlier);
		expect(chat.keep).toBe("off");
		await chat.forget();
		chat.send("And then?");
		await idle(chat);
		expect(sent.map((call) => call.url)).toEqual(["/api/ask/conversation", "/api/ask"]);
		expect(Object.keys(sent[1]!.body!)).toEqual(["turn_id", "text"]);
	});

	it("offers another try when the last answer it reads back had failed", async () => {
		const { chat } = keeper({ read: kept("off", [earlier[0], { ...earlier[1], metadata: { end: "error" } }]) });
		await chat.load();
		expect(chat.problem).toEqual({ kind: "failed" });
	});

	it("leaves what is on the page alone when the answer comes late", async () => {
		const { chat } = keeper({ read: kept("on", earlier) });
		chat.send("Hi");
		await chat.load();
		await idle(chat);
		expect(messageText(chat.messages[0]!)).toBe("Hi");
		expect(chat.messages).toHaveLength(2);
	});

	describe("a reply that was still being written when the page changed", () => {
		beforeEach(() => vi.useFakeTimers());
		afterEach(() => vi.useRealTimers());
		const running = (messages: unknown[] = earlier) => new Response(JSON.stringify({ messages, running: { turn_id: "t2", text: "And then?" }, keep: "off" }));
		const second = [
			{ id: "t2:question", role: "user", parts: [{ type: "text", text: "And then?" }] },
			{ id: "t2", role: "assistant", parts: [{ type: "text", text: "Nothing." }] },
		];
		/** The answers of GET conversation, in order; the last one stays. */
		function resumed(...reads: (Response | Error)[]) {
			const server: Parameters<typeof keeper>[0] = {
				get read() {
					return reads.length > 1 ? reads.shift() : reads[0] instanceof Response ? reads[0].clone() : reads[0];
				},
			};
			return keeper(server);
		}

		it("shows the question at once and the reply when it is whole", async () => {
			const { chat, sent } = resumed(running(), running(), new Error("offline"), kept("off", [...earlier, ...second]));
			await chat.load();
			expect(chat.busy).toBe(true);
			expect(chat.messages).toEqual([...earlier, second[0]]);
			expect(chat.send("More")).toBe(false);
			await vi.advanceTimersByTimeAsync(2500);
			expect(chat.busy).toBe(true);
			await vi.advanceTimersByTimeAsync(1000);
			expect(chat.busy).toBe(false);
			expect(chat.problem).toBeUndefined();
			expect(chat.messages).toEqual([...earlier, ...second]);
			await vi.advanceTimersByTimeAsync(5000);
			expect(sent).toHaveLength(4);
		});

		it("Stop ends it here and on the server", async () => {
			const { chat, sent } = resumed(running([]));
			await chat.load();
			chat.stop();
			await vi.advanceTimersByTimeAsync(1);
			expect(chat.busy).toBe(false);
			expect(chat.messages.at(-1)).toMatchObject({ id: "t2", metadata: { end: "stopped" } });
			expect(sent.at(-1)!.url).toBe("/api/ask/turns/t2/stop");
			await vi.advanceTimersByTimeAsync(5000);
			expect(sent).toHaveLength(2);
		});

		it("New chat leaves it behind", async () => {
			const { chat } = resumed(running(), kept("off", [...earlier, ...second]));
			await chat.load();
			chat.clear();
			await vi.advanceTimersByTimeAsync(3000);
			expect(chat.messages).toEqual([]);
			expect(chat.busy).toBe(false);
		});

		it("offers another try when it failed, was turned down, or the server is gone", async () => {
			const failed = [second[0], { ...second[1], parts: [], metadata: { end: "error" } }];
			for (const [last, unsent] of [[kept("off", [...earlier, ...failed]), undefined], [kept("off", earlier), true], [new Error("offline"), undefined]] as const) {
				const { chat, sent } = resumed(running(), last);
				await chat.load();
				await vi.advanceTimersByTimeAsync(6000);
				expect(chat.busy).toBe(false);
				expect(chat.problem).toEqual({ kind: "failed" });
				expect(chat.messages.find((message) => message.id === "t2:question")?.metadata?.unsent).toBe(unsent);
				chat.retry();
				await vi.advanceTimersByTimeAsync(1);
				// The server has the question already, unless it turned it down.
				expect(sent.at(-1)!.body).toMatchObject({ text: "And then?", ...(!unsent && { retry: true }) });
			}
		});
	});

	it.each([
		["a lost request", new Error("offline")],
		["a server without the route", refused(404, {})],
		["another answer", new Response("<html>")],
		["a keep without its days", new Response('{"messages":[],"keep":"on"}')],
	])("works as before after %s", async (_, read) => {
		const { chat } = keeper({ read });
		await chat.load();
		expect(chat.messages).toEqual([]);
		expect(chat.keep).toBe("off");
		expect(chat.keepFields).toEqual({});
	});

	it("says with each question that the notice is shown, and in which language", async () => {
		const { chat, sent } = keeper({ read: kept("on") });
		await chat.load();
		expect([chat.keep, chat.keepDays]).toEqual(["on", 30]);
		chat.send("Hi");
		await idle(chat);
		expect(sent[1]!.body).toMatchObject({ keep: true, language: "en" });
		expect(chat.keep).toBe("on");
	});

	it("says that it is not kept once the server has confirmed it", async () => {
		const { chat, sent } = keeper({ read: kept("on", earlier), forget: [forgot()] });
		await chat.load();
		const done = chat.forget();
		expect(chat.keep).toBe("chosen");
		await done;
		expect(chat.keep).toBe("no");
		chat.send("Hi");
		await idle(chat);
		expect(sent.at(-1)!.body).toMatchObject({ keep: false });
	});

	it("takes the choice before the first question, and confirms it with that question's answer", async () => {
		const { chat } = keeper({ read: kept("on"), forget: [gone()] });
		await chat.load();
		await chat.forget();
		expect(chat.keep).toBe("chosen");
		expect(chat.keepFields).toEqual({ keep: false, language: "en" });
		chat.send("Hi");
		await idle(chat);
		expect(chat.keep).toBe("no");
	});

	it("does not call it confirmed when a body of the product's leaves the choice out, or the question was refused", async () => {
		const own = keeper({ read: kept("on"), forget: [gone()], ask: () => refused(429, {}) });
		await own.chat.load();
		await own.chat.forget();
		own.chat.send("Hi");
		await idle(own.chat);
		expect(own.chat.keep).toBe("chosen");

		sessionStorage.clear();
		const answers = [kept("on"), gone(), answered()];
		const chat = new ChatSession({ url: "/api/ask", body: ({ text }) => ({ text }), fetch: (async () => answers.shift()!) as typeof fetch });
		await chat.load();
		await chat.forget();
		chat.send("Hi");
		await idle(chat);
		expect(chat.keep).toBe("chosen");
	});

	it("tries once more after the first answer, whose conversation was only starting", async () => {
		const reply = live();
		const { chat, forgets } = keeper({ read: kept("on"), forget: [gone(), forgot()], ask: () => reply.response });
		await chat.load();
		chat.send("Hi");
		const done = chat.forget();
		await vi.waitFor(() => expect(forgets()).toBe(1));
		expect(chat.keep).toBe("chosen");
		reply.write(start(), ...says("Nothing."), finish());
		reply.end();
		await done;
		expect([chat.keep, forgets()]).toEqual(["no", 2]);
	});

	it("says so when the conversation had already ended", async () => {
		const { chat } = keeper({ read: kept("on", earlier), forget: [gone()] });
		await chat.load();
		await chat.forget();
		expect(chat.keep).toBe("late");
		chat.send("Hi");
		await idle(chat);
		expect(chat.keep).toBe("late");
	});

	it("says so too when a new conversation has taken the ended one's place", async () => {
		const answers = [gone(), answered()];
		const { chat } = keeper({ read: kept("on", earlier), forget: [forgot()], ask: () => answers.shift()! });
		await chat.load();
		chat.send("Hi");
		await idle(chat);
		chat.retry();
		await idle(chat);
		await chat.forget();
		expect(chat.keep).toBe("late");
	});

	it("says so too after New chat, whose earlier conversation may be kept", async () => {
		const { chat } = keeper({ read: kept("on", earlier), forget: [forgot()] });
		await chat.load();
		chat.clear();
		await chat.forget();
		expect(chat.keep).toBe("late");
	});

	it("can be pressed again when the server did not answer", async () => {
		const { chat } = keeper({ read: kept("on", earlier), forget: [new Error("offline"), forgot()] });
		await chat.load();
		await chat.forget();
		expect(chat.keep).toBe("failed");
		expect(chat.keepFields.keep).toBe(false);
		await chat.forget();
		expect(chat.keep).toBe("no");
	});

	it("remembers the choice for the tab, and tells the server again after a reload", async () => {
		const first = keeper({ read: kept("on"), forget: [gone()] });
		await first.chat.load();
		await first.chat.forget();
		const second = keeper({ read: kept("on", earlier), forget: [forgot()] });
		await second.chat.load();
		expect([second.chat.keep, second.forgets()]).toEqual(["no", 1]);
	});

	it("works without the browser's storage", async () => {
		const blocked = () => {
			throw new Error("blocked");
		};
		vi.stubGlobal("sessionStorage", { getItem: blocked, setItem: blocked });
		const { chat } = keeper({ read: kept("on", earlier), forget: [forgot()] });
		await chat.load();
		expect(chat.keep).toBe("on");
		await chat.forget();
		expect(chat.keep).toBe("no");
		vi.unstubAllGlobals();
	});
});

describe("linkRule", () => {
	const page = "https://app.example.test/hosts";
	const rule = linkRule(["self", "https://docs.example.test", "https://other.test/help?a=1", "mailto:help@example.test"], page);

	it("opens the product's own pages here, and the listed places in a new tab", () => {
		expect(rule("/hosts/1")).toBe("internal");
		expect(rule("https://app.example.test/x?y=1")).toBe("internal");
		expect(rule("https://docs.example.test/deep/page#a")).toBe("external");
		expect(rule("https://other.test/help?a=1")).toBe("external");
		expect(rule("mailto:help@example.test")).toBe("external");
	});

	it.each([
		"https://evil.test/",
		"https://docs.example.test.evil.test/",
		"https://docs.example.test@evil.test/",
		"http://docs.example.test/",
		"//evil.test/x",
		"\\\\evil.test\\x",
		"https://other.test/help?a=2",
		"https://other.test/",
		"mailto:help@example.test?body=secret",
		"mailto:thief@evil.test",
		"tel:123",
		"https://",
		"blob:https://app.example.test/x",
	])("shows %s as text", (url) => expect(rule(url)).toBe("text"));

	it("takes an entry with a query as that one address, not the whole site", () => {
		const one = linkRule(["https://other.test/?a=1", "https://third.test/#a"], page);
		expect(one("https://other.test/?a=1")).toBe("external");
		expect(one("https://other.test/")).toBe("text");
		expect(one("https://third.test/")).toBe("text");
	});

	it("does not open the product's own pages when the product leaves them out", () => {
		expect(linkRule([], page)("/hosts")).toBe("text");
	});
});

describe("the chat on the page", () => {
	let app: Record<string, unknown> | undefined;
	const show = (props: Partial<ComponentProps<typeof ChatFixture>> & { session: ChatSession }) => {
		app = mount(ChatFixture, { target: document.body, props });
		flushSync();
	};
	const one = <T extends HTMLElement = HTMLElement>(selector: string) => document.querySelector<T>(selector);
	const text = () => document.body.textContent ?? "";
	const box = () => one<HTMLTextAreaElement>('[data-slot="chat-box"]')!;
	const button = (name: string) => [...document.querySelectorAll("button")].find((b) => b.getAttribute("aria-label") === name || b.textContent?.trim() === name);
	const type = (value: string) => {
		box().value = value;
		box().dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
	};
	const press = (init: KeyboardEventInit) => {
		const event = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
		box().dispatchEvent(event);
		flushSync();
		return event;
	};
	const settled = async (chat: ChatSession) => {
		await idle(chat);
		flushSync();
		await tick();
	};
	afterEach(async () => {
		if (app) await unmount(app);
		app = undefined;
		forcePhone(null);
		vi.unstubAllGlobals();
		document.body.innerHTML = "";
	});

	it("sends with Enter, starts a line with Shift+Enter, and leaves a word being composed alone", async () => {
		const { chat, asked } = session([whole(start(), ...says("Hello"), finish())]);
		show({ session: chat });
		expect(button("Send")!.disabled).toBe(true);
		type("Hi");
		expect(button("Send")!.disabled).toBe(false);
		expect(press({ key: "Enter", shiftKey: true }).defaultPrevented).toBe(false);
		press({ key: "Enter", isComposing: true });
		press({ key: "Enter", keyCode: 229 });
		expect(chat.messages).toHaveLength(0);
		press({ key: "Enter" });
		expect(box().value).toBe("");
		await settled(chat);
		expect(asked).toHaveLength(1);
		expect(one('[data-slot="chat-question"]')!.textContent).toContain("Hi");
		expect(one('[data-slot="chat-reply"]')!.textContent).toContain("Hello");
	});

	it("turns Send into Stop while a reply runs, names the running step, and keeps what is typed", async () => {
		const reply = live();
		const { chat } = session([reply.response]);
		show({ session: chat, toolLabel: (tool) => ({ checkReadiness: "Checking readiness" })[tool] });
		type("Go");
		button("Send")!.click();
		flushSync();
		expect(one('[data-slot="agent-progress-action"]')!.textContent).toBe("Responding");
		reply.write(start(), ...calls("checkReadiness"));
		await vi.waitFor(() => (flushSync(), expect(one('[data-slot="agent-progress-action"]')!.textContent).toBe("Checking readiness")));
		type("Next one");
		press({ key: "Enter" });
		expect(box().value).toBe("Next one");
		button("Stop")!.click();
		await settled(chat);
		expect(text()).toContain("You stopped this reply.");
		expect(button("Send")).toBeDefined();
		expect(one('[data-slot="agent-progress"]')).toBeNull();
	});

	it("shows the notice about keeping with its button, and says what came of it", async () => {
		sessionStorage.clear();
		const { chat } = keeper({ read: kept("on", earlier), forget: [new Error("offline"), gone()] });
		show({ session: chat, notice: "An AI assistant.", keepLate: "Write to support@example.com to have it deleted." });
		expect(one('[data-slot="chat-keep"]')).toBeNull();
		// The notice's own links and buttons are lifted only while there is a touch area to lift them over.
		const lifted = () => one('[data-slot="chat-composer"] > div')!.className.includes("relative");
		expect(lifted()).toBe(false);
		await chat.load();
		flushSync();
		const status = one('[data-slot="chat-keep"] [role="status"]')!;
		expect(status.textContent).toContain("Kept 30 days, may");
		chat.keepDays = 1;
		flushSync();
		expect(status.textContent).toContain("Kept 1 day, may");
		expect(button("Don't keep this chat")!.textContent).toBe("Don't keep");
		expect(lifted()).toBe(true);
		button("Don't keep this chat")!.click();
		await vi.waitFor(() => expect(status.textContent).toContain("did not go through"));
		button("Don't keep this chat")!.focus();
		button("Don't keep this chat")!.click();
		await vi.waitFor(() => expect(status.textContent).toContain("Write to support@example.com"));
		expect(status.isConnected).toBe(true);
		expect(button("Don't keep this chat")).toBeUndefined();
		expect(lifted()).toBe(false);
		await tick();
		expect(document.activeElement).toBe(box());
	});

	it("shows a finished call's card, and nothing for a tool without one", async () => {
		const { chat } = session([whole(start(), ...calls("getHost", { name: "web-01" }), ...calls("toString", { name: "never" }), ...says("Done"), finish())]);
		show({ session: chat });
		chat.send("Go");
		await settled(chat);
		expect(one('[data-testid="host-card"]')).toMatchObject({ textContent: "web-01" });
		expect(one('[data-testid="host-card"]')!.dataset.latest).toBe("true");
		expect(text()).not.toContain("never");
	});

	it("shows no picture and opens only the allowed links", async () => {
		const words = `![x](https://evil.test/p.png?d=secret) [out](https://evil.test/?d=secret) [docs](https://docs.example.test/a) [here](/hosts) <img src=x onerror=alert(1)>`;
		const { chat } = session([whole(start(), ...says(words), finish())]);
		show({ session: chat, links: ["self", "https://docs.example.test"] });
		chat.send("Go");
		await settled(chat);
		const reply = one('[data-slot="chat-reply"]')!;
		expect(reply.querySelector("img")).toBeNull();
		expect([...reply.querySelectorAll("a")].map((a) => a.getAttribute("href"))).toEqual(["https://docs.example.test/a", "/hosts"]);
		expect(reply.innerHTML).not.toContain("evil.test");
	});

	it("shows the person's own words as they typed them, never as markup", async () => {
		const { chat } = session([whole(start(), ...says("ok"), finish())]);
		show({ session: chat });
		chat.send("**a** <b>b</b> [c](https://evil.test)");
		await settled(chat);
		const question = one('[data-slot="chat-question"]')!;
		expect(question.textContent).toContain("**a** <b>b</b> [c](https://evil.test)");
		expect(question.querySelector("a, b, strong")).toBeNull();
	});

	it.each([
		["refused", [start(), ...says("Only Example."), finish({ messageMetadata: { end: "refused" } })], "Only Example."],
		["deadline", [start(), ...says("Half"), { type: "abort", reason: "deadline" }], "This reply ran out of time and stopped here."],
		["length", [start(), ...says("Half"), finish({ finishReason: "length" })], "This reply reached the longest it can be"],
		["error", [start(), ...says("Half"), { type: "error", errorText: "x" }], "The answer failed."],
	])("says how a reply ended: %s", async (end, chunks, words) => {
		const { chat } = session([whole(...(chunks as Chunk[]))]);
		show({ session: chat });
		chat.send("Go");
		await settled(chat);
		expect(one('[data-slot="chat-reply"]')!.dataset.end).toBe(end);
		expect(text().split(words)).toHaveLength(2);
		expect(button("Try again") !== undefined).toBe(end === "error");
		expect(one('[role="status"].sr-only')!.textContent).toBe("");
	});

	it("says so when a reply has nothing to show, and tells a screen reader when one is ready", async () => {
		const { chat } = session([whole(start(), finish()), whole(start(), ...says("Now"), finish())]);
		show({ session: chat });
		chat.send("Go");
		await settled(chat);
		expect(text()).toContain("No answer came.");
		chat.send("Again");
		await settled(chat);
		expect(one('[role="status"].sr-only')!.textContent).toBe("The answer is ready.");
		expect(one('[role="log"]')!.getAttribute("aria-live")).toBe("off");
	});

	it("rests at a limit, offers the product's other way, and can send the question once it is back", async () => {
		const until = Date.now() + 1500;
		const { chat, asked } = session([refused(429, { error: "chat_limit", resetsAt: new Date(until).toISOString() }), whole(start(), ...says("Back"), finish())]);
		show({ session: chat, formatTime: () => "at noon" });
		chat.send("Go");
		await settled(chat);
		expect(text()).toContain("The assistant is resting for now. Your message was not sent.");
		expect(text()).toContain("Not sent");
		expect(button("Report instead (limit)")).toBeDefined();
		expect(button("Try again")).toBeUndefined();
		expect(box().disabled).toBe(true);
		expect(box().placeholder).toBe("Back at noon");
		await vi.waitFor(() => (flushSync(), expect(box().disabled).toBe(false)), 4000);
		expect(text()).toContain("The assistant is back.");
		button("Try again")!.click();
		await settled(chat);
		expect(asked).toHaveLength(2);
		expect(text()).not.toContain("Not sent");
	});

	it.each([
		["chat_resting", true, "Today's budget for answers is used up.", "Back at noon"],
		["chat_network_limit", true, "Your network has reached its limit of messages for today.", "Back at noon"],
		["chat_full", true, "The assistant is resting for now.", "Back at noon"],
		["chat_resting", false, "The assistant is resting for now.", undefined],
	])("says which limit was reached: %s, with a time: %s", async (error, timed, sentence, placeholder) => {
		const { chat } = session([refused(429, { error, ...(timed ? { resetsAt: new Date(Date.now() + 60_000).toISOString() } : {}) })]);
		show({ session: chat, formatTime: () => "at noon" });
		chat.send("Go");
		await settled(chat);
		expect(text()).toContain(`${sentence} Your message was not sent.`);
		expect(box().disabled).toBe(timed);
		if (placeholder) expect(box().placeholder).toBe(placeholder);
		chat.clear();
	});

	it("sends the person to a new chat when this one is full", async () => {
		const { chat } = session([refused(429, { error: "chat_limit" })]);
		show({ session: chat });
		chat.send("Go");
		await settled(chat);
		expect(text()).toContain("This chat has reached its limit. Start a new one to go on.");
		expect(button("Try again")).toBeUndefined();
	});

	it("uses the product's own sentence for a problem", async () => {
		const { chat } = session([refused(402, { error: "visitor_budget" })]);
		show({ session: chat, problemText: ({ code }) => (code === "visitor_budget" ? "The demo has used its share for today." : undefined) });
		chat.send("Go");
		await settled(chat);
		expect(text()).toContain("The demo has used its share for today.");
	});

	it("counts characters near the limit, as the server does, and sends nothing over it", () => {
		const { chat, asked } = session([]);
		show({ session: chat, maxLength: 10, hint: "26 of 30 messages left today" });
		type("1234567");
		expect(text()).not.toContain("of 10 characters");
		type("😀".repeat(10));
		expect(text()).toContain("10 of 10 characters");
		expect(box().getAttribute("aria-invalid")).toBeNull();
		type("😀".repeat(11));
		expect(text()).toContain("11 of 10 characters");
		expect(box().getAttribute("aria-invalid")).toBe("true");
		press({ key: "Enter" });
		expect(button("Send")!.disabled).toBe(true);
		expect(asked).toHaveLength(0);
		expect(box().value).toBe("😀".repeat(11));
		expect(document.getElementById(box().getAttribute("aria-describedby")!)!.textContent).toContain("26 of 30");
	});

	it("starts with the introduction and the starter questions, gone after the first message", async () => {
		const { chat, asked } = session([whole(start(), ...says("ok"), finish())]);
		show({ session: chat, intro: "Ask about your hosts.", starters: ["Why is web-01 offline?"], notice: "An AI assistant." });
		expect(text()).toContain("Ask about your hosts.");
		button("Why is web-01 offline?")!.click();
		await settled(chat);
		expect(asked[0]!.body!.text).toBe("Why is web-01 offline?");
		expect(text()).not.toContain("Ask about your hosts.");
		expect(text()).toContain("An AI assistant.");
	});

	it("keeps the focus in the chat when the pressed button goes away or is locked", async () => {
		const reply = live();
		const { chat } = session([reply.response, whole(start(), ...says("Half")), whole(start(), ...says("ok"), finish()), refused(429, {}, { "Retry-After": "60" })]);
		show({ session: chat, starters: ["Why?"] });
		const pressed = async (name: string) => {
			button(name)!.focus();
			expect(document.activeElement).toBe(button(name));
			button(name)!.click();
			flushSync();
			await tick();
		};
		await pressed("Why?");
		expect(document.activeElement).toBe(box());
		await pressed("Stop");
		await settled(chat);
		expect(document.activeElement).toBe(box());
		type("Again");
		await pressed("Send");
		expect(document.activeElement).toBe(box());
		await settled(chat);
		await pressed("Try again");
		expect(document.activeElement).toBe(box());
		await settled(chat);
		// The limit locks the box itself.
		type("More");
		press({ key: "Enter" });
		await settled(chat);
		await tick();
		expect(box().disabled).toBe(true);
		expect(document.activeElement).toBe(one('[role="log"]'));
	});

	it("does not take the focus from the page, nor open the keyboard on a phone", async () => {
		const { chat } = session(["1", "2", "3"].map((word) => whole(start(), ...says(word), finish())));
		show({ session: chat, starters: ["Why?"] });
		const outside = document.body.appendChild(document.createElement("input"));
		outside.focus();
		button("Why?")!.click();
		await settled(chat);
		expect(document.activeElement).toBe(outside);
		type("More");
		outside.focus();
		button("Send")!.click();
		flushSync();
		outside.remove(); // The page's own button went away at the same moment.
		await tick();
		expect(document.activeElement).toBe(document.body);
		await settled(chat);
		forcePhone(true);
		type("Again");
		button("Send")!.focus();
		button("Send")!.click();
		flushSync();
		await tick();
		expect(document.activeElement).toBe(one('[role="log"]'));
		await settled(chat);
	});

	it("follows the newest line until the person scrolls up, and again after their next question", async () => {
		const reply = live();
		const { chat } = session([reply.response, whole(start(), ...says("Second"), finish())]);
		show({ session: chat });
		const log = one('[role="log"]')!;
		let height = 1000;
		Object.defineProperties(log, { scrollHeight: { get: () => height }, clientHeight: { get: () => 200 } });
		const scrollTo = (top: number) => ((log.scrollTop = top), log.dispatchEvent(new Event("scroll")));
		chat.send("Go");
		reply.write(start(), ...says("One"));
		await vi.waitFor(() => (flushSync(), expect(log.scrollTop).toBe(1000)));
		scrollTo(800);
		scrollTo(300);
		height = 1500;
		reply.write(...says("Two", "t2"), finish());
		reply.end();
		await settled(chat);
		expect(log.scrollTop).toBe(300);
		chat.send("More");
		await settled(chat);
		expect(log.scrollTop).toBe(1500);
	});

	describe("in a landing site's frame", () => {
		const parent = { postMessage: vi.fn() };
		const press = (init: KeyboardEventInit = {}, target: EventTarget = document.body) => {
			const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true, ...init });
			target.dispatchEvent(event);
		};
		let spy: { mockRestore(): void } | undefined;
		const framed = () => (spy = vi.spyOn(window, "parent", "get").mockReturnValue(parent as unknown as Window));
		afterEach(() => {
			spy?.mockRestore();
			parent.postMessage.mockClear();
		});

		it("tells only the named site that Escape was pressed, from the box or anywhere on the page", () => {
			framed();
			show({ session: session([]).chat, closeTo: "https://example.com" });
			parent.postMessage.mockClear(); // its hello
			press({}, box()!);
			press();
			expect(parent.postMessage.mock.calls).toEqual(Array(2).fill(["kit-site-chat:close", "https://example.com"]));
		});

		it("says nothing for another key, a word being composed, or an Escape something else took", () => {
			framed();
			show({ session: session([]).chat, closeTo: "https://example.com" });
			parent.postMessage.mockClear();
			press({ key: "Enter" }, one('[role="log"]')!);
			press({ isComposing: true }, box()!);
			box()!.addEventListener("keydown", (event) => event.preventDefault(), { once: true });
			press({}, box()!);
			expect(parent.postMessage).not.toHaveBeenCalled();
		});

		it("says nothing without `closeTo`, or on a page that is in no frame", () => {
			const own = vi.spyOn(window, "postMessage");
			show({ session: session([]).chat, closeTo: "https://example.com" });
			press();
			expect(own).not.toHaveBeenCalled();
			own.mockRestore();
			unmount(app!);
			framed();
			show({ session: session([]).chat });
			press();
			expect(parent.postMessage).not.toHaveBeenCalled();
		});

		describe("with the site's script", () => {
			const SITE = "https://example.com";
			const says = (data: unknown, from: MessageEventInit = {}) => {
				window.dispatchEvent(new MessageEvent("message", { data, origin: SITE, source: parent as unknown as Window, ...from }));
				flushSync();
			};
			const reply = { id: "a", role: "assistant" as const, parts: [{ type: "text" as const, text: `[Docs](${SITE}/docs#hosts) [Other](https://docs.example.com/)` }] };
			const chat = () => new ChatSession({ url: "/api/ask", messages: [reply] });
			const links = [SITE, "https://docs.example.com"];
			/** Whether the click was left to the browser. */
			const click = (link: Element, init: MouseEventInit = {}) => link.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, ...init }));
			const link = (start: string) => one(`a[href^="${start}"]`)!;

			it("asks the site for a link to one of its pages, once the site has answered", () => {
				framed();
				show({ session: chat(), closeTo: SITE, links });
				expect(parent.postMessage.mock.calls).toEqual([["kit-site-chat:hello", SITE]]);
				parent.postMessage.mockClear();
				expect(click(link(`${SITE}/docs`))).toBe(true);
				says("kit-site-chat:here", { origin: "https://evil.example.net" });
				says("kit-site-chat:here", { source: window });
				expect(click(link(`${SITE}/docs`))).toBe(true);
				expect(parent.postMessage).not.toHaveBeenCalled();

				says("kit-site-chat:here");
				parent.postMessage.mockClear();
				expect(click(link(`${SITE}/docs`))).toBe(false);
				expect(parent.postMessage.mock.calls).toEqual([[{ type: "kit-site-chat:go", href: `${SITE}/docs#hosts` }, SITE]]);
				parent.postMessage.mockClear();
				expect(click(link("https://docs."))).toBe(true);
				expect(click(link(`${SITE}/docs`), { metaKey: true })).toBe(true);
				expect(parent.postMessage).not.toHaveBeenCalled();
			});

			it("says hello once more when the site answers: a script that loaded late has missed the first", () => {
				framed();
				show({ session: chat(), closeTo: SITE });
				says("kit-site-chat:here");
				says("kit-site-chat:here");
				expect(parent.postMessage.mock.calls).toEqual(Array(2).fill(["kit-site-chat:hello", SITE]));
			});

			it("shows the microphone at once on a page that is in no frame", () => {
				vi.stubGlobal("SpeechRecognition", class {});
				show({ session: chat(), closeTo: SITE, dictation: true });
				expect(one("[data-slot=dictation-button]")).not.toBeNull();
				vi.unstubAllGlobals();
			});

			it("shows the microphone once the site has answered, and lets go of it when the panel closes", async () => {
				const abort = vi.fn();
				vi.stubGlobal("SpeechRecognition", function () {
					return {
						start(this: { onstart(): void }) {
							this.onstart();
						},
						stop() {},
						abort,
					};
				});
				framed();
				show({ session: chat(), closeTo: SITE, dictation: true });
				const mic = () => one<HTMLElement>("[data-slot=dictation-button]");
				expect(mic()).toBeNull();
				says("kit-site-chat:here");
				mic()!.click();
				await vi.waitFor(() => expect(box()!.readOnly).toBe(true));
				says("kit-site-chat:closed", { origin: "https://evil.example.net" });
				expect(abort).not.toHaveBeenCalled();
				says("kit-site-chat:closed");
				expect(abort).toHaveBeenCalledOnce();
				expect(box()!.readOnly).toBe(false);
				vi.unstubAllGlobals();
			});
		});
	});

	describe("ChatPanel", () => {
		/** The kit keeps one media query for the page, so the tests share this one. */
		const roomy = Object.assign(new EventTarget(), { matches: false });
		const wide = (is: boolean) => {
			roomy.matches = is;
			vi.stubGlobal("matchMedia", (query: string) => (query.includes("min-width: 1024px") ? roomy : { matches: false, addEventListener() {}, removeEventListener() {} }));
			roomy.dispatchEvent(new Event("change"));
			flushSync();
		};
		const open = async () => {
			one("#opener")!.focus();
			one("#opener")!.click();
			flushSync();
			await vi.waitFor(() => expect(document.activeElement).toBe(box()));
		};

		it("sits beside the page on a wide screen: not a dialog, room made, focus in and back", async () => {
			forcePhone(null);
			const { chat } = session([]);
			wide(true);
			show({ session: chat, panel: true });
			one("#opener")!.focus();
			one("#opener")!.click();
			flushSync();
			if (!one("aside")) return expect.fail("no side panel");
			await vi.waitFor(() => expect(document.activeElement).toBe(box()));
			expect(one('[role="dialog"]')).toBeNull();
			expect(document.documentElement.style.paddingRight).toBe("26rem");
			expect(document.getElementById(one("aside")!.getAttribute("aria-labelledby")!)!.textContent).toBe("Help");
			type("half a question");
			press({ key: "Escape" });
			await tick();
			expect(one("aside")).toBeNull();
			expect(document.documentElement.style.paddingRight).toBe("");
			expect(document.activeElement).toBe(one("#opener"));
			one("#opener")!.click();
			flushSync();
			expect(box().value).toBe("half a question");
		});

		it("closes with Escape only as its own key, and leaves the focus of someone typing on the page", async () => {
			const { chat } = session([]);
			wide(true);
			show({ session: chat, panel: true });
			await open();
			press({ key: "Escape", isComposing: true });
			expect(one("aside")).not.toBeNull();
			const outside = document.body.appendChild(document.createElement("input"));
			outside.focus();
			button("Close")!.click();
			flushSync();
			await tick();
			expect(one("aside")).toBeNull();
			expect(document.activeElement).toBe(outside);
		});

		it("gives the focus back to the opener after the window was made narrower and wider again", async () => {
			const { chat } = session([]);
			wide(true);
			show({ session: chat, panel: true });
			await open();
			wide(false);
			await vi.waitFor(() => expect(one('[role="dialog"]')?.contains(document.activeElement)).toBe(true));
			wide(true);
			await vi.waitFor(() => expect(one("aside")?.contains(document.activeElement)).toBe(true));
			expect(document.activeElement).toBe(box());
			press({ key: "Escape" });
			await tick();
			expect(document.activeElement).toBe(one("#opener"));
		});

		it("leaves the page its full width after the window was made narrower and the drawer closed", async () => {
			const { chat } = session([]);
			const room = () => [document.documentElement, document.body].map((el) => el.style.paddingRight);
			wide(true);
			show({ session: chat, panel: true });
			await open();
			expect(room()).toContain("26rem");
			wide(false);
			await vi.waitFor(() => expect(document.body.style.pointerEvents).toBe("none"));
			button("Close")!.click();
			flushSync();
			// The drawer's scroll lock puts back the body's styles a moment after it closed.
			await vi.waitFor(() => expect(document.body.style.pointerEvents).toBe(""));
			expect(room()).toEqual(["", ""]);
		});

		it("makes room when it was opened as a drawer and the window was made wider", async () => {
			const { chat } = session([]);
			wide(false);
			show({ session: chat, panel: true });
			await open();
			await vi.waitFor(() => expect(document.body.style.pointerEvents).toBe("none"));
			wide(true);
			await vi.waitFor(() => expect(document.body.style.pointerEvents).toBe(""));
			expect(document.documentElement.style.paddingRight).toBe("26rem");
		});

		it("is a dialog over the whole screen on a phone, without opening the keyboard", async () => {
			forcePhone(true);
			const { chat } = session([]);
			show({ session: chat, panel: true });
			one("#opener")!.focus();
			one("#opener")!.click();
			flushSync();
			await vi.waitFor(() => expect(one('[role="dialog"]')?.contains(document.activeElement)).toBe(true));
			expect(document.activeElement).not.toBe(box());
			expect(document.documentElement.style.paddingRight).toBe("");
			button("Close")!.click();
			flushSync();
			await vi.waitFor(() => expect(document.activeElement).toBe(one("#opener")));
		});

		describe("a link in it", () => {
			const pages = [
				{ href: "/chats", label: "My chats" },
				{ href: "/help", label: "Send a report" },
			];
			const link = (text: string) => [...document.querySelectorAll<HTMLAnchorElement>("a")].find((a) => a.textContent === text)!;
			/** jsdom goes nowhere; the listener stands for the product's router. */
			const follow = (text: string, init: MouseEventInit = {}) => {
				const event = new MouseEvent("click", { bubbles: true, cancelable: true, ...init });
				document.documentElement.addEventListener("click", (e) => e.preventDefault(), { once: true });
				link(text).dispatchEvent(event);
				flushSync();
			};
			const replied = () =>
				session([], {
					messages: [
						{ id: "1", role: "user", parts: [{ type: "text", text: "Where?" }] },
						{ id: "2", role: "assistant", parts: [{ type: "text", text: "[Settings](/settings) and [Docs](https://docs.example.com/a)" }] },
					],
				}).chat;
			const links = ["self", "https://docs.example.com"];

			it("shows the product's pages under the intro, until the first message", () => {
				forcePhone(true);
				show({ session: session([]).chat, panel: true, open: true, intro: "Ask me.", pages });
				expect(document.body.textContent).toContain("Ask me.");
				expect([...document.querySelectorAll("[data-slot=chat-pages] a")].map((a) => a.getAttribute("href"))).toEqual(["/chats", "/help"]);
				unmount(app!);
				show({ session: replied(), panel: true, open: true, pages });
				expect(one("[data-slot=chat-pages]")).toBeNull();
			});

			it("leaves the panel open beside the page", async () => {
				forcePhone(null);
				wide(true);
				show({ session: replied(), panel: true, links });
				await open();
				follow("Settings");
				await tick();
				expect(one("aside")).not.toBeNull();
			});

			it("closes the panel that covers the page, keeps the chat, and does not take the focus back", async () => {
				forcePhone(true);
				const chat = replied();
				show({ session: chat, panel: true, links });
				one("#opener")!.focus();
				one("#opener")!.click();
				flushSync();
				await vi.waitFor(() => expect(one('[role="dialog"]')).not.toBeNull());
				follow("Settings");
				await vi.waitFor(() => expect(one('[role="dialog"]')).toBeNull());
				expect(document.activeElement).not.toBe(one("#opener"));
				one("#opener")!.click();
				flushSync();
				await vi.waitFor(() => expect(link("Settings")).toBeDefined());
				expect(chat.messages).toHaveLength(2);
			});

			it("stays open for another site and for a click that opens a new tab", async () => {
				forcePhone(true);
				show({ session: replied(), panel: true, open: true, links });
				await tick();
				follow("Docs");
				follow("Settings", { ctrlKey: true });
				follow("Settings", { metaKey: true });
				await tick();
				expect(one('[role="dialog"]')?.getAttribute("data-state")).toBe("open");
			});
		});

		it("starts a new chat from its header", async () => {
			forcePhone(true);
			const { chat } = session([], { messages: [{ id: "1", role: "user", parts: [{ type: "text", text: "Q" }] }] });
			show({ session: chat, panel: true, open: true });
			await tick();
			button("New chat")!.click();
			flushSync();
			expect(chat.messages).toEqual([]);
			expect(button("New chat")!.disabled).toBe(true);
		});
	});
});
