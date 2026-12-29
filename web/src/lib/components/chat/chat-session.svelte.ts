import { parseJsonEventStream, readUIMessageStream, uiMessageChunkSchema, type UIMessage, type UIMessageChunk } from "ai";
import { readAnswer } from "../i18n/error-text.js";
import { uuid } from "../../uuid.js";

/**
 * How a reply ended when it is not simply complete. The words of `server/agent`'s `Outcome.End`,
 * with `refused` (the server declined the question) and `length` (the model's own output limit).
 */
export type ChatEnd = "refused" | "stopped" | "deadline" | "length" | "error";

export type ChatMetadata = {
	/** Set by the server (`messageMetadata`) or by the session; a product that stores replies stores it too. */
	end?: ChatEnd;
	/** The server refused the question, so it is not part of the conversation. */
	unsent?: boolean;
	/**
	 * On a `user` message only: it is the program's note about this action (`followUp`), not the person's
	 * words, and is not shown. A product that stores the note stores this mark too.
	 */
	followUp?: string;
	[key: string]: unknown;
};

/** An AI SDK UI message, as `server/uistream` streams it and a product stores it. */
export type ChatMessage = Omit<UIMessage<ChatMetadata>, "role"> & { role: "user" | "assistant" };

/** Why the last question has no whole answer. `code` is the server's, for a product's own words. */
export type ChatProblem = {
	kind: "failed" | "limit" | "busy" | "too_long" | "signed_out";
	code?: string;
	/** A `limit` only: when the chat is back, in ms. */
	until?: number;
	/** The action whose follow-up this is about: no message of the person's was lost. */
	followUp?: string;
};

/**
 * Whether the server keeps this conversation (`server/visitorchat`'s `Keeper`), and what the person chose:
 * - `off`: nothing is kept, or `load` has not said otherwise.
 * - `on`: it will be kept, and the box shows the notice.
 * - `chosen`: the person said no, and the server has not confirmed it yet.
 * - `no`: the server confirmed that it will not be kept.
 * - `late`: they said no after a conversation of theirs had ended, so that one may be kept.
 * - `failed`: they said no and the server did not answer.
 */
export type ChatKeep = "off" | "on" | "chosen" | "no" | "late" | "failed";

/** One question on its way to the server. */
export type ChatTurn = {
	/** A UUID made here, for the server's `turns.Registry` and the Stop route. */
	turnId: string;
	text: string;
	/** Set for a follow-up, with an empty `text`: the id of the action the reply is about. */
	followUp?: string;
	/** The same question again: the server answers the one it saved instead of saving it twice. */
	retry: boolean;
	/** The conversation before this question. Anyone can forge it: a server that can store it should. */
	messages: ChatMessage[];
};

export type ChatSessionOptions = {
	/** Takes the question (POST) and answers with the event stream. */
	url: string;
	/** Such as `csrfFetch("X-Product-Console")`. */
	fetch?: typeof fetch;
	/**
	 * The request's JSON. Default: `{ turn_id, text }`, or `{ turn_id, action_id }` for a follow-up, with
	 * `retry: true` for a second try, and `keepFields`. A body of your own spreads those too.
	 */
	body?: (turn: ChatTurn) => unknown;
	/** Stops a turn (POST). Default: `<url>/turns/<turnId>/stop`. */
	stopUrl?: (turnId: string) => string;
	/** A stored conversation to go on with. */
	messages?: ChatMessage[];
	/** After each question or follow-up the server took, whether its reply is whole or not: to refresh a count of messages left. */
	onend?: (reply: ChatMessage) => void;
};

/** A stopped turn can hold its place on the server a little longer; the next question waits for it. */
const BUSY_RETRY_MS = 1000;
const BUSY_WINDOW_MS = 10_000;
/** How often a page that was loaded again asks for the reply that is still being written. */
const RESUME_MS = 1000;
/** After this many lost requests in a row it gives up. */
const RESUME_TRIES = 5;
const LONGEST_TIMER_MS = 2 ** 31 - 1;

/** Remembers "Don't keep this chat" while the tab is open. Storage can be blocked: the choice then lasts as long as the page. */
const choice = (url: string) => {
	const key = `kit-chat-keep:${url}`;
	return {
		made(): boolean {
			try {
				return sessionStorage.getItem(key) === "no";
			} catch {
				return false;
			}
		},
		make(): void {
			try {
				sessionStorage.setItem(key, "no");
			} catch {
				// Blocked or full.
			}
		},
	};
};

/** What GET `<url>/conversation` answers. `running` is a question whose reply is still being written. */
type ReadBack = { messages?: ChatMessage[]; running?: { turn_id: string; text: string }; keep?: unknown; keep_days?: unknown };

type Run = { turnId: string; abort: AbortController };

const wait = (ms: number, signal: AbortSignal) =>
	new Promise<void>((done) => {
		if (signal.aborted) return done();
		const timer = setTimeout(done, ms);
		signal.addEventListener("abort", () => (clearTimeout(timer), done()), { once: true });
	});

/** The message's own words, without its tool calls. */
export function messageText(message: ChatMessage): string {
	return message.parts.map((part) => (part.type === "text" ? part.text : "")).join("");
}

/** Until when the server says to wait: a field of the answer, or `Retry-After` (seconds or a date). */
function waitUntil(values: Record<string, unknown>, header: string | null): number | undefined {
	const said = values.resetsAt ?? values.resets_at ?? values.retry_at;
	const at = typeof said === "string" ? Date.parse(said) : header === null ? NaN : /^\d+$/.test(header) ? Date.now() + Number(header) * 1000 : Date.parse(header);
	return at > Date.now() ? at : undefined;
}

/** For a problem: which action's follow-up failed, if it was one. */
const about = (asked: ChatMessage | undefined) => (asked?.metadata?.followUp === undefined ? {} : { followUp: asked.metadata.followUp });

/** The last thing asked: the person's question, or the note of a follow-up. */
const lastAsked = (messages: ChatMessage[]): ChatMessage | undefined => messages[messages.map((message) => message.role).lastIndexOf("user")];

async function refusal(response: Response): Promise<ChatProblem> {
	const { code, values } = readAnswer(await response.json().catch(() => undefined));
	const { status } = response;
	if (status === 401) return { kind: "signed_out", code };
	if (code === "chat_busy") return { kind: "busy", code };
	if (status === 413 || code === "message_too_long") return { kind: "too_long", code };
	if (status === 402 || status === 429) return { kind: "limit", code, until: waitUntil(values, response.headers.get("Retry-After")) };
	return { kind: "failed", code };
}

/**
 * One conversation with a product's agent: sends a question, reads the reply as it is written, stops
 * it, and keeps what is on screen. It lives outside the components, so a panel that closes and opens
 * again finds the same conversation, the same reply still being written and the same draft.
 *
 * Make a new one for each account: the next person on the device must not find the last one's.
 */
export class ChatSession {
	messages = $state.raw<ChatMessage[]>([]);
	/** A reply is on its way. */
	busy = $state(false);
	/** When the running question was sent, in ms. */
	since = $state(0);
	/** What is typed and not sent yet. */
	draft = $state("");
	problem = $state.raw<ChatProblem | undefined>();
	/** A limit's end, in ms, while it is ahead: nothing can be sent until then. */
	restingUntil = $state<number | undefined>();
	/** Whether the server keeps this conversation. `load` finds out. */
	keep = $state<ChatKeep>("off");
	/** For how many days, while `keep` is not `off`. */
	keepDays = $state(0);

	#options: ChatSessionOptions;
	#run: Run | undefined;
	#stoppedAt = -Infinity;
	#restTimer: ReturnType<typeof setTimeout> | undefined;
	#idle: (() => void)[] = [];
	/** The server took a question of this page's conversation. */
	#asked = false;
	/** A conversation of this page's ended before the person said no. */
	#ended = false;

	constructor(options: ChatSessionOptions) {
		this.#options = options;
		this.#open(options.messages ?? []);
	}

	#open(messages: ChatMessage[]): void {
		this.messages = messages;
		if (messages.at(-1)?.metadata?.end === "error") this.problem = { kind: "failed", ...about(lastAsked(messages)) };
	}

	/**
	 * Reads the conversation back from the server (GET `<url>/conversation`), for a page that was loaded
	 * again, and whether it is kept. Call it once, before the conversation starts: until then nothing
	 * says that the page shows the notice, and the server keeps nothing. What is on the page already
	 * stays. A reply that was still being written shows once it is whole. When it fails the chat works as before.
	 */
	async load(): Promise<void> {
		const { url } = this.#options;
		const answer = await this.#readBack();
		if (Array.isArray(answer?.messages) && (answer.messages.length > 0 || answer.running)) {
			this.#asked = true;
			if (!this.busy && this.messages.length === 0) {
				this.#open(answer.messages);
				if (answer.running) void this.#resume(answer.running);
			}
		}
		if ((answer?.keep !== "on" && answer?.keep !== "no") || typeof answer.keep_days !== "number") return;
		this.keepDays = answer.keep_days;
		this.keep = answer.keep;
		if (this.keep === "on" && choice(url).made()) await this.forget();
	}

	async #readBack(signal?: AbortSignal): Promise<ReadBack | undefined> {
		const { url, fetch: send = fetch } = this.#options;
		const response = await send(`${url}/conversation`, { headers: { Accept: "application/json" }, signal }).catch(() => undefined);
		return response?.ok ? response.json().catch(() => undefined) : undefined;
	}

	/** Waits for the reply to a question that an earlier page asked: the server writes on when that page is gone. */
	async #resume({ turn_id: turnId, text }: { turn_id: string; text: string }): Promise<void> {
		const run: Run = { turnId, abort: new AbortController() };
		const { signal } = run.abort;
		this.#run = run;
		this.busy = true;
		this.since = Date.now();
		this.problem = undefined;
		const question: ChatMessage = { id: `${turnId}:question`, role: "user", parts: [{ type: "text", text }] };
		const before = this.messages;
		this.messages = [...before, question];
		for (let lost = 0; ; ) {
			await wait(RESUME_MS, signal);
			const answer = signal.aborted ? undefined : await this.#readBack(signal);
			if (this.#run !== run) return;
			if (signal.aborted) {
				this.messages = [...before, question, { id: turnId, role: "assistant", parts: [], metadata: { end: "stopped" } }];
				return this.#finish(undefined);
			}
			if (!Array.isArray(answer?.messages)) {
				if (++lost < RESUME_TRIES) continue;
				return this.#finish({ kind: "failed" });
			}
			lost = 0;
			if (answer.running?.turn_id === turnId) continue;
			const reply = answer.messages.find((message) => message.id === turnId);
			if (!reply) {
				// Turned down, or the conversation has ended: asking again says which.
				this.messages = [...before, { ...question, metadata: { unsent: true } }];
				return this.#finish({ kind: "failed" });
			}
			this.messages = answer.messages;
			this.#finish(reply.metadata?.end === "error" ? { kind: "failed" } : undefined);
			this.#options.onend?.(reply);
			return;
		}
	}

	/**
	 * "Don't keep this chat": tells the server (POST `<url>/forget`), and every later question and start of
	 * this tab says so too (`keepFields`). `keep` says what came of it.
	 */
	async forget(): Promise<void> {
		if (this.keep !== "on" && this.keep !== "failed") return;
		const { url, fetch: send = fetch } = this.#options;
		choice(url).make();
		this.keep = "chosen";
		const tell = () => send(`${url}/forget`, { method: "POST" }).catch(() => undefined);
		let response = await tell();
		if (response?.status === 401 && this.busy) {
			await this.idle(); // The conversation may only be starting.
			response = await tell();
		}
		if (response?.ok) this.keep = this.#ended ? "late" : "no";
		else if (response?.status !== 401) this.keep = "failed";
		else if (this.#asked) this.keep = "late";
		// Else there is no conversation yet, and its start will say it.
	}

	/** What the server has to be told with each question, and with the start of a conversation: spread it into that JSON. */
	get keepFields(): { keep?: boolean; language?: string } {
		return this.keep === "off" ? {} : { keep: this.keep === "on", language: document.documentElement.lang };
	}

	/** Sends a question. False, with nothing sent, while a reply is running or the chat rests, or for blank text. */
	send(text: string): boolean {
		const question = text.trim();
		if (!question || this.busy || this.restingUntil !== undefined) return false;
		const before = this.messages;
		this.messages = [...before, { id: uuid(), role: "user", parts: [{ type: "text", text: question }] }];
		void this.#ask(before, false);
		return true;
	}

	/**
	 * Asks for one more reply that the person did not type, about an action they decided. Only its id is
	 * sent, never words: the server writes the note the agent reads. False, with nothing sent, while a
	 * reply is running, the chat rests, or a question of the person's has failed: its Try again stays.
	 * A server with nothing to add answers 204, and nothing is shown.
	 */
	followUp(actionId: string): boolean {
		const earlier = this.problem;
		if (!actionId || this.busy || this.restingUntil !== undefined || (earlier && earlier.followUp === undefined)) return false;
		const before = this.messages;
		this.messages = [...before, { id: uuid(), role: "user", parts: [], metadata: { followUp: actionId } }];
		void this.#ask(before, false, earlier);
		return true;
	}

	/** Once no reply is running: at once when none is. */
	idle(): Promise<void> {
		return this.busy ? new Promise((done) => this.#idle.push(done)) : Promise.resolve();
	}

	/** Asks the last question, or the last follow-up, again, in place of the reply that failed. */
	retry(): boolean {
		if (this.busy || this.restingUntil !== undefined) return false;
		const asked = lastAsked(this.messages);
		if (!asked) return false;
		const before = this.messages.slice(0, this.messages.indexOf(asked));
		this.messages = [...before, { ...asked, metadata: { ...asked.metadata, unsent: undefined } }];
		void this.#ask(before, !asked.metadata?.unsent);
		return true;
	}

	/** Ends the running reply here at once, keeps what was written, and tells the server to stop. */
	stop(): void {
		const run = this.#run;
		if (!run) return;
		this.#stoppedAt = Date.now();
		run.abort.abort();
		void this.#tellServer(run.turnId);
	}

	/** An empty conversation, after stopping a running reply. The draft stays, and so does the wait until a limit ends. */
	clear(): void {
		this.stop();
		this.#run = undefined;
		this.messages = [];
		this.#ended ||= this.#asked; // The server's may end too, and be kept, when the page starts a new one.
		this.#settle(undefined);
	}

	async #tellServer(turnId: string): Promise<void> {
		const { url, stopUrl = (id) => `${url}/turns/${id}/stop`, fetch: send = fetch } = this.#options;
		// A stop that is lost costs a finished reply nobody reads, so one more try is enough.
		for (let tries = 0; tries < 2; tries++) {
			const response = await send(stopUrl(turnId), { method: "POST" }).catch(() => undefined);
			if (response && response.status < 500) return;
		}
	}

	/** Asks what stands last on the page: the person's question, or a follow-up's note, with the problem that stood before it. */
	async #ask(before: ChatMessage[], retry: boolean, earlier?: ChatProblem): Promise<void> {
		const run: Run = { turnId: uuid(), abort: new AbortController() };
		this.#run = run;
		this.busy = true;
		this.since = Date.now();
		this.problem = undefined;
		const asked = this.messages;
		const question = asked.at(-1)!;
		const text = messageText(question);
		const followUp = question.metadata?.followUp;
		const show = (reply: ChatMessage) => {
			if (this.#run === run) this.messages = [...asked, reply];
		};

		const turn: ChatTurn = { turnId: run.turnId, text, ...about(question), retry, messages: before.filter((message) => !message.metadata?.unsent) };
		const reached = await this.#post(turn, run.abort.signal).catch(() => undefined);
		if (reached?.status === 204 && followUp !== undefined) {
			if (this.#run !== run) return;
			this.messages = before; // The server has nothing to add.
			this.#finish(earlier);
			return;
		}
		if (reached?.status === 401 && this.#asked) this.#ended = true;
		if (reached && !reached.ok) {
			const problem = { ...(await refusal(reached)), ...about(question) };
			if (this.#run !== run) return;
			// A 4xx was refused before it was saved; after a 5xx nobody knows, so it counts as asked.
			if (reached.status < 500) {
				this.messages = [...asked.slice(0, -1), { ...question, metadata: { ...question.metadata, unsent: true } }];
			}
			// The box counts by the product's `maxLength`; where the server's is lower, the text comes back to be cut.
			if (problem.kind === "too_long") this.draft ||= text;
			this.#finish(problem);
			return;
		}

		const reply = await this.#read(reached?.body, run, show);
		if (this.#run !== run) return;
		const failed = reply.metadata?.end === "error";
		if (!failed || reply.parts.length > 0) show(reply);
		this.#finish(failed ? { kind: "failed", ...about(question) } : undefined);
		this.#options.onend?.(reply);
	}

	/** Posts the question; while the turn stopped just before still holds its place, waits and tries again. */
	async #post(turn: ChatTurn, signal: AbortSignal): Promise<Response> {
		const { url, body = ({ turnId, text, followUp, retry }) => ({ turn_id: turnId, ...(followUp === undefined ? { text } : { action_id: followUp }), ...(retry && { retry }), ...this.keepFields }), fetch: send = fetch } = this.#options;
		for (;;) {
			const said = body(turn);
			const response = await send(url, {
				method: "POST",
				headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
				body: JSON.stringify(said),
				signal,
			});
			if (response.ok) this.#took(said);
			if (response.status !== 409 || Date.now() - this.#stoppedAt > BUSY_WINDOW_MS) return response;
			const { code } = readAnswer(await response.clone().json().catch(() => undefined));
			if (code !== "chat_busy") return response;
			await wait(BUSY_RETRY_MS, signal);
			if (signal.aborted) return response; // Never taken by the server: it stays a refused question.
		}
	}

	/** The server took a question. One that said "do not keep" has settled it for the whole conversation. */
	#took(said: unknown): void {
		this.#asked = true;
		if ((this.keep === "chosen" || this.keep === "failed") && (said as { keep?: unknown } | null)?.keep === false) this.keep = this.#ended ? "late" : "no";
	}

	/** Reads the stream to its end, showing the reply at most once a frame, and says how it ended. */
	async #read(body: ReadableStream<Uint8Array> | null | undefined, run: Run, show: (reply: ChatMessage) => void): Promise<ChatMessage> {
		let end: ChatEnd | undefined = "error";
		let reply: ChatMessage = { id: `${run.turnId}:reply`, role: "assistant", parts: [] };
		let frame = 0;
		if (body) {
			const chunks = parseJsonEventStream({ stream: body, schema: uiMessageChunkSchema }).pipeThrough(
				new TransformStream<{ success: boolean; value?: unknown }, UIMessageChunk>({
					transform(parsed, controller) {
						if (!parsed.success) return;
						const chunk = parsed.value as UIMessageChunk;
						if (chunk.type === "error") {
							end = "error";
							controller.terminate();
						} else if (chunk.type === "abort") {
							end = chunk.reason === "stopped" ? "stopped" : "deadline";
							controller.terminate();
						} else {
							if (chunk.type === "finish") end = chunk.finishReason === "length" ? "length" : chunk.finishReason === "error" ? "error" : undefined;
							controller.enqueue(chunk);
						}
					},
				}),
				{ signal: run.abort.signal }
			);
			try {
				for await (const snapshot of readUIMessageStream<UIMessage<ChatMetadata>>({ stream: chunks, terminateOnError: true })) {
					reply = { ...snapshot, id: snapshot.id || reply.id, role: "assistant" };
					frame ||= requestAnimationFrame(() => {
						frame = 0;
						show(reply);
					});
				}
			} catch {
				end = "error"; // A lost connection, or a stream this reader does not know.
			}
			cancelAnimationFrame(frame);
		}
		if (run.abort.signal.aborted) end = "stopped";
		end = reply.metadata?.end ?? end;
		return end ? { ...reply, metadata: { ...reply.metadata, end } } : reply;
	}

	#finish(problem: ChatProblem | undefined): void {
		this.#run = undefined;
		this.#settle(problem);
		if (problem?.until !== undefined) this.#rest(problem.until);
	}

	#settle(problem: ChatProblem | undefined): void {
		this.busy = false;
		this.problem = problem;
		for (const done of this.#idle.splice(0)) done();
	}

	#rest(until: number): void {
		clearTimeout(this.#restTimer);
		const left = until - Date.now();
		this.restingUntil = left > 0 ? until : undefined;
		if (left > 0) this.#restTimer = setTimeout(() => this.#rest(until), Math.min(left, LONGEST_TIMER_MS));
	}
}
