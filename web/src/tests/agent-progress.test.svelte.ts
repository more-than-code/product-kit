// One line for what an agent is doing, changed in place (Product Kit xmbo).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { AgentProgress, currentAction, type ActionPart } from "../lib/components/agent-progress/index.js";

const LABELS: Record<string, string> = { searchMail: "Searching your email…", readMail: "Reading an email…" };
const label = (tool: string) => LABELS[tool];
const tool = (name: string, state = "output-available", input?: unknown): ActionPart => ({ type: `tool-${name}`, state, input });
const text = (value: string): ActionPart => ({ type: "text", text: value });

describe("currentAction", () => {
	it("names the running call, not the ones before it", () => {
		expect(currentAction([tool("searchMail"), tool("readMail"), tool("readMail", "input-streaming")], label)).toBe("Reading an email…");
	});

	it("names the newest of several running calls, and one still running after a newer one ended", () => {
		expect(currentAction([tool("searchMail", "input-available"), tool("readMail", "input-available")], label)).toBe("Reading an email…");
		expect(currentAction([tool("searchMail", "input-available"), tool("readMail")], label)).toBe("Searching your email…");
	});

	it.each(["output-available", "output-error", "output-denied"])("stays on the last call between two calls (%s)", (state) => {
		expect(currentAction([tool("readMail", state), { type: "step-start" }, { type: "reasoning", text: "Next." }, text(" ")], label)).toBe("Reading an email…");
	});

	it("has nothing to name once the answer's text follows, but text before a call does not count", () => {
		expect(currentAction([tool("readMail"), text("You have two replies.")], label)).toBeUndefined();
		expect(currentAction([text("Let me look."), tool("readMail")], label)).toBe("Reading an email…");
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
	});

	function show(initial: Record<string, unknown>) {
		const props = $state(initial);
		app = mount(AgentProgress as never, { target: document.body, props } as never);
		flushSync();
		return props;
	}
	const lines = () => [...document.querySelectorAll<HTMLElement>("[data-slot=agent-progress]")];

	it("stays one line through a long run of calls, and repeating an action leaves the page untouched", async () => {
		const props = show({ idle: "Responding…" });
		const line = lines()[0];
		const parts: ActionPart[] = [tool("searchMail")];
		props.action = currentAction(parts, label);
		flushSync();
		expect(line.textContent!.trim()).toBe("Searching your email…");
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
		expect(line.textContent!.trim()).toBe("Reading an email…");
	});

	it("is a polite status, with the idle words when there is no action and the product's class", () => {
		show({ idle: "Responding…", action: "", class: "mb-2" });
		const [line] = lines();
		expect(line.getAttribute("role")).toBe("status");
		expect(line.textContent!.trim()).toBe("Responding…");
		expect(line.className).toContain("mb-2");
		expect(line.querySelector("[aria-hidden=true]")!.className).toContain("motion-safe:animate-pulse");
	});
});
