import { SvelteMap } from "svelte/reactivity";
import type { ApprovalImpact } from "../approval/impact.js";
import type { ChatSession } from "./chat-session.svelte.js";

/**
 * Where a prepared change stands, in the product's stored record. `waiting`: nothing has changed and
 * the person has not decided. `replaced`: a newer one took its place. `approved`, `declined` and
 * `withdrawn` (taken back) end a request that is answered on its own page.
 */
export type ChatActionState = "waiting" | "running" | "done" | "failed" | "cancelled" | "expired" | "replaced" | "approved" | "declined" | "withdrawn";

export type ChatActionChange = {
	/** The field's name in the reader's language. */
	label: string;
	/** The value now; `null` when there is none yet. */
	before?: string | null;
	/** The value after; `null` when the change takes it away. */
	after: string | null;
};

/**
 * A change that the product's agent prepared, as the product's server stored it: never the agent's
 * words. Every string is shown as text. The words are in the reader's language.
 */
export type ChatActionRecord = {
	id: string;
	state: ChatActionState;
	/** The act, in the product's fixed words: "Deploy api". */
	title: string;
	/** The level, its reason and what it touches, from the product's own table. */
	impact: ApprovalImpact;
	/** Where it happens: Project, Service, Host. */
	where?: { label: string; value: string }[];
	/** Every field that changes, one row each. Never leave one out: the card cuts and folds none. */
	changes?: ChatActionChange[];
	/** The product's own sentence about the change, set apart under the buttons. */
	detail?: string;
	/** When Confirm stops working on the server: ms or an ISO string. */
	expiresAt?: number | string;
	/** The server will ask for a passkey first. */
	passkey?: boolean;
	/**
	 * The page on this site where the person answers, as a path: `/requests/7`. The card then has one
	 * button, Review, which opens it in a new tab, in place of Confirm and Cancel. Any other address is refused.
	 */
	review?: string;
	/** What it does while it runs: "Deploying". */
	progress?: string;
	/** When it started to run: ms or an ISO string. */
	startedAt?: number | string;
	/** How it ended, a fixed word of the product's: "Deployed. Healthy." */
	result?: string;
	/** Free text about the end, such as a host's reason for refusing. */
	resultText?: string;
};

/**
 * What the server says after Confirm or Cancel: the state, with the result. `{ passkey: true }`
 * without a new state means that nothing ran and the person's passkey is needed first.
 */
export type ChatActionAnswer = Partial<Omit<ChatActionRecord, "id">>;

export type ChatActionsOptions = {
	session: ChatSession;
	/** The stored record in a finished tool call's output, as it stands now, or `undefined` when it holds none. */
	record: (output: unknown, tool: string) => ChatActionRecord | undefined;
	/** Posts Confirm. The server checks everything again and runs an action once, however often it is asked. */
	confirm: (action: ChatActionRecord) => Promise<ChatActionAnswer>;
	/** Posts Cancel. Nothing answered means cancelled. */
	cancel: (action: ChatActionRecord) => Promise<ChatActionAnswer | void>;
	/** Reads how a request with a `review` page stands now. The card asks while it waits, and when the person comes back to the tab. */
	read?: (action: ChatActionRecord) => Promise<ChatActionAnswer | void>;
	/** The product's own passkey step; true once the server has accepted it. */
	passkey?: (action: ChatActionRecord) => Promise<boolean>;
	/** The fixed sentence that asks for a failed or ended change again, sent as the person's message. Without it there is no such button. */
	again?: (action: ChatActionRecord) => string;
};

/** What the page is doing with an action: asking the server first, running it, or cancelling it. */
type Step = "asking" | "confirm" | "cancel";

/** Why the last press did not end it: no answer to Confirm, none to Cancel, or no passkey. */
type DecisionError = "no_answer" | "cancel_lost" | "passkey";

/** An action as the card draws it. */
export type ShownAction = {
	record: ChatActionRecord;
	/** `unknown`: a state this release does not know. It has ended as far as the page can tell. */
	state: ChatActionState | "unknown";
	step?: Step;
	error?: DecisionError;
	/** No answer came to Confirm, so the card must not say that nothing changed. */
	unsure: boolean;
	/** The last action of the chat. */
	newest: boolean;
	/** When this page started it, in ms, if it did. */
	since?: number;
};

type Note = { step?: Step; error?: DecisionError; unsure?: boolean; since?: number };

const STATES: readonly string[] = ["waiting", "running", "done", "failed", "cancelled", "expired", "replaced", "approved", "declined", "withdrawn"] satisfies ChatActionState[];
/** An action only moves on: a late answer never brings the buttons back. */
const place = (state: string) => (state === "waiting" ? 0 : state === "running" ? 1 : 2);

/** A reading that takes longer no longer holds back the next one. */
const READ_HANGS_MS = 30_000;

/** Answered on its own page. An address that is refused counts too: such a card must not offer Confirm. */
export const hasReview = (record: ChatActionRecord) => record.review !== undefined && record.review !== null;

/** News over what was known. An answer that names no page leaves the known one: a request never turns into a card with Confirm. */
function merged<T extends ChatActionAnswer>(known: T, news: ChatActionAnswer | undefined): T {
	return { ...known, ...news, review: news?.review ?? known.review };
}

/** A moment as ms; `undefined` when none is given, NaN when it can't be read. */
export function momentOf(value: number | string | undefined | null): number | undefined {
	if (value === undefined || value === null) return undefined;
	return typeof value === "number" ? value : Date.parse(value);
}

/** An end that can't be read has passed: better no button than one that never goes. */
const over = (record: ChatActionRecord, now: number) => {
	const end = momentOf(record.expiresAt);
	return end !== undefined && !(end > now);
};

/**
 * The changes that wait for the person in one chat, beside its `ChatSession` and as long-lived: what
 * the server said about each, the one that can still be decided, and the follow-up after a decision.
 * It holds and runs no change itself.
 */
export class ChatActions {
	#options: ChatActionsOptions;
	/** What the server said after the tool's output, by action. */
	#answers = new SvelteMap<string, ChatActionAnswer>();
	#notes = new SvelteMap<string, Note>();
	/** When each reading began, in ms. */
	#reading = new Map<string, number>();
	#all = $derived.by(() =>
		this.session.messages.flatMap((message) =>
			message.parts.flatMap((part) => {
				if (message.role !== "assistant" || !part.type.startsWith("tool-") || !("toolCallId" in part) || part.state !== "output-available") return [];
				const stored = this.#options.record(part.output, part.type.slice("tool-".length));
				return stored ? [{ message, callId: part.toolCallId, stored }] : [];
			})
		)
	);

	constructor(options: ChatActionsOptions) {
		this.#options = options;
	}

	get session(): ChatSession {
		return this.#options.session;
	}

	/** The action of one card, as it stands at `now`; `undefined` when the call holds none. */
	shown(card: { callId: string; message: unknown }, now = Date.now()): ShownAction | undefined {
		const at = this.#all.findIndex((one) => one.callId === card.callId && one.message === card.message);
		return at < 0 ? undefined : this.#at(at, now);
	}

	#at(at: number, now: number): ShownAction {
		const { stored } = this.#all[at]!;
		const record = this.#latest(stored);
		const note = this.#notes.get(stored.id) ?? {};
		const newest = at === this.#all.length - 1;
		let state: ShownAction["state"] = STATES.includes(record.state) ? record.state : "unknown";
		if (state === "waiting" && hasReview(record)) {
			// A newer card does not answer it: only the server knows whether it is still open.
			if (over(record, now)) state = "expired";
		} else if (state === "waiting") {
			if (note.step === "confirm") state = "running";
			else if (note.step === undefined && !newest) state = "replaced";
			else if (note.step === undefined && over(record, now)) state = "expired";
		}
		return { record, state, step: note.step, error: note.error, unsure: note.unsure ?? false, newest, since: note.since };
	}

	/** The stored record with what the server said since, unless the page has read a record that is further along. */
	#latest(stored: ChatActionRecord): ChatActionRecord {
		const said = this.#answers.get(stored.id);
		return place(stored.state) > place(said?.state ?? "waiting") ? stored : merged(stored, said);
	}

	/** The last action, while it waits and the page is not already deciding it. */
	#waiting(id: string): ChatActionRecord | undefined {
		if (this.#all.at(-1)?.stored.id !== id) return undefined;
		const { state, step, record } = this.#at(this.#all.length - 1, Date.now());
		return state === "waiting" && step === undefined && !hasReview(record) ? record : undefined;
	}

	/** The person's Confirm. A second press while it runs does nothing. */
	async confirm(id: string): Promise<void> {
		const action = this.#waiting(id);
		if (!action) return;
		const since = Date.now();
		// A change that needs a passkey does not look as if it runs before the server lets it.
		this.#notes.set(id, { step: action.passkey ? "asking" : "confirm", since });
		let answer = await this.#ask(() => this.#options.confirm(action));
		if (needsPasskey(answer)) {
			this.set({ id, passkey: true });
			this.#notes.set(id, { step: "asking", since });
			const passed = await this.#ask(async () => (await this.#options.passkey?.(action)) === true);
			if (!passed) return void this.#notes.set(id, { error: "passkey" });
			this.#notes.set(id, { step: "confirm", since: Date.now() });
			answer = await this.#ask(() => this.#options.confirm(action));
			if (needsPasskey(answer)) return void this.#notes.set(id, { error: "passkey" });
		}
		this.#settle(id, answer, { error: "no_answer", unsure: true });
	}

	/** The person's Cancel. The agent hears of it with the person's next message, so no reply follows. */
	async cancel(id: string): Promise<void> {
		const action = this.#waiting(id);
		if (!action) return;
		const unsure = this.#notes.get(id)?.unsure;
		this.#notes.set(id, { step: "cancel", unsure });
		const answer = await this.#ask(async () => (await this.#options.cancel(action)) ?? { state: "cancelled" as const });
		this.#settle(id, answer, { error: "cancel_lost", unsure });
	}

	/** Asks the product how a request that waits for an answer on its page stands. No answer changes nothing. */
	async refresh(id: string): Promise<void> {
		const stored = this.#stored(id);
		const action = stored && this.#latest(stored);
		if (!this.#options.read || !action || !hasReview(action) || action.state !== "waiting") return;
		if (Date.now() - (this.#reading.get(id) ?? -Infinity) < READ_HANGS_MS) return;
		this.#reading.set(id, Date.now());
		const now = await this.#ask(async () => this.#options.read?.(action));
		this.#reading.delete(id);
		if (now) this.set({ ...now, id });
	}

	/** Sends the product's fixed sentence that asks for the change again. False when it can't be sent now. */
	again(id: string): boolean {
		const action = this.#stored(id);
		const sentence = action && this.#options.again?.(action);
		return !!sentence && this.session.send(sentence);
	}

	get canAskAgain(): boolean {
		return !!this.#options.again;
	}

	/**
	 * Later news of an action, such as the end of one that was still running. When it ends here, the
	 * follow-up starts. An action never goes back, and one that has ended keeps its end.
	 */
	set(news: ChatActionAnswer & { id: string }): void {
		const { id, ...said } = news;
		const stored = this.#stored(id);
		const before = (stored ? this.#latest(stored) : this.#answers.get(id))?.state ?? "waiting";
		if (said.state !== undefined && (place(said.state) < place(before) || (place(before) === 2 && said.state !== before))) return;
		this.#answers.set(id, merged(this.#answers.get(id) ?? {}, said));
		const step = this.#notes.get(id)?.step;
		const reviewed = before === "waiting" && !!stored && hasReview(stored);
		const ran = before === "running" || reviewed || (before === "waiting" && (step === "confirm" || step === "asking"));
		if (ran && (said.state === "done" || said.state === "failed" || said.state === "approved")) void this.#follow(id);
	}

	#stored(id: string): ChatActionRecord | undefined {
		return this.#all.filter(({ stored }) => stored.id === id).at(-1)?.stored;
	}

	#settle(id: string, answer: ChatActionAnswer | undefined, lost: Note): void {
		if (answer?.state === undefined) return void this.#notes.set(id, lost);
		this.set({ ...answer, id });
		this.#notes.set(id, { since: this.#notes.get(id)?.since });
	}

	/** One more reply about the action, once a reply that is running has ended. */
	async #follow(id: string): Promise<void> {
		while (this.session.busy) await this.session.idle();
		if (this.#stored(id)) this.session.followUp(id);
	}

	/** The product's answer, or nothing when it failed. */
	async #ask<T>(call: () => Promise<T>): Promise<T | undefined> {
		try {
			return await call();
		} catch {
			return undefined;
		}
	}
}

const needsPasskey = (answer: ChatActionAnswer | undefined) => answer?.passkey === true && (answer.state === undefined || answer.state === "waiting");
