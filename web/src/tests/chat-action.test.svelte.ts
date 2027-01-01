// A change the agent prepared: the card, its states, Confirm and Cancel, and the follow-up.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	ChatActions,
	ChatSession,
	type ChatActionAnswer,
	type ChatActionRecord,
	type ChatActionsOptions,
	type ChatMessage,
	type ChatSessionOptions,
} from "../lib/components/chat/index.js";
import { countdown } from "../lib/components/chat/countdown.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import ChatActionFixture from "./ChatActionFixture.svelte";

const NOW = Date.parse("2026-12-28T12:00:00Z");
const MINUTE = 60_000;

const record = (over: Partial<ChatActionRecord> = {}): ChatActionRecord => ({
	id: "a1",
	state: "waiting",
	title: "Deploy api",
	impact: { severity: "low", kind: "Deploy", reason: "Starts a new version.", touches: { access: false, programs: true } },
	where: [
		{ label: "Project", value: "Northwind" },
		{ label: "Host", value: "web-01" },
	],
	changes: [{ label: "Image version", before: "1.4.1", after: "1.4.2" }],
	detail: "Will deploy api with image registry.example.com/api:1.4.2",
	expiresAt: NOW + 5 * MINUTE,
	progress: "Deploying",
	...over,
});
const asks = (text: string): ChatMessage => ({ id: `q-${text}`, role: "user", parts: [{ type: "text", text }] });
const prepares = (output: ChatActionRecord, id = `r-${output.id}`): ChatMessage => ({
	id,
	role: "assistant",
	parts: [
		{ type: "text", text: "Here it is." },
		{ type: "tool-prepare", toolCallId: `call-${id}`, state: "output-available", input: {}, output } as ChatMessage["parts"][number],
	],
});

const encoder = new TextEncoder();
const stream = (...chunks: unknown[]) =>
	new Response(encoder.encode([...chunks.map((c) => JSON.stringify(c)), "[DONE]"].map((c) => `data: ${c}\n\n`).join("")), { headers: { "Content-Type": "text/event-stream" } });
const says = (text: string) => stream({ type: "start", messageId: `said-${text}` }, { type: "text-start", id: "t" }, { type: "text-delta", id: "t", delta: text }, { type: "text-end", id: "t" }, { type: "finish", finishReason: "stop" });

/** A chat with stored messages, whose requests get `answers` in turn. */
function setup(messages: ChatMessage[], options: Partial<ChatActionsOptions> = {}, answers: (Response | Promise<Response>)[] = [], sessionOptions: Partial<ChatSessionOptions> = {}) {
	const asked: Record<string, unknown>[] = [];
	const session = new ChatSession({
		url: "/api/chat",
		messages,
		fetch: (async (url: string, init?: RequestInit) => {
			if (String(url).endsWith("/stop")) return new Response(null, { status: 204 });
			asked.push(JSON.parse(String(init?.body)));
			return answers.shift() ?? new Response(null, { status: 204 });
		}) as typeof fetch,
		...sessionOptions,
	});
	const confirm = vi.fn<ChatActionsOptions["confirm"]>(async () => ({ state: "done", result: "Deployed. Healthy.", resultText: "Healthy after 12 seconds." }));
	const cancel = vi.fn<ChatActionsOptions["cancel"]>(async () => {});
	const actions = new ChatActions({ session, record: (output) => output as ChatActionRecord, confirm, cancel, ...options });
	return { session, actions, asked, confirm, cancel };
}

let app: Record<string, unknown> | undefined;
function show(actions: ChatActions) {
	app = mount(ChatActionFixture, { target: document.body, props: { actions } });
	flushSync();
}
const cards = () => [...document.querySelectorAll<HTMLElement>('[data-slot="chat-action"]')];
const card = () => cards().at(-1)!;
const press = (action: string) => card().querySelector<HTMLButtonElement>(`[data-action="${action}"]`);
const words = (el: Element = card()) => (el.textContent ?? "").replace(/\s+/g, " ").trim();
const settle = async (ms = 0) => {
	await vi.advanceTimersByTimeAsync(ms);
	flushSync();
	await tick();
};
function deferred<T>() {
	let resolve!: (value: T) => void;
	const promise = new Promise<T>((done) => (resolve = done));
	return { promise, resolve };
}

beforeEach(() => {
	vi.useFakeTimers({ now: NOW });
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	setKitTable(en);
	vi.useRealTimers();
	vi.unstubAllGlobals();
	document.body.innerHTML = "";
});

describe("the states, each as a reload finds it", () => {
	it("waits: the parts in their order, and the time that is left", async () => {
		show(setup([asks("Deploy"), prepares(record({ passkey: true }))]).actions);
		const text = words();
		const order = ["Deploy api", "Low · Deploy", "What it touches", "Northwind", "1 change", "1.4.2", "Confirm with your passkey", "Confirm with passkey", "Cancel", "Nothing has changed yet.", "This card ends in 5:00.", "Will deploy api"];
		const places = order.map((part) => text.indexOf(part));
		expect(places).not.toContain(-1);
		expect(places).toEqual([...places].sort((a, b) => a - b));
		await settle(61_000);
		expect(words()).toContain("This card ends in 3:59.");
	});

	it.each<[string, Partial<ChatActionRecord>, string[], string[]]>([
		["running", { state: "running", startedAt: NOW - 7000 }, ["Deploying", "7s", "1 change", "Northwind"], ["What it touches", "Nothing has changed"]],
		["done", { state: "done", result: "Deployed. Healthy.", resultText: "After 12 seconds." }, ["Done", "Deployed. Healthy.", "After 12 seconds.", "Northwind"], ["What it touches", "1 change", "Nothing changed"]],
		["failed", { state: "failed", result: "Refused by the host", resultText: "not allowed" }, ["Failed", "Refused by the host", "not allowed"], ["Nothing changed"]],
		["cancelled", { state: "cancelled" }, ["Cancelled", "You cancelled this. Nothing changed."], ["Northwind"]],
		["expired", { state: "expired" }, ["Ended", "This card has ended. Nothing changed."], ["Northwind"]],
		["replaced", { state: "replaced" }, ["Replaced", "A newer card took its place. Nothing changed."], ["Northwind"]],
		["unknown", { state: "paused" as never }, ["Ended", "This card has ended."], ["Nothing changed"]],
	])("%s", (state, over, has, hasNot) => {
		show(setup([prepares(record({ ...over, id: "a0" })), prepares(record(over))], { again: () => "Again" }).actions);
		expect(cards()[0]!.querySelector("button")).toBeNull(); // The same change on an older card offers nothing.
		expect(card().dataset.state).toBe(state);
		for (const part of has) expect(words()).toContain(part);
		for (const part of hasNot) expect(words()).not.toContain(part);
		expect(press("confirm")).toBeNull();
		expect(press("cancel")).toBeNull();
		expect(!!press("again")).toBe(state === "failed" || state === "expired");
	});

	it("shows nothing for a call that holds no action", () => {
		show(setup([prepares(record())], { record: () => undefined }).actions);
		expect(cards()).toHaveLength(0);
	});
});

describe("what the card shows", () => {
	it("shows names and values as typed, with hidden characters as their codes", () => {
		const name = "**x** <b>y</b> [a](https://example.com)";
		show(setup([prepares(record({ title: name, where: [{ label: name, value: name }], changes: [{ label: name, before: name, after: "a\u202Eb" }], detail: name }))]).actions);
		expect(words().split(name)).toHaveLength(7);
		expect(card().querySelector("b, strong, a, em")).toBeNull();
		expect(words()).toContain("aU+202Eb");
	});

	it("gives each of eight changes its own whole row", () => {
		const long = "x".repeat(400);
		const changes = Array.from({ length: 8 }, (_, i) => ({ label: `Field ${i}`, before: `old ${i}`, after: `${long}${i}` }));
		show(setup([prepares(record({ changes }))]).actions);
		const rows = [...card().querySelectorAll('[data-slot="chat-action-change"]')];
		expect(rows.map((row) => words(row))).toEqual(changes.map(({ label, before, after }) => `${label} Was: ${before} Now: ${after}`));
		expect(words()).toContain("8 changes");
		expect(card().querySelector("details, [aria-expanded], .truncate, [class*=line-clamp]")).toBeNull();
	});

	it("tells a new value from one that is taken away", () => {
		show(setup([prepares(record({ changes: [{ label: "Port", before: null, after: "80" }, { label: "Volume", before: "/data", after: null }] }))]).actions);
		const [added, removed] = [...card().querySelectorAll('[data-slot="chat-action-change"]')];
		expect(words(added!)).toBe("Port 80");
		expect(words(removed!)).toBe("Volume Was: /data Now: Nothing");
		expect(removed!.querySelector("[data-nothing]")).not.toBeNull();
	});

	it("draws an unknown or a missing level as High", async () => {
		show(setup([prepares(record({ impact: { severity: "tiny" as never, reason: "", touches: {} } }))]).actions);
		expect(words()).toContain("High");
		await unmount(app!);
		show(setup([prepares(record({ impact: undefined as never }))]).actions);
		expect(words()).toContain("High");
	});

	it("speaks Simplified Chinese", () => {
		setKitTable({ ...en, ...zhCN });
		show(setup([prepares(record({ passkey: true }))]).actions);
		for (const part of ["1 项更改", "用通行密钥确认", "尚未有任何更改。", "此卡片将在 5:00 后结束。"]) expect(words()).toContain(part);
	});

	it("writes the time left as a clock", () => {
		expect([0, 1, 9000, 252_000, 3_725_000, -5].map(countdown)).toEqual(["0:00", "0:01", "0:09", "4:12", "1:02:05", "0:00"]);
	});
});

describe("Confirm is hard to press by accident", () => {
	it("is off for the first 1.5 seconds and never has the focus by itself", async () => {
		const { actions, confirm } = setup([prepares(record())]);
		show(actions);
		expect(press("confirm")!.disabled).toBe(true);
		expect(press("cancel")!.disabled).toBe(false);
		press("confirm")!.click();
		await settle(1499);
		expect(press("confirm")!.disabled).toBe(true);
		await settle(1);
		expect(press("confirm")!.disabled).toBe(false);
		expect(document.activeElement).toBe(document.body);
		expect(confirm).not.toHaveBeenCalled();
	});

	it("starts the wait when the card comes on the screen", async () => {
		let seen!: (entries: { isIntersecting: boolean }[]) => void;
		vi.stubGlobal("IntersectionObserver", class {
			constructor(callback: typeof seen) { seen = callback; }
			observe() {}
			disconnect() {}
		});
		show(setup([prepares(record())]).actions);
		await settle(10_000);
		expect(press("confirm")!.disabled).toBe(true);
		seen([{ isIntersecting: true }]);
		await settle(1000);
		seen([{ isIntersecting: false }]);
		await settle(1000);
		expect(press("confirm")!.disabled).toBe(true);
		seen([{ isIntersecting: true }]);
		await settle(1500);
		expect(press("confirm")!.disabled).toBe(false);
	});

	it("is not pressed by Enter in the box, which sends the message and nothing else", async () => {
		const { actions, session, asked, confirm } = setup([prepares(record())], {}, [says("Sure.")]);
		show(actions);
		await settle(2000);
		const box = document.querySelector<HTMLTextAreaElement>('[data-slot="chat-box"]')!;
		box.focus();
		session.draft = "Wait";
		flushSync();
		box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
		await settle(100);
		expect(confirm).not.toHaveBeenCalled();
		expect(asked).toEqual([{ turn_id: expect.any(String), text: "Wait" }]);
		expect(card().dataset.state).toBe("waiting");
	});

	it("calls the product once for two presses, and keeps the focus on the card", async () => {
		const answer = deferred<ChatActionAnswer>();
		const confirm = vi.fn(() => answer.promise);
		const { actions } = setup([prepares(record())], { confirm });
		show(actions);
		await settle(1500);
		const button = press("confirm")!;
		button.focus();
		button.click();
		button.click();
		void actions.confirm("a1");
		await settle(3000);
		expect(confirm).toHaveBeenCalledOnce();
		expect(card().dataset.state).toBe("running");
		expect(words()).toContain("Deploying 3s");
		expect(document.activeElement?.tagName).toBe("H3");
		answer.resolve({ state: "done", result: "Deployed." });
		await settle();
		expect(card().dataset.state).toBe("done");
		expect(card().querySelector('[role="status"]')!.textContent).toContain("Deployed.");
		await actions.confirm("a1");
		expect(confirm).toHaveBeenCalledOnce();
	});
});

it("opens a card taller than the view at its top, and does not pull the person back up", async () => {
	const reply = deferred<Response>();
	const { actions, session } = setup([], {}, [reply.promise, says("Ok")]);
	const answer = stream({ type: "start", messageId: "r" }, { type: "tool-input-available", toolCallId: "c", toolName: "prepare", input: {} }, { type: "tool-output-available", toolCallId: "c", output: record() }, { type: "finish", finishReason: "stop" });
	show(actions);
	const log = document.querySelector<HTMLElement>('[role="log"]')!;
	let height = 500;
	Object.defineProperties(log, { scrollHeight: { get: () => height }, clientHeight: { get: () => 400 } });
	// The card begins 600 px into the conversation.
	vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
		return { top: this.matches('[data-slot="chat-action"]') ? 600 - log.scrollTop : 0 } as DOMRect;
	});
	session.send("Deploy");
	await settle(100);
	expect(log.scrollTop).toBe(500);
	height = 1500;
	reply.resolve(answer);
	await settle(100);
	expect(log.scrollTop).toBe(584);
	log.scrollTop = 1100;
	log.dispatchEvent(new Event("scroll"));
	session.messages = [...session.messages];
	await settle(100);
	expect(log.scrollTop).toBe(1100);
	session.send("Thanks");
	flushSync();
	await tick();
	expect(log.scrollTop).toBe(1500);
	vi.restoreAllMocks();
});

describe("which card can be decided", () => {
	it("only the newest of two waiting cards", async () => {
		const { actions, confirm, cancel } = setup([prepares(record()), asks("Rather 1.4.3"), prepares(record({ id: "a2" }))]);
		show(actions);
		await settle(1500);
		expect(cards().map((one) => one.dataset.state)).toEqual(["replaced", "waiting"]);
		expect(document.querySelectorAll('[data-action="confirm"]')).toHaveLength(1);
		await actions.confirm("a1");
		await actions.cancel("a1");
		expect(confirm).not.toHaveBeenCalled();
		expect(cancel).not.toHaveBeenCalled();
		// Cancelling the newer one does not bring the older one back.
		press("cancel")!.click();
		await settle();
		expect(cards().map((one) => one.dataset.state)).toEqual(["replaced", "cancelled"]);
	});

	it("goes when its time is up, without asking the server", async () => {
		const { actions, confirm, session, asked } = setup([prepares(record())], { again: ({ title }) => `Prepare again: ${title}` }, [says("Here.")]);
		show(actions);
		await settle(5 * MINUTE + 1000);
		expect(card().dataset.state).toBe("expired");
		await actions.confirm("a1");
		expect(confirm).not.toHaveBeenCalled();
		press("again")!.click();
		await settle(100);
		expect(asked[0]).toMatchObject({ text: "Prepare again: Deploy api" });
		expect(session.messages[1]).toMatchObject({ role: "user", parts: [{ text: "Prepare again: Deploy api" }] });
	});

	it("has ended when its end can't be read, and stays when it has none", async () => {
		show(setup([prepares(record({ expiresAt: "soon" }))]).actions);
		expect(card().dataset.state).toBe("expired");
		await unmount(app!);
		show(setup([prepares(record({ expiresAt: undefined }))]).actions);
		await settle(60 * MINUTE);
		expect(card().dataset.state).toBe("waiting");
		expect(words()).not.toContain("ends in");
	});

	it("does not end by the clock while Confirm is on its way", async () => {
		const answer = deferred<ChatActionAnswer>();
		const { actions } = setup([prepares(record({ expiresAt: NOW + 3000 }))], { confirm: () => answer.promise });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle(10_000);
		expect(card().dataset.state).toBe("running");
		answer.resolve({ state: "failed", result: "Refused" });
		await settle();
		expect(card().dataset.state).toBe("failed");
	});
});

describe("the decision", () => {
	it("cancels, and starts no follow-up", async () => {
		const { actions, asked, cancel } = setup([prepares(record())]);
		show(actions);
		press("cancel")!.click();
		await settle(100);
		expect(cancel).toHaveBeenCalledOnce();
		expect(card().dataset.state).toBe("cancelled");
		expect(asked).toEqual([]);
	});

	it("is refused once, takes the product's passkey step, then is confirmed once", async () => {
		const confirm = vi.fn<ChatActionsOptions["confirm"]>().mockResolvedValueOnce({ passkey: true }).mockResolvedValueOnce({ state: "done", result: "Deployed." });
		const step = deferred<boolean>();
		const passkey = vi.fn(() => step.promise);
		const { actions, asked } = setup([prepares(record())], { confirm, passkey });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle();
		expect(card().dataset.state).toBe("waiting");
		expect(words()).toContain("Confirm with your passkey");
		expect(press("confirm")!.disabled).toBe(true);
		expect(press("cancel")!.disabled).toBe(true);
		step.resolve(true);
		await settle(100);
		expect(passkey).toHaveBeenCalledOnce();
		expect(confirm).toHaveBeenCalledTimes(2);
		expect(card().dataset.state).toBe("done");
		expect(asked).toHaveLength(1);
	});

	it.each<[string, ChatActionsOptions["passkey"]]>([
		["the person closes the prompt", async () => false],
		["the step breaks", async () => Promise.reject(new Error("NotAllowedError"))],
		["the product has none", undefined],
		["the server still refuses", async () => true],
	])("stays when %s, with Confirm off for a moment again", async (why, passkey) => {
		const confirm = vi.fn<ChatActionsOptions["confirm"]>(async () => ({ passkey: true }));
		const { actions, asked } = setup([prepares(record())], { confirm, passkey });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle();
		expect(confirm).toHaveBeenCalledTimes(why === "the server still refuses" ? 2 : 1);
		expect(words()).toContain("Your passkey was not confirmed. Nothing has changed.");
		expect(press("confirm")!.disabled).toBe(true);
		await settle(1500);
		expect(press("confirm")!.disabled).toBe(false);
		expect(document.activeElement).not.toBe(press("confirm"));
		expect(asked).toEqual([]);
	});

	it("does not claim that nothing changed when no answer came", async () => {
		const confirm = vi.fn<ChatActionsOptions["confirm"]>().mockRejectedValueOnce(new Error("offline")).mockResolvedValueOnce({ state: "done" });
		const { actions } = setup([prepares(record())], { confirm });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle(1500);
		expect(words()).toContain("may already have gone through");
		expect(words()).not.toContain("Nothing has changed");
		press("confirm")!.click();
		await settle();
		expect(card().dataset.state).toBe("done");
	});

	it("does not claim it either once the time is up", async () => {
		const { actions } = setup([prepares(record())], { confirm: () => Promise.reject(new Error("offline")) });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle(6 * MINUTE);
		expect(card().dataset.state).toBe("expired");
		expect(words()).not.toContain("Nothing changed");
	});

	it("asks for Cancel again when its answer is lost, and does not speak of a change that may have run", async () => {
		const cancel = vi.fn<ChatActionsOptions["cancel"]>().mockRejectedValueOnce(new Error("offline"));
		const { actions } = setup([prepares(record())], { cancel });
		show(actions);
		press("cancel")!.click();
		await settle();
		expect(words()).toContain("Your cancel may not have gone through. Press Cancel again.");
		expect(words()).toContain("Nothing has changed yet.");
		expect(words()).not.toContain("may already have gone through");
		press("cancel")!.click();
		await settle();
		expect(card().dataset.state).toBe("cancelled");
	});

	it("remembers a lost Confirm when the Cancel after it is lost too", async () => {
		const lost = () => Promise.reject(new Error("offline"));
		const { actions } = setup([prepares(record())], { confirm: lost, cancel: lost });
		show(actions);
		await actions.confirm("a1");
		await actions.cancel("a1");
		await settle();
		expect(words()).toContain("Press Cancel again.");
		expect(words()).not.toContain("Nothing has changed");
	});

	it("shows the stored state once it is further along than the last answer", async () => {
		const { actions, session } = setup([prepares(record())], { confirm: async () => ({ state: "running", progress: "Deploying" }) });
		show(actions);
		await actions.confirm("a1");
		await settle();
		expect(card().dataset.state).toBe("running");
		session.messages = [prepares(record({ state: "done", result: "Deployed. Healthy." }))];
		await settle();
		expect(card().dataset.state).toBe("done");
		expect(words()).toContain("Deployed. Healthy.");
		actions.set({ id: "a1", state: "running" });
		await settle();
		expect(card().dataset.state).toBe("done");
	});

	it("keeps the answer over a stored state that is behind it", async () => {
		const { actions, session } = setup([prepares(record())]);
		show(actions);
		await actions.confirm("a1");
		session.messages = [prepares(record())];
		await settle();
		expect(card().dataset.state).toBe("done");
	});

	it("keeps how an action ended, and takes more about that end", async () => {
		const { actions } = setup([prepares(record({ state: "running" }))]);
		show(actions);
		actions.set({ id: "a1", state: "done", result: "Deployed." });
		actions.set({ id: "a1", state: "cancelled", result: "Cancelled." });
		actions.set({ id: "a1", state: "done", resultText: "After 12 seconds." });
		await settle();
		expect(card().dataset.state).toBe("done");
		expect(words()).toContain("Deployed. After 12 seconds.");
	});

	it("goes on when a newer card arrives while Confirm is on its way", async () => {
		const answer = deferred<ChatActionAnswer>();
		const { actions, session } = setup([prepares(record())], { confirm: () => answer.promise });
		show(actions);
		void actions.confirm("a1");
		session.messages = [...session.messages, prepares(record({ id: "a2" }))];
		await settle();
		expect(cards().map((one) => one.dataset.state)).toEqual(["running", "waiting"]);
		answer.resolve({ state: "done" });
		await settle();
		expect(cards()[0]!.dataset.state).toBe("done");
	});

	it("takes later news, but never goes back", async () => {
		const { actions, asked } = setup([prepares(record({ state: "running" }))]);
		show(actions);
		actions.set({ id: "a1", state: "waiting" });
		flushSync();
		expect(card().dataset.state).toBe("running");
		actions.set({ id: "a1", state: "done", result: "Deployed." });
		actions.set({ id: "a1", state: "running" });
		actions.set({ id: "a1", state: "done", result: "Deployed." });
		await settle(100);
		expect(card().dataset.state).toBe("done");
		expect(asked).toEqual([{ turn_id: expect.any(String), action_id: "a1" }]);
	});

	it("starts one follow-up when the news comes before the answer", async () => {
		const answer = deferred<ChatActionAnswer>();
		const { actions, asked } = setup([prepares(record())], { confirm: () => answer.promise });
		void actions.confirm("a1");
		actions.set({ id: "a1", state: "done" });
		answer.resolve({ state: "done", result: "Deployed." });
		await settle(100);
		expect(asked).toHaveLength(1);
	});
});

describe("the follow-up", () => {
	it("sends only the action's id and shows the reply without a question", async () => {
		const ended = vi.fn();
		const { actions, session, asked } = setup([asks("Deploy"), prepares(record())], {}, [says("It is live.")], { onend: ended });
		show(actions);
		await settle(1500);
		press("confirm")!.click();
		await settle(100);
		expect(asked).toEqual([{ turn_id: expect.any(String), action_id: "a1" }]);
		expect(document.querySelectorAll('[data-slot="chat-question"]')).toHaveLength(1);
		expect(document.querySelector('[role="log"]')!.textContent).toContain("It is live.");
		expect(session.messages.at(-2)).toMatchObject({ role: "user", parts: [], metadata: { followUp: "a1" } });
		expect(ended).toHaveBeenCalledOnce();
	});

	it("starts after a change that failed too", async () => {
		const { actions, asked } = setup([prepares(record())], { confirm: async () => ({ state: "failed", result: "Refused" }) });
		await actions.confirm("a1");
		await settle(100);
		expect(asked).toEqual([{ turn_id: expect.any(String), action_id: "a1" }]);
	});

	it("does not take the place of a question that failed", async () => {
		const { actions, session, asked } = setup([prepares(record())], {}, [new Response("{}", { status: 500 }), says("Here.")]);
		show(actions);
		session.send("And the logs?");
		await settle(100);
		await actions.confirm("a1");
		await settle(100);
		expect(session.followUp("a1")).toBe(false);
		expect(asked).toHaveLength(1);
		expect(session.problem).toEqual({ kind: "failed", code: undefined });
		session.retry();
		await settle(100);
		expect(asked[1]).toMatchObject({ text: "And the logs?" });
	});

	it("brings back the notice of an earlier follow-up when there is nothing to add", async () => {
		const { session } = setup([prepares(record())], {}, [new Response("{}", { status: 500 })]);
		session.followUp("a0");
		await settle(100);
		const { messages } = session;
		expect(session.followUp("a1")).toBe(true);
		await settle(100);
		expect(session.problem).toMatchObject({ kind: "failed", followUp: "a0" });
		expect(session.messages).toEqual(messages);
		// The same one asked again, and answered with nothing, is settled.
		session.retry();
		await settle(100);
		expect(session.problem).toBeUndefined();
	});

	it("does not tell the person to ask again when its reply is empty", async () => {
		const empty = () => stream({ type: "start", messageId: "e" }, { type: "finish", finishReason: "stop" });
		const { actions, session } = setup([prepares(record())], {}, [empty(), empty()]);
		show(actions);
		await actions.confirm("a1");
		await settle(100);
		const page = () => document.querySelector('[role="log"]')!.textContent;
		expect(session.messages).toHaveLength(3);
		expect(page()).not.toContain(en.chat_empty);
		session.send("Hello?");
		await settle(100);
		expect(page()).toContain(en.chat_empty);
	});

	it("takes 204 to a question for a failure, not for nothing to add", async () => {
		const { session } = setup([], {}, [new Response(null, { status: 204 })]);
		session.send("Hello?");
		await settle(100);
		expect(session.problem).toEqual({ kind: "failed" });
		expect(session.messages).toMatchObject([{ role: "user", parts: [{ text: "Hello?" }] }]);
	});

	it("waits for a running reply, and is dropped with the conversation", async () => {
		const reply = deferred<Response>();
		const { actions, session, asked } = setup([prepares(record())], {}, [reply.promise]);
		session.send("And the logs?");
		expect(session.followUp("a1")).toBe(false);
		await actions.confirm("a1");
		await settle(100);
		expect(asked).toHaveLength(1);
		reply.resolve(says("Here."));
		await settle(100);
		expect(asked.map(({ text, action_id }) => text ?? action_id)).toEqual(["And the logs?", "a1"]);

		const other = setup([prepares(record())], {}, [new Promise(() => {})]);
		other.session.send("Hi");
		await other.actions.confirm("a1");
		other.session.clear();
		await settle(100);
		expect(other.asked).toHaveLength(1);
	});

	it("does not start while the chat rests", async () => {
		const { session, asked } = setup([], {}, [new Response("{}", { status: 429, headers: { "Retry-After": "60" } })]);
		session.send("Hi");
		await settle(100);
		expect(session.followUp("a1")).toBe(false);
		expect(asked).toHaveLength(1);
	});

	it("shows nothing when the server has nothing to add", async () => {
		const { actions, session } = setup([prepares(record())], {}, [new Response(null, { status: 204 })]);
		show(actions);
		await actions.confirm("a1");
		await settle(100);
		expect(session.busy).toBe(false);
		expect(session.problem).toBeUndefined();
		expect(session.messages).toHaveLength(1);
		expect([...document.querySelectorAll('[data-slot="chat-messages"] > [role="status"]')].map(words)).toEqual([""]);
	});

	it("tells a screen reader that a reply is ready", async () => {
		const { actions } = setup([prepares(record())], {}, [says("It is live.")]);
		show(actions);
		await actions.confirm("a1");
		await settle(100);
		expect(document.querySelector('[data-slot="chat-messages"] > [role="status"]')!.textContent).toBe("The answer is ready.");
	});

	it.each([
		[429, "The assistant is resting for now. The card shows what happened."],
		[409, "The assistant could not follow up. The card shows what happened."],
		[401, "Your session has ended. Sign in again."],
	])("words a refusal (%i) without a lost message", async (status, sentence) => {
		const { actions } = setup([prepares(record())], {}, [new Response("{}", { status })]);
		show(actions);
		await actions.confirm("a1");
		await settle(100);
		const page = document.body.textContent!;
		expect(page).toContain(sentence);
		expect(page).not.toContain("Your message was not sent");
		expect(page).not.toContain("Not sent");
	});

	it("tries the same follow-up again, also after a reload", async () => {
		const broken = () => stream({ type: "start" }, { type: "error", errorText: "x" });
		const { actions, session, asked } = setup([asks("Deploy"), prepares(record())], {}, [broken(), says("Live.")]);
		await actions.confirm("a1");
		await settle(100);
		expect(session.problem).toEqual({ kind: "failed", followUp: "a1" });
		expect(session.retry()).toBe(true);
		await settle(100);
		expect(asked[1]).toEqual({ turn_id: expect.any(String), action_id: "a1", retry: true });

		const note: ChatMessage = { id: "n", role: "user", parts: [{ type: "text", text: "The program's words" }], metadata: { followUp: "a1" } };
		const failed: ChatMessage = { id: "f", role: "assistant", parts: [{ type: "text", text: "It" }], metadata: { end: "error" } };
		const stored = setup([prepares(record({ state: "done" })), note, failed]);
		show(stored.actions);
		expect(document.body.textContent).not.toContain("The program's words");
		expect(stored.session.problem).toEqual({ kind: "failed", followUp: "a1" });
		stored.session.retry();
		await settle(100);
		expect(stored.asked[0]).toEqual({ turn_id: expect.any(String), action_id: "a1", retry: true });
	});
});

describe("a request that is answered on its own page", () => {
	const request = (over: Partial<ChatActionRecord> = {}) => record({ title: "Restore orders", review: "/restore/h-7", passkey: true, ...over });
	const link = () => card().querySelector<HTMLAnchorElement>('[data-action="review"]');
	const comeBack = () => window.dispatchEvent(new Event("focus"));

	it("has one button, a link to that page in a new tab, and never the focus by itself", async () => {
		const { actions, confirm, cancel } = setup([prepares(request())]);
		show(actions);
		await settle(2000);
		expect(card().querySelectorAll("button, a")).toHaveLength(1);
		expect(link()!.getAttribute("href")).toBe("/restore/h-7");
		expect(link()!.target).toBe("_blank");
		expect(link()!.rel).toBe("noopener");
		expect(document.getElementById(link()!.getAttribute("aria-describedby")!)!.textContent).toContain("You answer this on its own page, in a new tab.");
		expect(words()).toContain("This card ends in 4:58.");
		expect(words()).not.toContain("passkey");
		expect(words()).not.toContain("Nothing has changed");
		expect(card().contains(document.activeElement)).toBe(false);
		await actions.confirm("a1");
		await actions.cancel("a1");
		expect(confirm).not.toHaveBeenCalled();
		expect(cancel).not.toHaveBeenCalled();
	});

	it.each(["https://example.com/restore/7", "//example.com/7", "/\\example.com/7", "/\t/example.com", "javascript:alert(1)", "restore/7", "", 7 as never])("refuses the address %j, and offers no Confirm in its place", async (review) => {
		show(setup([prepares(request({ review }))]).actions);
		await settle(2000);
		expect(card().querySelectorAll("button, a")).toHaveLength(0);
		expect(words()).toContain("its address is not on this site");
		expect(words()).not.toContain("You answer this");
	});

	it.each<[string, string[], string[]]>([
		["approved", ["Approved", "Northwind"], ["Nothing changed"]],
		["declined", ["Declined"], ["Northwind", "Nothing changed"]],
		["withdrawn", ["Taken back"], ["Northwind", "Nothing changed"]],
		["expired", ["Ended", "This card has ended."], ["Northwind", "Nothing changed"]],
	])("%s: says so, with the product's own text", (state, has, hasNot) => {
		const stored = request({ state: state as ChatActionRecord["state"] });
		show(setup([prepares(stored), prepares({ ...stored, id: "a2", result: "Two of five steps ran.", resultText: "See its page." })]).actions);
		for (const part of has) expect(words(cards()[0]!)).toContain(part);
		for (const one of cards()) for (const part of hasNot) expect(words(one)).not.toContain(part);
		expect(words()).toContain("Two of five steps ran. See its page.");
		expect(words()).not.toContain("This card has ended.");
		expect(link()).toBeNull();
	});

	it("is read again when the person comes back, and the agent follows up on a yes", async () => {
		let now: ChatActionAnswer = { state: "waiting" };
		const read = vi.fn(async () => now);
		const { actions, asked } = setup([prepares(request())], { read });
		show(actions);
		await settle();
		link()!.focus();
		read.mockClear();
		now = { state: "approved", result: "Approved. The restore has started." };
		comeBack();
		await settle();
		expect(read).toHaveBeenCalledTimes(1);
		expect(card().dataset.state).toBe("approved");
		expect(words()).toContain("Approved. The restore has started.");
		expect(document.activeElement?.tagName).toBe("H3");
		expect(asked).toEqual([expect.objectContaining({ action_id: "a1" })]);
		comeBack();
		await settle(60_000);
		expect(read).toHaveBeenCalledTimes(1);
		expect(asked).toHaveLength(1);
	});

	it.each(["declined", "withdrawn", "expired"] as const)("starts no follow-up when it was %s", async (state) => {
		const { actions, asked } = setup([prepares(request())], { read: async () => ({ state }) });
		show(actions);
		await settle(100);
		expect(card().dataset.state).toBe(state);
		expect(asked).toHaveLength(0);
	});

	it("is read every ten seconds while the tab is in view, one reading at a time", async () => {
		const read = vi.fn(async () => {});
		show(setup([prepares(request())], { read }).actions);
		await settle(30_500);
		expect(read).toHaveBeenCalledTimes(4);
		const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
		await settle(30_000);
		expect(read).toHaveBeenCalledTimes(4);
		hidden.mockRestore();
		read.mockImplementation(() => new Promise<void>(() => {}));
		document.dispatchEvent(new Event("visibilitychange"));
		comeBack();
		expect(read).toHaveBeenCalledTimes(5);
		await settle(40_000);
		expect(read).toHaveBeenCalledTimes(6);
		await unmount(app!);
		app = undefined;
		await settle(60_000);
		comeBack();
		expect(read).toHaveBeenCalledTimes(6);
	});

	it.each([undefined, null])("keeps its page when an answer says review: %s, and never offers Confirm", async (review) => {
		const none = { review } as ChatActionAnswer;
		const { actions, confirm, cancel } = setup([prepares(request())], { read: async () => ({ state: "waiting", ...none }) });
		show(actions);
		await settle(2000);
		actions.set({ id: "a1", ...none });
		await settle(2000);
		expect(link()!.getAttribute("href")).toBe("/restore/h-7");
		expect(press("confirm")).toBeNull();
		await actions.confirm("a1");
		await actions.cancel("a1");
		expect(confirm).not.toHaveBeenCalled();
		expect(cancel).not.toHaveBeenCalled();
		actions.set({ id: "a1", state: "expired", ...none });
		await settle();
		expect(words()).toContain("This card has ended.");
		expect(words()).not.toContain("Nothing changed");
	});

	it("keeps the card when a reading fails", async () => {
		show(setup([prepares(request())], { read: () => Promise.reject(new Error("offline")) }).actions);
		await settle(100);
		expect(link()).not.toBeNull();
	});

	it("is not replaced by a newer card, which may be the one that takes it back", () => {
		show(setup([prepares(request()), prepares(record({ id: "a2" }))]).actions);
		expect(cards()[0]!.dataset.state).toBe("waiting");
		expect(cards()[0]!.querySelector('[data-action="review"]')).not.toBeNull();
		expect(press("confirm")).not.toBeNull();
	});

	it("claims nothing when its time is up, and still hears of a yes", async () => {
		let now: ChatActionAnswer = { state: "waiting" };
		show(setup([prepares(request())], { read: async () => now }).actions);
		await settle(5 * MINUTE + 1000);
		expect(card().dataset.state).toBe("expired");
		expect(words()).toContain("This card has ended.");
		expect(words()).not.toContain("Nothing changed");
		now = { state: "approved" };
		comeBack();
		await settle();
		expect(card().dataset.state).toBe("approved");
	});

	it("speaks Simplified Chinese", () => {
		setKitTable(zhCN);
		show(setup([prepares(request())]).actions);
		expect(words()).toContain("查看请求");
		expect(words()).toContain("请在它自己的页面上答复");
	});
});
