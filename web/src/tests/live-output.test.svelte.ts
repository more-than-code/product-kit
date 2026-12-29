// The live output panel: how it reads, what it keeps, and what it shows of commands and log lines.
import { flushSync, mount, unmount, type ComponentProps } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { OutputGone, OutputReader, type OutputStep, type OutputUpdate } from "../lib/components/live-output/index.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import LiveOutputFixture from "./LiveOutputFixture.svelte";

let hidden = false;
let app: Record<string, unknown> | undefined;
let stop: (() => void) | undefined;

beforeEach(() => {
	hidden = false;
	vi.useFakeTimers({ now: Date.parse("2026-12-29T09:00:00Z") });
	vi.spyOn(document, "hidden", "get").mockImplementation(() => hidden);
	vi.spyOn(Math, "random").mockReturnValue(0.5); // no spread
});
afterEach(() => {
	stop?.();
	stop = undefined;
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

const pass = async (ms: number) => {
	await vi.advanceTimersByTimeAsync(ms);
	flushSync();
};
function visible(on: boolean) {
	hidden = !on;
	document.dispatchEvent(new Event("visibilitychange"));
}

const step = (n: number, more: Partial<OutputStep> = {}): OutputStep => ({ n, command: `command ${n}`, state: "done", exitCode: 0, output: "", ...more });
let answers = 0;
const update = (more: Partial<OutputUpdate> = {}): OutputUpdate => ({ next: `c${(answers += 1)}`, now: new Date().toISOString(), ended: false, ...more });

type Answer = Partial<OutputUpdate> | Error | "never";
/** A server that gives these answers in turn, and the last one again and again. */
function server(...script: Answer[]) {
	return vi.fn((_since: string | null, _signal: AbortSignal): Promise<OutputUpdate> => {
		const answer = script.length > 1 ? script.shift()! : script[0]!;
		if (answer === "never") return new Promise(() => {});
		return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(update(answer));
	});
}
const run = (read: ReturnType<typeof server>) => {
	const reader = new OutputReader({ read });
	stop = reader.start();
	return reader;
};

describe("OutputReader", () => {
	it("reads each second while a command runs, every three while none does, from where it was", async () => {
		const read = server({ steps: [step(1, { state: "running" })], next: "a" }, { steps: [step(1)], next: "b" }, {});
		run(read);
		await pass(0);
		expect(read.mock.calls.map(([since]) => since)).toEqual([null]);
		await pass(999);
		expect(read).toHaveBeenCalledTimes(1);
		await pass(1);
		expect(read.mock.calls[1]![0]).toBe("a");
		await pass(2_999);
		expect(read).toHaveBeenCalledTimes(2);
		await pass(1);
		expect(read.mock.calls[2]![0]).toBe("b");
	});

	it("reads a log each second until it ended, and then never again", async () => {
		const read = server({ lines: [{ n: 1, text: "a" }] }, { lines: [{ n: 2, text: "b" }], ended: true });
		const reader = run(read);
		await pass(1_000);
		expect([reader.ended, reader.lines.length]).toEqual([true, 2]);
		reader.refresh();
		visible(false);
		visible(true);
		await pass(600_000);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("never has two reads at once, and a refresh meanwhile reads once more right after", async () => {
		let answer!: (update: OutputUpdate) => void;
		const read = vi.fn(() => new Promise<OutputUpdate>((done) => (answer = done)));
		const reader = run(read);
		await pass(4_000);
		reader.refresh();
		reader.refresh();
		expect(read).toHaveBeenCalledTimes(1);
		answer(update());
		await pass(0);
		expect(read).toHaveBeenCalledTimes(2);
		answer(update());
		await pass(2_999);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("reads on at once while there is more, also when it ended, but not when the place stays the same", async () => {
		const read = server(
			{ steps: [step(1)], more: true, ended: true, next: "a" },
			{ steps: [step(2)], more: true, ended: true, next: "b" },
			{ steps: [step(3)], ended: true }
		);
		const reader = run(read);
		await pass(10);
		expect([reader.steps.length, reader.ended]).toEqual([3, true]);
		stop!();

		const stuck = server({ more: true, next: "same" });
		run(stuck);
		await pass(2_000);
		expect(stuck).toHaveBeenCalledTimes(2);
	});

	it("puts a changed step in the place of the old one, keeps the others, and starts again on reset", async () => {
		const read = server(
			{ steps: [step(2, { state: "running", output: "the password is hunter" }), step(1)] },
			{ steps: [step(2, { output: "the password is ***" })] },
			{ steps: [step(7)], reset: true }
		);
		const reader = run(read);
		await pass(0);
		const first = reader.steps[0];
		await pass(1_000);
		expect(reader.steps.map((s) => [s.n, s.output])).toEqual([[1, ""], [2, "the password is ***"]]);
		expect(reader.steps[0]).toBe(first);
		await pass(3_000);
		expect(reader.steps.map((s) => s.n)).toEqual([7]);
	});

	it("keeps the newest 4,000 lines, counts the others, and shows no line twice", async () => {
		const lines = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => ({ n: from + i, text: "x" }));
		const reader = run(server({ lines: lines(1, 3_000) }, { lines: lines(2_990, 5_000) }, {}));
		await pass(1_000);
		expect([reader.lines.length, reader.dropped, reader.lines[0]!.n, reader.lines.at(-1)!.n]).toEqual([4_000, 1_000, 1_001, 5_000]);
	});

	it("stops in a hidden tab, takes no answer to an old question, and reads at once when shown", async () => {
		const read = server("never", { steps: [step(1)] });
		run(read);
		visible(false);
		expect(read.mock.calls[0]![1].aborted).toBe(true);
		await pass(60_000);
		expect(read).toHaveBeenCalledTimes(1);
		visible(true);
		await pass(0);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("takes no answer that comes after it stopped", async () => {
		let answer!: (update: OutputUpdate) => void;
		const reader = run(vi.fn(() => new Promise<OutputUpdate>((done) => (answer = done))));
		stop!();
		answer(update({ steps: [step(1)] }));
		await pass(60_000);
		expect([reader.steps.length, reader.loaded]).toEqual([0, false]);
	});

	it("tries again after 1, 2, 5, 10 and then every 30 seconds, says so from the second failure, and keeps what it has", async () => {
		const down = new Error("down");
		const read = server({ steps: [step(1)] }, down, down, down, down, down, down, { steps: [step(2)] });
		const reader = run(read);
		await pass(3_000);
		expect([read.mock.calls.length, reader.lost]).toEqual([2, false]);
		for (const [i, wait] of [1_000, 2_000, 5_000, 10_000, 30_000, 30_000].entries()) {
			await pass(wait - 1);
			expect(read).toHaveBeenCalledTimes(i + 2);
			await pass(1);
			expect(read).toHaveBeenCalledTimes(i + 3);
			if (i < 5) expect([reader.lost, reader.steps.length]).toEqual([true, 1]);
		}
		expect([reader.lost, reader.steps.length]).toEqual([false, 2]);
	});

	it("says the connection is lost when no answer comes for 5 seconds, and gives a hanging read up", async () => {
		const read = server("never", {});
		const reader = run(read);
		await pass(4_999);
		expect(reader.lost).toBe(false);
		await pass(1);
		expect(reader.lost).toBe(true);
		await pass(25_000);
		expect(read.mock.calls[0]![1].aborted).toBe(true);
		await pass(1_000);
		expect([read.mock.calls.length, reader.lost]).toEqual([2, false]);
	});

	it("gives a hanging read up and reads at once when the person tries again", async () => {
		const read = server("never", { steps: [step(1)] });
		const reader = run(read);
		await pass(6_000);
		reader.refresh();
		await pass(0);
		expect([read.mock.calls.length, read.mock.calls[0]![1].aborted, reader.lost, reader.steps.length]).toEqual([2, true, false, 1]);
	});

	it("stops for good when the output is gone", async () => {
		const read = server({ steps: [step(1)] }, new OutputGone());
		const reader = run(read);
		await pass(3_000);
		reader.refresh();
		await pass(600_000);
		expect([reader.gone, reader.lost, reader.steps.length, read.mock.calls.length]).toEqual([true, false, 1, 2]);
	});
});

const slot = (name: string, root: ParentNode = document) => root.querySelector<HTMLElement>(`[data-slot=${name}]`);
const slots = (name: string, root: ParentNode = document) => [...root.querySelectorAll<HTMLElement>(`[data-slot=${name}]`)];
const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent!.trim() === text);
const text = (el: Element | null | undefined) => el?.textContent!.replace(/\s+/g, " ").trim();

function show(read: ReturnType<typeof server>, props: Partial<ComponentProps<typeof LiveOutputFixture>> = {}) {
	const reader = new OutputReader({ read });
	app = mount(LiveOutputFixture, { target: document.body, props: { reader, ...props } });
	flushSync();
	return reader;
}
/** Gives the scroller a size, which jsdom does not work out. */
function sized(height: number) {
	const box = slot("live-output-scroller")!;
	const size = { height };
	Object.defineProperty(box, "scrollHeight", { configurable: true, get: () => size.height });
	Object.defineProperty(box, "clientHeight", { configurable: true, get: () => 400 });
	const scroll = (top: number) => {
		box.scrollTop = top;
		box.dispatchEvent(new Event("scroll"));
		flushSync();
	};
	return { box, size, scroll };
}

describe("LiveOutput", () => {
	it("names itself, and shows the product's status and controls", () => {
		show(server("never"));
		expect(document.getElementById(slot("live-output")!.getAttribute("aria-labelledby")!)!.textContent).toBe("example-host");
		expect(text(slot("live-output-header"))).toBe("example-host Open End now");
		expect(text(slot("live-output-scroller"))).toBe("Loading…");
	});

	it("reads while it is shown, and stops when it is taken away", async () => {
		const read = server({});
		show(read);
		await pass(3_000);
		expect(read).toHaveBeenCalledTimes(2);
		unmount(app!);
		app = undefined;
		await pass(60_000);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("follows the newest output until the person scrolls up, and offers the way back", async () => {
		show(server({ steps: [step(1, { state: "running" })] }));
		await pass(0);
		const { box, size, scroll } = sized(1_000);
		await pass(1_000);
		expect(box.scrollTop).toBe(1_000);
		scroll(600);
		scroll(200);
		expect(button("Go to the end")).toBeDefined();
		size.height = 2_000;
		await pass(1_000);
		expect(box.scrollTop).toBe(200);
		button("New output below")!.click();
		flushSync();
		expect([box.scrollTop, document.activeElement === box, button("New output below")]).toEqual([2_000, true, undefined]);
	});

	it("stays with a command the person opens at the end, while more comes", async () => {
		const long = Array.from({ length: 30 }, () => "x").join("\n");
		show(server({ steps: [step(1, { output: long }), step(2, { state: "running" })] }));
		await pass(0);
		const { box, size, scroll } = sized(1_000);
		scroll(600);
		size.height = 1_600;
		button("Show all 30 lines")!.click();
		await pass(1_000);
		expect(box.scrollTop).toBe(600);
		expect(button("New output below")).toBeDefined();
	});

	it("says when the connection is lost, up to when it shows, and lets the person try again", async () => {
		const down = new Error("down");
		const read = server({ steps: [step(1)] }, down, down, {});
		show(read);
		await pass(4_000);
		expect(text(slot("live-output-notice"))).toMatch(/^Connection lost\. This is the output up to \d+:00:00.*Trying again\. Try again$/);
		expect(slots("output-step")).toHaveLength(1);
		button("Try again")!.click();
		await pass(0);
		expect(slot("live-output-notice")).toBeNull();
		expect(text(document.querySelector("[role=status]"))).toBe("Connected again.");
	});

	it("tells a screen reader each command's end, once, and nothing that was over before", async () => {
		show(server({ steps: [step(1), step(2, { state: "running" })] }, { steps: [step(2, { state: "failed", exitCode: 1 })] }, {}));
		await pass(0);
		expect(text(document.querySelector("[role=status]"))).toBe("");
		await pass(1_000);
		expect(text(document.querySelector("[role=status]"))).toBe("Command 2: Failed");
		expect(slot("live-output-scroller")!.getAttribute("aria-live")).toBe("off");
	});

	it("speaks the product's language", async () => {
		setKitTable(zhCN);
		try {
			const long = Array.from({ length: 13 }, () => "1").join("\n");
			show(server({ steps: [step(1, { command: "", output: { head: long, tail: "1", leftOut: 0 } }), step(2, { command: "", errorOutput: { head: long, tail: "1" } })], ended: true }));
			await pass(0);
			expect(text(slot("live-output-scroller"))!.match(/[A-Za-z]{2,}/g)).toBeNull();
			expect(button("显示保留的全部 14 行")).toBeDefined();
		} finally {
			setKitTable(en);
		}
	});

	it("says that it ended, or that it can't be seen any more", async () => {
		show(server({ ended: true }));
		await pass(0);
		expect(text(slot("live-output-scroller"))).toBe("No output. Ended. No more output will come.");
		unmount(app!);
		show(server(new OutputGone()));
		await pass(0);
		expect(text(slot("live-output-notice"))).toContain("You can’t see this output any more.");
	});
});

describe("CommandOutput", () => {
	const show1 = async (more: Partial<OutputStep>, ended = false) => {
		show(server({ steps: [step(1, more)], ended }));
		await pass(0);
		return slot("output-step")!;
	};
	const lines = (n: number) => Array.from({ length: n }, (_, i) => `line ${i + 1}`).join("\n");

	it.each([
		[{ state: "done", startedAt: "2026-12-29T08:59:00Z", endedAt: "2026-12-29T08:59:00.600Z" }, "Done · 0.6s"],
		[{ state: "failed", exitCode: 3, startedAt: "2026-12-29T08:50:00Z", endedAt: "2026-12-29T08:51:05Z" }, "Failed · exit code 3 · 1m 05s"],
		[{ state: "stopped", exitCode: null }, "Stopped"],
		[{ state: "unknown", exitCode: null }, "Unknown"],
		[{ state: "exploded" as "done", exitCode: null }, "Unknown"],
		[{ state: "running", exitCode: null, startedAt: "2026-12-29T08:59:52Z" }, "Running · 8s"],
	] satisfies [Partial<OutputStep>, string][])("%o reads %s", async (more, words) => {
		expect(text(slot("output-state", await show1(more)))).toBe(words);
	});

	it("gives each state an icon of its own", async () => {
		const states = ["running", "done", "failed", "stopped", "unknown"] as const;
		show(server({ steps: states.map((state, i) => step(i, { state })) }));
		await pass(0);
		expect(new Set(slots("output-state").map((el) => el.querySelector("svg")!.innerHTML)).size).toBe(5);
	});

	it("counts a running time by the server's clock, and stops counting when the connection is lost", async () => {
		const ahead = { steps: [step(1, { state: "running", startedAt: "2026-12-29T10:00:00Z" })], now: "2026-12-29T10:00:05Z" };
		show(server(ahead, "never"));
		await pass(0);
		expect(text(slot("output-state"))).toBe("Running · 5s");
		await pass(3_000);
		expect(text(slot("output-state"))).toBe("Running · 8s");
		await pass(10_000);
		expect(text(slot("output-state"))).toBe("Running · 5s");
	});

	it("does not call a command running once the whole run ended", async () => {
		expect((await show1({ state: "running" }, true)).dataset.state).toBe("unknown");
	});

	it("shows a finished command's last 12 lines, and all of them on request", async () => {
		const el = await show1({ output: `${lines(30)}\n` });
		expect(el.querySelector("pre")!.textContent!.split("\n")).toEqual(lines(30).split("\n").slice(-12));
		button("Show all 30 lines")!.click();
		flushSync();
		expect(el.querySelector("pre")!.textContent).toBe(lines(30));
		expect(button("Show only the last 12 lines")!.getAttribute("aria-expanded")).toBe("true");
	});

	it("shows all of a running command; when it ends it folds, but not while the person reads further up", async () => {
		const running = { steps: [step(1, { state: "running", output: lines(30) })] };
		const done = { steps: [step(1, { output: lines(30) })] };
		for (const [up, count] of [[false, 12], [true, 30]] as const) {
			show(server(running, done, {}));
			await pass(0);
			const { scroll } = sized(1_000);
			scroll(600);
			if (up) scroll(100);
			expect(document.querySelector("pre")!.textContent!.split("\n")).toHaveLength(30);
			await pass(1_000);
			expect(document.querySelector("pre")!.textContent!.split("\n")).toHaveLength(count);
			unmount(app!);
			app = undefined;
			document.body.innerHTML = "";
		}
	});

	it("takes an output that is null or left out as empty", async () => {
		const el = await show1({ output: null, errorOutput: null });
		expect(el.querySelectorAll("pre")).toHaveLength(0);
		unmount(app!);
		expect((await show1({ output: undefined })).querySelectorAll("pre")).toHaveLength(0);
	});

	it("says where a part was left out and how much", async () => {
		const el = await show1({ output: { head: "first\n", tail: "[0mlast\n", leftOut: 421_888 } });
		expect([...el.querySelectorAll("pre")].map((pre) => pre.textContent)).toEqual(["first", "last"]);
		expect(text(slot("output-gap", el))).toBe("412 kB left out here");
		unmount(app!);
		const other = await show1({ output: { head: "a", tail: "b" } });
		expect(text(slot("output-gap", other))).toBe("Part of the output was left out here");
		unmount(app!);
		expect((await show1({ output: { head: "a", tail: "b", leftOut: 0 } })).querySelector("pre")!.textContent).toBe("ab");
	});

	it("sets the prompt apart from the command", async () => {
		expect((await show1({ command: "uptime" })).querySelector("code")!.textContent).toBe("$ uptime");
	});

	it("shows the error output apart, under its name", async () => {
		const el = await show1({ output: "out", errorOutput: "err" });
		expect(text(el)).toContain("Error output");
		expect([...el.querySelectorAll("pre")].map((pre) => pre.textContent)).toEqual(["out", "err"]);
	});

	it("keeps markup and links as text", async () => {
		const hostile = `<img src=x onerror=alert(1)><script>alert(1)</script> https://example.com`;
		const el = await show1({ command: hostile, output: hostile, errorOutput: hostile });
		expect(el.querySelectorAll("img, script, a")).toHaveLength(0);
		expect(el.querySelector("pre")!.textContent).toBe(hostile);
	});

	it("copies the command and all of its output, as shown", async () => {
		const writeText = vi.fn(() => Promise.resolve());
		vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
		const el = await show1({ command: "ls\u202E", output: { head: lines(20), tail: "\u001B[1mend", leftOut: 1024 }, errorOutput: "bad" });
		el.querySelector<HTMLButtonElement>("button[aria-label='Copy command and output']")!.click();
		await pass(0);
		expect(writeText).toHaveBeenCalledWith(`ls⟨U+202E⟩\n${lines(20)}\n[1 kB left out here]\nend\n\nError output:\nbad`);
	});

	it("draws again only the step that changed", async () => {
		const many = Array.from({ length: 300 }, (_, i) => step(i + 1, { output: lines(200) }));
		show(server({ steps: many }, { steps: [step(300, { state: "failed", output: "new" })] }));
		await pass(0);
		const before = slots("output-step").map((el) => el.querySelector("pre"));
		await pass(3_000);
		const after = slots("output-step").map((el) => el.querySelector("pre"));
		expect(after).toHaveLength(300);
		expect(after.slice(0, 299).every((el, i) => el === before[i])).toBe(true);
		expect(after[299]!.textContent).toBe("new");
	});
});

describe("LineOutput", () => {
	const lines = [
		{ n: 1, text: "ready", source: "runner", level: "info" as const },
		{ n: 2, text: "\u001B[33mslow", level: "warn" as const },
		{ n: 3, text: "<b>down</b>", level: "error" as const },
	];

	it("shows each line with its source, and its level as a word when it warns", async () => {
		show(server({ lines }), { body: "lines" });
		await pass(0);
		expect(slots("output-line").map((el) => el.textContent)).toEqual(["runner ready", "Warning slow", "Error <b>down</b>"]);
	});

	it("leaves out what the product's filter leaves out, and says when that is everything", async () => {
		show(server({ lines }), { body: "lines", show: (line) => line.level === "error" });
		await pass(0);
		expect(slots("output-line")).toHaveLength(1);
		unmount(app!);
		show(server({ lines }), { body: "lines", show: () => false });
		await pass(0);
		expect(text(slot("live-output-scroller"))).toBe("No lines match.");
	});

	it("says how many older lines are gone", async () => {
		show(server({ lines: Array.from({ length: 5_234 }, (_, i) => ({ n: i, text: "x" })) }), { body: "lines" });
		await pass(0);
		expect(text(slot("live-output-scroller"))).toContain("1,234 older lines are no longer shown.");
		expect(slots("output-line")).toHaveLength(4_000);
	});
});
