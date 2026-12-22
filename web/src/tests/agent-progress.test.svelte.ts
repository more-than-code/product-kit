// One line for what an agent is doing and for how long, changed in place (Product Kit xmbo).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AgentProgress, currentAction, type ActionPart } from "../lib/components/agent-progress/index.js";
import { elapsedText } from "../lib/components/agent-progress/elapsed.js";

const LABELS: Record<string, string> = { searchMail: "Searching your email", readMail: "Reading an email" };
const label = (tool: string) => LABELS[tool];
const tool = (name: string, state = "output-available", input?: unknown): ActionPart => ({ type: `tool-${name}`, state, input });
const text = (value: string): ActionPart => ({ type: "text", text: value });

describe("currentAction", () => {
	it("names the running call, not the ones before it", () => {
		expect(currentAction([tool("searchMail"), tool("readMail"), tool("readMail", "input-streaming")], label)).toBe("Reading an email");
	});

	it("names the newest of several running calls, and one still running after a newer one ended", () => {
		expect(currentAction([tool("searchMail", "input-available"), tool("readMail", "input-available")], label)).toBe("Reading an email");
		expect(currentAction([tool("searchMail", "input-available"), tool("readMail")], label)).toBe("Searching your email");
	});

	it.each(["output-available", "output-error", "output-denied"])("stays on the last call between two calls (%s)", (state) => {
		expect(currentAction([tool("readMail", state), { type: "step-start" }, { type: "reasoning", text: "Next." }, text(" ")], label)).toBe("Reading an email");
	});

	it("has nothing to name once the answer's text follows, but text before a call does not count", () => {
		expect(currentAction([tool("readMail"), text("You have two replies.")], label)).toBeUndefined();
		expect(currentAction([text("Let me look."), tool("readMail")], label)).toBe("Reading an email");
	});

	it("has nothing to name with no calls, or for a tool without words", () => {
		expect(currentAction([], label)).toBeUndefined();
		expect(currentAction([text("Hello")], label)).toBeUndefined();
		expect(currentAction([tool("newTool", "input-available")], label)).toBeUndefined();
	});

	it("gives the label the call's input", () => {
		const named = (name: string, input: unknown) => `${name}:${(input as { slug?: string } | undefined)?.slug ?? ""}`;
		expect(currentAction([tool("loadSkill", "input-available", { slug: "rehearsal" })], named)).toBe("loadSkill:rehearsal");
	});
});

describe("AgentProgress", () => {
	let app: Record<string, unknown> | undefined;
	afterEach(() => {
		if (app) unmount(app);
		app = undefined;
		document.body.innerHTML = "";
		vi.useRealTimers();
	});

	function show(initial: Record<string, unknown>) {
		const props = $state(initial);
		app = mount(AgentProgress as never, { target: document.body, props } as never);
		flushSync();
		return props;
	}
	const part = (name: string) => document.querySelector<HTMLElement>(`[data-slot=agent-progress-${name}]`)!;
	const lines = () => [...document.querySelectorAll<HTMLElement>("[data-slot=agent-progress]")];

	it("stays one line through a long run of calls, and repeating an action leaves the page untouched", async () => {
		const props = show({ idle: "Responding" });
		const line = lines()[0];
		const parts: ActionPart[] = [tool("searchMail")];
		props.action = currentAction(parts, label);
		flushSync();
		expect(part("action").textContent).toBe("Searching your email");
		parts.push(tool("readMail", "input-available"));
		props.action = currentAction(parts, label);
		flushSync();

		let changes = 0;
		const observer = new MutationObserver((records) => (changes += records.length));
		observer.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
		for (let i = 0; i < 20; i++) {
			parts[parts.length - 1] = tool("readMail");
			props.action = currentAction(parts, label);
			flushSync();
			parts.push(tool("readMail", "input-available"));
			props.action = currentAction(parts, label);
			flushSync();
		}
		await Promise.resolve();
		observer.disconnect();
		expect(changes).toBe(0);
		expect(lines()).toEqual([line]);
		expect(part("action").textContent).toBe("Reading an email");
	});

	it("is a polite status, with the idle words when there is no action and the product's class", () => {
		show({ idle: "Responding", action: "", class: "mb-2" });
		const [line] = lines();
		expect(line.getAttribute("role")).toBe("status");
		expect(part("action").textContent).toBe("Responding");
		expect(line.className).toContain("mb-2");
		expect(line.querySelectorAll("[aria-hidden=true] > .motion-safe\\:animate-pulse")).toHaveLength(3);
	});

	it("counts the seconds from when it appeared, hidden from screen readers, and stops when removed", () => {
		vi.useFakeTimers();
		show({ idle: "Responding" });
		expect(part("time").textContent).toBe("0s");
		vi.advanceTimersByTime(11_000);
		flushSync();
		expect(part("time").textContent).toBe("11s");
		expect(part("time").getAttribute("aria-hidden")).toBe("true");
		unmount(app!);
		app = undefined;
		flushSync();
		expect(vi.getTimerCount()).toBe(0);
	});

	it("counts from the turn's start when the product gives it, so coming back to a chat does not restart it", () => {
		show({ idle: "Responding", since: Date.now() - 65_500 });
		expect(part("time").textContent).toBe("1m 05s");
	});

	it.each([
		[-5000, "0s"],
		[59_999, "59s"],
		[60_000, "1m 00s"],
		[3_599_999, "59m 59s"],
		[3_720_000, "1h 02m"],
	])("writes %i ms as %s", (ms, text) => {
		expect(elapsedText(ms)).toBe(text);
	});
});
