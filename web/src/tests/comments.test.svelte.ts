// A record's comments: the state, the panel and the button beside a line (Product Kit svqn, part 5).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CommentButton, CommentPanel, createComments, quoteOf, type CommentsApi, type ThreadItem } from "../lib/components/comments/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const at = (minute: number) => `2026-12-25T10:${String(minute).padStart(2, "0")}:00Z`;
const thread = (id: string, minute: number, more: Partial<ThreadItem> = {}): ThreadItem => ({
	id,
	comments: [{ id: `${id}-1`, by: { name: "Mira" }, at: at(minute), text: `text of ${id}` }],
	...more,
});
const text = (el: Element | null | undefined) => el?.textContent?.replace(/\s+/g, " ").trim();
const settle = async () => {
	await new Promise((r) => setTimeout(r, 0));
	await tick();
	flushSync();
};

/** The product's routes over a list in memory, as `server/comments` behaves. */
function server(threads: ThreadItem[], pageSize = 100) {
	const all = new Map(threads.map((t) => [t.id, t]));
	const change = (id: string, to: Partial<ThreadItem>) => {
		const next = { ...all.get(id)!, ...to };
		all.set(id, next);
		return next;
	};
	const api = {
		list: vi.fn<CommentsApi["list"]>(async ({ closed, before }) => {
			const list = [...all.values()].filter((t) => !!t.closed === closed).sort((a, b) => (a.comments[0].at < b.comments[0].at ? 1 : -1));
			const from = before ? list.findIndex((t) => t.id === before) + 1 : 0;
			const page = list.slice(from, from + pageSize);
			return { threads: page, next: list.length > from + pageSize ? page.at(-1)!.id : undefined };
		}),
		start: vi.fn<CommentsApi["start"]>(async ({ text, ...rest }) => {
			const t = { ...rest, id: "new", comments: [{ id: "new-1", by: { name: "Joe" }, at: at(59), text, mine: true }] };
			all.set(t.id, t);
			return t;
		}),
		answer: vi.fn<CommentsApi["answer"]>(async (id, text) => change(id, { comments: [...all.get(id)!.comments, { id: `${id}-2`, by: { name: "Joe" }, at: at(58), text, mine: true }] })),
		close: vi.fn<CommentsApi["close"]>(async (id) => change(id, { closed: { by: { name: "Joe" }, at: at(57) } })),
		reopen: vi.fn<CommentsApi["reopen"]>(async (id) => change(id, { closed: undefined })),
		remove: vi.fn<CommentsApi["remove"]>(async (id, comment) => change(id, { comments: all.get(id)!.comments.map((c) => (c.id === comment ? { ...c, text: "", deleted: true } : c)) })),
	};
	return api;
}
const ids = (list: readonly ThreadItem[]) => list.map((t) => t.id);

describe("createComments", () => {
	it("loads every page of the open threads and counts them by line", async () => {
		const api = server([thread("a", 1, { anchor: "x" }), thread("b", 2, { anchor: "x" }), thread("c", 3), thread("d", 4, { closed: { by: { name: "Joe" }, at: at(5) } })], 1);
		const comments = createComments(api);
		expect(comments.status).toBe("loading");
		await comments.load();
		expect(comments.status).toBe("ready");
		expect(ids(comments.open)).toEqual(["c", "b", "a"]);
		expect([comments.openOn("x"), comments.openOn(""), comments.openOn("y")]).toEqual([2, 1, 0]);
	});

	it("keeps what is there when a later load fails, and tries again", async () => {
		const api = server([thread("a", 1)]);
		const comments = createComments(api);
		await comments.load();
		api.list.mockRejectedValueOnce(new Error("x"));
		await comments.load();
		expect(comments.status).toBe("failed");
		expect(ids(comments.open)).toEqual(["a"]);
		await comments.load();
		expect(comments.status).toBe("ready");
	});

	it("moves a thread between open and closed, in its place", async () => {
		const comments = createComments(server([thread("a", 1), thread("b", 2), thread("c", 3)]));
		await comments.load();
		await comments.close("b");
		expect([ids(comments.open), ids(comments.closed)]).toEqual([["c", "a"], []]);
		await comments.loadClosed();
		expect(ids(comments.closed)).toEqual(["b"]);
		await comments.close("a");
		expect(ids(comments.closed)).toEqual(["b", "a"]);
		await comments.reopen("b");
		expect([ids(comments.open), ids(comments.closed)]).toEqual([["c", "b"], ["a"]]);
	});

	it("does not lose a change to a list that was asked for before it", async () => {
		const api = server([thread("a", 1)]);
		const comments = createComments(api);
		await comments.load();
		let answer = (_: { threads: ThreadItem[] }) => {};
		api.list.mockReturnValueOnce(new Promise((r) => (answer = r)));
		const late = comments.load();
		await comments.start({ text: "mine" });
		answer({ threads: [thread("a", 1)] });
		await late;
		expect(ids(comments.open)).toEqual(["new", "a"]);
	});
});

describe("createComments beside other changes", () => {
	const held = (api: ReturnType<typeof server>, threads: ThreadItem[]) => {
		let answer = (_: { threads: ThreadItem[] }) => {};
		api.list.mockReturnValueOnce(new Promise((r) => (answer = r)));
		return () => answer({ threads });
	};
	const joe = { by: { name: "Joe" }, at: at(50) };

	it("keeps both the first load and a comment sent while it runs", async () => {
		const api = server([]);
		const comments = createComments(api);
		const arrive = held(api, [thread("a", 1), thread("b", 2)]);
		const first = comments.load();
		await comments.start({ text: "mine" });
		expect([comments.status, ids(comments.open)]).toEqual(["loading", ["new"]]);
		arrive();
		await first;
		expect([comments.status, ids(comments.open), comments.openOn("")]).toEqual(["ready", ["new", "b", "a"], 3]);
	});

	it("still says that a load failed after a comment is sent", async () => {
		const api = server([thread("a", 1)]);
		const comments = createComments(api);
		api.list.mockRejectedValueOnce(new Error("x"));
		await comments.load();
		await comments.start({ text: "mine" });
		expect([comments.status, ids(comments.open)]).toEqual(["failed", ["new"]]);
		await comments.load();
		expect([comments.status, ids(comments.open)]).toEqual(["ready", ["new", "a"]]);
	});

	it("reads the closed ones again too, so a thread is in one list only", async () => {
		const api = server([thread("a", 1), thread("b", 2, { closed: joe }), thread("c", 3, { closed: joe }), thread("d", 4, { closed: joe })], 1);
		const comments = createComments(api);
		await comments.load();
		await comments.loadClosed();
		await comments.loadClosed();
		expect(ids(comments.closed)).toEqual(["d", "c"]);
		await api.reopen("c"); // somebody else
		await api.close("a");
		await comments.load();
		expect([ids(comments.open), ids(comments.closed), comments.moreClosed]).toEqual([["c"], ["d", "b"], true]);
	});

	it("does not lose a thread closed while the closed ones are on their way", async () => {
		const api = server([thread("a", 1)]);
		const comments = createComments(api);
		await comments.load();
		const arrive = held(api, []);
		const reading = comments.loadClosed();
		await comments.close("a");
		arrive();
		await reading;
		expect([ids(comments.open), ids(comments.closed)]).toEqual([[], ["a"]]);
	});
});

describe("quoteOf", () => {
	it("cuts to 500 characters and drops what the server refuses", () => {
		expect(quoteOf(" a\r\nb\u0007\tc ")).toBe("a\nb\tc");
		expect([...quoteOf("😀".repeat(600))]).toHaveLength(500);
	});
});

describe("CommentButton", () => {
	it("names the line and how many are open", () => {
		const onclick = vi.fn();
		const props = $state({ line: "Title", count: 0, onclick });
		app = mount(CommentButton, { target: document.body, props });
		const button = document.querySelector("button")!;
		expect([button.getAttribute("aria-label"), text(button)]).toEqual(["Comment on Title", ""]);
		props.count = 2;
		flushSync();
		expect([button.getAttribute("aria-label"), text(button)]).toEqual(["Comments on Title, 2 open", "2"]);
		button.click();
		expect(onclick).toHaveBeenCalledOnce();
	});
});

describe("CommentPanel", () => {
	const lines: Record<string, { label: string; text?: string }> = { title: { label: "Title", text: "At the café" }, opening: { label: "Opening", text: "Kia ora!" } };
	const show = async (threads: ThreadItem[], props: Record<string, unknown> = {}, pageSize?: number) => {
		const api = server(threads, pageSize);
		const comments = createComments(api);
		const state = $state<Record<string, unknown>>({ comments, line: (a: string) => lines[a] ?? null, formatDate: (iso: string) => iso.slice(11, 16), version: 7, ...props });
		app = mount(CommentPanel, { target: document.body, props: state as never });
		await comments.load();
		await settle();
		return { api, comments, state };
	};
	const cards = () => [...document.querySelectorAll<HTMLElement>("[data-thread]")];
	const card = (id: string) => cards().find((c) => c.dataset.thread === id)!;
	const button = (name: string, within: ParentNode = document) => [...within.querySelectorAll("button")].find((b) => text(b) === name);
	const press = async (name: string, within?: ParentNode) => {
		button(name, within)!.click();
		await settle();
	};
	const write = async (value: string, within: ParentNode = document) => {
		const box = within.querySelector("textarea")!;
		box.value = value;
		box.dispatchEvent(new Event("input", { bubbles: true }));
		await settle();
	};

	it("keeps an answer that is being written when somebody else closes the thread", async () => {
		const { api, comments } = await show([thread("a", 3), thread("b", 2, { anchor: "title" })]);
		await press("Answer", card("a"));
		await write("Half an ans", card("a"));
		await api.close("a"); // somebody else
		await comments.load();
		await settle();
		expect(cards().map((c) => c.dataset.thread)).toEqual(["a", "b"]); // in its place, with the focus
		expect(document.activeElement).toBe(card("a").querySelector("textarea"));
		expect(card("a").querySelector("textarea")!.value).toBe("Half an ans");
		expect(text(card("a").querySelector("[role=status]"))).toBe("Someone closed this thread in the meantime. Reopen it to answer.");
		await press("Show closed comments"); // it is not there a second time
		expect(cards()).toHaveLength(2);
		await press("Reopen", card("a"));
		expect(card("a").querySelector("[role=status]")).toBeNull();
		expect(document.activeElement).toBe(card("a").querySelector("textarea"));
		await press("Answer", card("a"));
		expect(api.answer).toHaveBeenCalledWith("a", "Half an ans");
		expect(card("a").querySelector("textarea")).toBeNull();
	});

	it("offers Reopen when an answer is refused since the thread was closed", async () => {
		const { api } = await show([thread("a", 1)]);
		await press("Answer", card("a"));
		await write("Late", card("a"));
		await api.close("a");
		api.answer.mockRejectedValueOnce({ error: "thread_closed" });
		await press("Answer", card("a"));
		await settle();
		expect(button("Reopen", card("a"))).toBeTruthy();
		expect(card("a").querySelector("textarea")!.value).toBe("Late");
		await press("Cancel", card("a"));
		expect(cards()).toHaveLength(0);
	});

	it("keeps what is being written when its line goes away", async () => {
		const { state } = await show([thread("b", 2, { anchor: "title" })], { anchor: "title" });
		await write("New");
		await press("Answer", card("b"));
		await write("Reply", card("b"));
		state.line = () => null;
		await settle();
		expect(card("b").querySelector("textarea")!.value).toBe("Reply");
		await press("All comments");
		expect(document.querySelector("textarea")!.value).toBe("New");
	});

	it("says beside an answer who will read it", async () => {
		await show([thread("a", 1, { audience: "client" })], { audiences: [{ value: "team", label: "Team" }, { value: "client", label: "Client too" }] });
		await press("Answer", card("a"));
		expect(text(card("a").querySelector("form"))).toContain("Who can see it Client too");
	});

	it("shows threads as text, with who wrote for whom, the quote and what became of the line", async () => {
		const oncompare = vi.fn();
		await show(
			[
				thread("a", 1, { anchor: "opening", version: 3, quote: "Hello!", comments: [{ id: "1", by: { name: "Joe", agent: "Claude" }, at: at(1), text: "<b>Shorter</b>\u200b" }] }),
				thread("b", 2, { anchor: "title", version: 3, quote: "At the café" }),
				thread("c", 3, { anchor: "gone", version: 2, quote: "Bye" }),
				thread("d", 4),
			],
			{ oncompare }
		);
		expect(cards().map((c) => c.dataset.thread)).toEqual(["d", "b", "a", "c"]);
		expect(text(card("a"))).toBe("Opening Close Hello! Written on version 3. The line has changed since. What changed Claude, for Joe agent 10:01 <b>Shorter</b>U+200B Answer");
		expect(text(card("b"))).toBe("Title Close At the café Written on version 3. Mira 10:02 text of b Answer");
		expect(text(card("d"))).toContain("The whole record");
		expect(text(card("c"))).toContain("A line that is no longer there Close Bye");
		expect(text(card("c").closest("ul")!.previousElementSibling)).toBe("On lines that are no longer there");
		await press("What changed", card("a"));
		expect(oncompare).toHaveBeenCalledWith(3);
	});

	it("starts a thread on the line that was chosen, with its words and the version, and goes to it", async () => {
		const { api, state } = await show([thread("a", 1), thread("b", 2, { anchor: "title" })], { audiences: [{ value: "team", label: "Team" }, { value: "client", label: "Client too" }] });
		state.anchor = "title";
		flushSync();
		expect(cards().map((c) => c.dataset.thread)).toEqual(["b"]);
		expect(text(document.querySelector("label"))).toBe("Comment on Title");
		const select = document.querySelector("select")!;
		expect(select.value).toBe("team");
		select.value = "client";
		select.dispatchEvent(new Event("change", { bubbles: true }));
		await write("Nice");
		await press("Comment");
		expect(api.start).toHaveBeenCalledWith({ text: "Nice", anchor: "title", version: 7, quote: "At the café", audience: "client" });
		// The next one is for the narrowest again: a choice that stayed would tell the client by accident.
		expect(select.value).toBe("team");
		expect(document.activeElement).toBe(card("new"));
		expect(text(card("new"))).toContain("Client too");
		expect(document.querySelector("textarea")!.value).toBe("");
		await press("All comments");
		expect(cards()).toHaveLength(3);
	});

	it("keeps what was typed when it is refused, and sends nothing when it is empty", async () => {
		const { api } = await show([]);
		expect(document.body.textContent).toContain("No open comments.");
		await write("  ");
		await press("Comment");
		expect(api.start).not.toHaveBeenCalled();
		api.start.mockRejectedValueOnce({ error: "too_many_threads" });
		await write("Nice");
		await press("Comment");
		expect(text(document.querySelector("[role=alert]"))).toBe("There are too many open comments here. Close some first.");
		expect(document.querySelector("textarea")!.value).toBe("Nice");
		await press("Comment");
		expect(api.start).toHaveBeenLastCalledWith({ text: "Nice", version: 7, audience: undefined });
	});

	it("answers under the thread, and gives the focus back", async () => {
		const { api } = await show([thread("a", 1)]);
		await press("Answer", card("a"));
		expect(document.activeElement).toBe(card("a").querySelector("textarea"));
		await write("Done", card("a"));
		await press("Answer", card("a"));
		expect(api.answer).toHaveBeenCalledWith("a", "Done");
		expect(card("a").querySelector("textarea")).toBeNull();
		expect(text(card("a"))).toContain("Joe 10:58 Done");
		expect(document.activeElement).toBe(button("Answer", card("a")));
		await press("Answer", card("a"));
		await press("Cancel", card("a"));
		expect(card("a").querySelector("textarea")).toBeNull();
	});

	it("closes a thread, shows the closed ones on a press, and opens one again", async () => {
		const { api } = await show([thread("a", 1), thread("b", 2)]);
		api.close.mockRejectedValueOnce(new Error("x"));
		await press("Close", card("a"));
		expect(text(card("a").querySelector("[role=alert]"))).toBe("That did not work. Try again.");
		await press("Close", card("a"));
		expect(cards().map((c) => c.dataset.thread)).toEqual(["b"]);
		expect(document.activeElement).toBe(document.querySelector("[data-slot=comment-panel]"));
		await press("Show closed comments");
		expect(text(card("a"))).toBe("The whole record closed Reopen Mira 10:01 text of a Closed by Joe, 10:57");
		await press("Reopen", card("a"));
		expect(text(card("a"))).toContain("Answer");
		expect(document.body.textContent).toContain("No closed comments.");
	});

	it("reads the closed ones a page at a time, and says when it failed", async () => {
		const closed = { by: { name: "Joe" }, at: at(9) };
		const { api } = await show([thread("a", 1, { closed }), thread("b", 2, { closed })], {}, 1);
		api.list.mockRejectedValueOnce(new Error("x"));
		await press("Show closed comments");
		expect(text(document.querySelector("[role=alert]"))).toBe("The comments could not be loaded.");
		await press("Try again");
		expect(cards()).toHaveLength(1);
		await press("Show older closed comments");
		expect(cards().map((c) => c.dataset.thread)).toEqual(["b", "a"]);
		expect(button("Show older closed comments")).toBeUndefined();
	});

	it("deletes one's own comment only after the question, and keeps its place", async () => {
		const { api } = await show([thread("a", 1, { comments: [{ id: "1", by: { name: "Mira" }, at: at(1), text: "hers" }, { id: "2", by: { name: "Joe" }, at: at(2), text: "mine", mine: true }] })]);
		expect([...card("a").querySelectorAll("button")].filter((b) => text(b) === "Delete")).toHaveLength(1);
		await press("Delete", card("a"));
		expect(api.remove).not.toHaveBeenCalled();
		const dialog = document.querySelector("[role=alertdialog]")!;
		expect(text(dialog)).toContain("Delete your comment?");
		await press("Delete", dialog);
		expect(api.remove).toHaveBeenCalledWith("a", "2");
		await vi.waitFor(() => expect(document.querySelector("[role=alertdialog]")).toBeNull());
		expect(text(card("a"))).toContain("hers Joe 10:02 This comment was deleted.");
		expect(button("Delete", card("a"))).toBeUndefined();
		await vi.waitFor(() => expect(document.activeElement).toBe(card("a")));
	});

	it("says when the comments could not be loaded, and loads them again", async () => {
		const { api, comments } = await show([thread("a", 1)]);
		api.list.mockRejectedValueOnce(new Error("x"));
		await comments.load();
		await settle();
		expect(text(document.querySelector("[data-slot=error-state-message]"))).toBe("The comments could not be loaded.");
		expect(cards()).toHaveLength(1);
		await press("Try again");
		expect(document.querySelector("[data-slot=error-state]")).toBeNull();
	});
});
