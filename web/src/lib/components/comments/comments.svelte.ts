import { readAnswer } from "../i18n/error-text.js";
import { kitText } from "../i18n/kit-text.svelte.js";
import type { VersionBy } from "../version-history/index.js";

/** One comment as `server/comments` answers it. */
export type CommentItem = {
	id: string;
	by: VersionBy;
	/** ISO 8601. */
	at: string;
	/** Empty once it is `deleted`. */
	text: string;
	deleted?: boolean;
	/** The person, or their agent, wrote it: they may delete it. */
	mine?: boolean;
};
/** A thread as `server/comments` answers it. */
export type ThreadItem = {
	id: string;
	/** The product's path to the line or field; without it, the whole record. */
	anchor?: string;
	/** The version it was written on. */
	version?: number;
	/** What the line said then. */
	quote?: string;
	audience?: string;
	closed?: { by: VersionBy; at: string };
	/** The oldest first. */
	comments: CommentItem[];
};
export type NewThread = { text: string; anchor?: string; version?: number; quote?: string; audience?: string };

/** The product's calls to its own routes for one record. Each rejects with the refusal. */
export type CommentsApi = {
	list: (which: { closed: boolean; before?: string }) => Promise<{ threads: ThreadItem[]; next?: string }>;
	start: (thread: NewThread) => Promise<ThreadItem>;
	answer: (threadId: string, text: string) => Promise<ThreadItem>;
	close: (threadId: string) => Promise<ThreadItem>;
	reopen: (threadId: string) => Promise<ThreadItem>;
	remove: (threadId: string, commentId: string) => Promise<ThreadItem>;
};
export type Comments = ReturnType<typeof createComments>;

/** The server's limits (`server/comments`). */
export const MAX_COMMENT = 4000;
const MAX_QUOTE = 500;
/** The server keeps 500 open threads on a record, and answers 100 at a time. */
const MAX_PAGES = 10;

const started = (t: ThreadItem) => Date.parse(t.comments[0]?.at ?? "") || 0;
export const lastFirst = (threads: ThreadItem[]): ThreadItem[] => threads.sort((a, b) => started(b) - started(a));

/**
 * One record's comments, for its `CommentPanel` and the `CommentButton`s beside its lines. Call
 * `load()` when the page opens, and again when the record changed. Make a new one for another record.
 */
export function createComments(api: CommentsApi) {
	let open = $state.raw<ThreadItem[]>([]);
	let closed = $state.raw<ThreadItem[]>([]);
	let status = $state<"loading" | "ready" | "failed">("loading");
	let closedLoaded = $state(false);
	let olderClosed = $state<string | undefined>();
	/** Only the latest load may change the lists. */
	let run = 0;
	/** For each list that is on its way, what changed since it was asked for: it may not know yet. */
	const waiting = new Set<Map<string, ThreadItem>>();

	const counts = $derived.by(() => {
		const map = new Map<string, number>();
		for (const { anchor = "" } of open) map.set(anchor, (map.get(anchor) ?? 0) + 1);
		return map;
	});

	/** The list with this thread as it is now, in its place, or without it. */
	function placed(list: ThreadItem[], thread: ThreadItem, belongs: boolean): ThreadItem[] {
		if (!belongs) return list.filter((t) => t.id !== thread.id);
		if (list.some((t) => t.id === thread.id)) return list.map((t) => (t.id === thread.id ? thread : t));
		return lastFirst([...list, thread]);
	}
	function place(thread: ThreadItem): ThreadItem {
		for (const changes of waiting) changes.set(thread.id, thread);
		open = placed(open, thread, !thread.closed);
		if (closedLoaded) closed = placed(closed, thread, !!thread.closed);
		return thread;
	}
	/** Runs `read` and answers with it what changed meanwhile. */
	async function noting<T>(read: () => Promise<T>): Promise<[T, Iterable<ThreadItem>]> {
		const changes = new Map<string, ThreadItem>();
		waiting.add(changes);
		try {
			return [await read(), changes.values()];
		} finally {
			waiting.delete(changes);
		}
	}
	/** The open threads, or the closed ones: at least as many as this, where there are. */
	async function read(which: { closed: boolean }, atLeast: number) {
		const found = new Map<string, ThreadItem>();
		let next: string | undefined;
		for (let page = 0; page < MAX_PAGES; page++) {
			const answer = await api.list({ ...which, before: next });
			for (const t of answer.threads) found.set(t.id, t);
			next = answer.next;
			if (!next || found.size >= atLeast) break;
		}
		return { threads: [...found.values()], next };
	}

	return {
		get status() {
			return status;
		},
		/** The open threads, the last started first. */
		get open(): readonly ThreadItem[] {
			return open;
		},
		get closed(): readonly ThreadItem[] {
			return closed;
		},
		get closedLoaded() {
			return closedLoaded;
		},
		get moreClosed() {
			return olderClosed !== undefined;
		},
		/** How many open threads a line has; "" is the whole record. */
		openOn: (anchor: string): number => counts.get(anchor) ?? 0,

		/** Reads the threads again, the closed ones too if they are shown. What is there stays until the answer is in. */
		async load(): Promise<void> {
			const mine = ++run;
			if (status === "failed") status = "loading";
			try {
				const [[opened, ended], changes] = await noting(() =>
					Promise.all([read({ closed: false }, Infinity), closedLoaded ? read({ closed: true }, closed.length) : undefined])
				);
				if (mine !== run) return;
				open = opened.threads;
				if (ended) {
					closed = ended.threads;
					olderClosed = ended.next;
				}
				for (const thread of changes) place(thread);
				status = "ready";
			} catch {
				if (mine === run) status = "failed"; // what failed is the product's to log
			}
		},
		/** Reads the closed threads, or the older ones after those that are there. */
		async loadClosed(): Promise<void> {
			const [answer, changes] = await noting(() => api.list({ closed: true, before: olderClosed }));
			const known = new Set([...open, ...closed].map((t) => t.id));
			closed = [...closed, ...answer.threads.filter((t) => !known.has(t.id))];
			olderClosed = answer.next;
			closedLoaded = true;
			for (const thread of changes) place(thread);
		},
		start: async (thread: NewThread) => place(await api.start(thread)),
		answer: async (threadId: string, text: string) => place(await api.answer(threadId, text)),
		close: async (threadId: string) => place(await api.close(threadId)),
		reopen: async (threadId: string) => place(await api.reopen(threadId)),
		remove: async (threadId: string, commentId: string) => place(await api.remove(threadId, commentId)),
	};
}

/** A line's text as a quote keeps it: without control characters, at most 500 characters. */
export function quoteOf(text: string): string {
	const plain = text.replace(/\r\n/g, "\n").replace(/(?![\n\t])\p{Cc}/gu, "").trim();
	return Array.from(plain.slice(0, 2 * MAX_QUOTE)).slice(0, MAX_QUOTE).join("").trim();
}

/** What to tell a person whose comment, answer or close was refused. */
export function commentErrorText(error: unknown): string {
	switch (readAnswer(error).code) {
		case "thread_closed":
			return kitText("comment_error_closed");
		case "thread_full":
			return kitText("comment_error_full");
		case "too_many_threads":
			return kitText("comment_error_many");
		case "invalid_comment":
			return kitText("comment_error_text");
		case "comment_not_found":
			return kitText("comment_error_gone");
		default:
			return kitText("comment_error");
	}
}
