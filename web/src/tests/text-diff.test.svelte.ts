// The line diff and its view (Product Kit hjkd, part 1 of svqn).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { diffChanged, diffHunks, lineDiff, lineEndingsDiffer, TextDiff, type DiffLine } from "../lib/components/text-diff/index.js";
import { visibleParts } from "../lib/components/text-diff/text-diff.js";

const ops = (lines: DiffLine[]) => lines.map((l) => ({ same: " ", add: "+", remove: "-" })[l.op] + l.text);
const side = (lines: DiffLine[], other: "add" | "remove") => lines.filter((l) => l.op !== other).map((l) => l.text).join("\n");
const numbered = (n: number) => Array.from({ length: n }, (_, i) => `line ${i + 1}`);
const swap = (lines: string[], at: number, text: string) => lines.map((l, i) => (i === at ? text : l));

describe("lineDiff", () => {
	it("keeps the lines around a change, and puts the removed line before the added one", () => {
		expect(ops(lineDiff("a\nb\nc", "a\nx\nc"))).toEqual([" a", "-b", "+x", " c"]);
		expect(ops(lineDiff("a\nc", "a\nb\nc"))).toEqual([" a", "+b", " c"]);
		expect(ops(lineDiff("a\nb\nc", "a\nc"))).toEqual([" a", "-b", " c"]);
	});

	it("takes an empty side as no lines, and shows a last line break that came or went", () => {
		expect(lineDiff("", "")).toEqual([]);
		expect(ops(lineDiff("", "a\nb"))).toEqual(["+a", "+b"]);
		expect(ops(lineDiff("a", ""))).toEqual(["-a"]);
		expect(ops(lineDiff("a", "a\n"))).toEqual([" a", "+"]);
	});

	it("gives both texts back, with and without word marks, for many random edits", () => {
		let seed = 7;
		const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
		const line = () => Array.from({ length: random(4) }, () => ["one", "two", " three", "four  ", "\t"][random(5)]).join(" ");
		for (let round = 0; round < 400; round++) {
			const old = Array.from({ length: random(12) }, line);
			const now = old.flatMap((l) => [[l], [l], [l], [], [line()], [l, line()]][random(6)]);
			for (const words of [false, true]) {
				const lines = lineDiff(old.join("\n"), now.join("\n"), { words });
				expect(side(lines, "add")).toBe(old.join("\n"));
				expect(side(lines, "remove")).toBe(now.join("\n"));
				for (const l of lines) if (l.words) expect(l.words.map((w) => w.text).join("")).toBe(l.text);
			}
		}
	});

	it("leaves line endings out, and says when they differ", () => {
		expect(diffChanged(lineDiff("a\r\nb", "a\nb"))).toBe(false);
		expect(lineEndingsDiffer("a\r\nb", "a\nb")).toBe(true);
		expect(lineEndingsDiffer("a\r\nb\nc", "a\r\nb\r\nc")).toBe(true);
		expect(lineEndingsDiffer("a\r\nb", "x\nb")).toBe(true);
		expect(lineEndingsDiffer("a\nb", "a\nc")).toBe(false);
		expect(lineEndingsDiffer("", "a\r\n")).toBe(false);
		expect(lineEndingsDiffer("a\r\nb\n", "x\r\nb\r\n")).toBe(true);
		expect(lineEndingsDiffer("a", "a\nb")).toBe(false);
	});

	it("marks the changed words of a line, and nothing in a line that changed as a whole", () => {
		const [old, now, gone] = lineDiff("I led a team of four.\nkeep", "I led a team of six.\nkeep", { words: true });
		expect(old.words).toEqual([{ text: "I led a team of ", changed: false }, { text: "four.", changed: true }]);
		expect(now.words).toEqual([{ text: "I led a team of ", changed: false }, { text: "six.", changed: true }]);
		expect(gone).toEqual({ op: "same", text: "keep" });
		expect(lineDiff("red hat on", "blue hat on", { words: true })[0].words).toEqual([{ text: "red", changed: true }, { text: " hat on", changed: false }]);
		expect(lineDiff("red", "blue", { words: true })).toEqual([{ op: "remove", text: "red" }, { op: "add", text: "blue" }]);
		expect(lineDiff("a b", "a c")[0].words).toBeUndefined();
	});

	it("stays quick at 256 KB a side: two far apart edits, all rewritten, and only line breaks", () => {
		const long = Array.from({ length: 5000 }, (_, i) => `${i} ${"word ".repeat(9)}`);
		const edited = swap(swap(long, 3, "new"), 4990, "new");
		const start = performance.now();
		expect(lineDiff(long.join("\n"), edited.join("\n"), { words: true }).filter((l) => l.op !== "same")).toHaveLength(4);
		const rewritten = lineDiff(long.join("\n"), long.map((l) => `${l}!`).join("\n"), { words: true });
		expect(rewritten.map((l) => l.op).lastIndexOf("remove")).toBe(4999);
		expect(lineDiff("\n".repeat(256 * 1024), "x\n".repeat(128 * 1024))).toHaveLength(384 * 1024 + 1);
		expect(performance.now() - start).toBeLessThan(3000);
	});
});

describe("visibleParts", () => {
	const shown = (text: string) => visibleParts(text).map((p) => (p.codes ? `[${p.text}]` : p.text)).join("");
	it("shows what hides or reorders text as codes", () => {
		expect(shown("a\u200bb")).toBe("a[U+200B]b");
		expect(shown("x\u{e0061}\u{e007f}")).toBe("x[U+E0061 U+E007F]");
		expect(shown(`${String.fromCodePoint(0x202e)}abc`)).toBe("[U+202E]abc");
		expect(shown("\ufeffa\u00adb\u3164c\u2028d\re\0")).toBe("[U+FEFF]a[U+00AD]b[U+3164]c[U+2028]d[U+000D]e[U+0000]");
		expect(shown("a\ufe0f\u200d 1\ufe0f \u{1f600}\ufe0f\ufe0f\u{e0101}")).toBe("a[U+FE0F U+200D] 1[U+FE0F] \u{1f600}\ufe0f[U+FE0F U+E0101]");
	});
	it("leaves plain text, tabs, other scripts and emoji alone", () => {
		for (const text of ["", "a\tb  c\nd", "é 中文，日本語 עברית", "\u2764\ufe0f 1\ufe0f\u20e3 \u{1f469}\u{1f3fd}\u200d\u{1f4bb} \u{1f3f3}\ufe0f\u200d\u{1f308} \u{1f1f3}\u{1f1ff}"]) expect(shown(text)).toBe(text);
	});
});

describe("diffHunks", () => {
	it("folds what is further than the context, and never a single line", () => {
		const old = numbered(20);
		const items = diffHunks(lineDiff(old.join("\n"), swap(old, 9, "x").join("\n")), 2);
		expect(items.map((i) => (i.op === "fold" ? i.lines.length : i.text))).toEqual([7, "line 8", "line 9", "line 10", "x", "line 11", "line 12", 8]);
		const near = diffHunks(lineDiff(old.slice(0, 5).join("\n"), swap(old.slice(0, 5), 4, "x").join("\n")), 3);
		expect(near.every((i) => i.op !== "fold")).toBe(true);
	});
});

describe("TextDiff", () => {
	beforeAll(() => {
		window.ResizeObserver ??= class {
			observe() {}
			unobserve() {}
			disconnect() {}
		};
	});
	let app: Record<string, unknown> | undefined;
	afterEach(async () => {
		if (app) await unmount(app);
		app = undefined;
		document.body.innerHTML = "";
	});
	const show = (props: { before: string; after: string; words?: boolean }) => {
		const state = $state({ label: "SKILL.md", ...props });
		app = mount(TextDiff, { target: document.body, props: state });
		flushSync();
		return state;
	};
	const rows = (op = "") => [...document.querySelectorAll<HTMLElement>(op ? `[data-op=${op}]` : "[data-op]")];
	const buttons = () => [...document.querySelectorAll("button")];
	const press = async (button: HTMLElement) => {
		button.click();
		await tick();
		flushSync();
	};

	it("says added and removed with a sign and in words, and names what it compares", () => {
		show({ before: "a\nb", after: "a\nc" });
		expect(document.querySelector('[role=group][aria-label="SKILL.md"]')).not.toBeNull();
		expect(rows("remove").map((r) => r.textContent)).toEqual(["− Removed: b"]);
		expect(rows("add").map((r) => r.textContent)).toEqual(["+ Added: c"]);
		expect(rows("add")[0].querySelector("[aria-hidden=true]")!.textContent).toBe("+");
	});

	it("shows markup as text, and sets no inline style", () => {
		const evil = '<img src=x onerror="alert(1)"> **bold** <script>1</' + "script>";
		show({ before: "x", after: evil, words: true });
		expect(document.querySelector("img, script, strong")).toBeNull();
		expect(rows("add")[0].textContent).toContain(evil);
		expect(document.querySelector("[style]")).toBeNull();
	});

	it("shows hidden characters as codes, with and without word marks", () => {
		const props = show({ before: "run it", after: "run \u{e0072}\u{e006d} it" });
		const codes = () => [...document.querySelectorAll("[data-hidden]")].map((e) => e.textContent);
		expect(codes()).toEqual(["U+E0072 U+E006D"]);
		props.words = true;
		flushSync();
		expect(codes()).toEqual(["U+E0072 U+E006D"]);
	});

	it("is a Tab stop only while its box scrolls", () => {
		const box = () => document.querySelector<HTMLElement>("[data-slot=text-diff]")!;
		const height = vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockReturnValue(500);
		const props = show({ before: "a", after: "b" });
		expect(box().tabIndex).toBe(-1);
		const style = document.head.appendChild(document.createElement("style"));
		style.textContent = "[data-slot=text-diff] { overflow-y: auto }";
		props.after = "c";
		flushSync();
		expect(box().tabIndex).toBe(0);
		height.mockReturnValue(0);
		props.after = "d";
		flushSync();
		expect(box().tabIndex).toBe(-1);
		style.remove();
		height.mockRestore();
	});

	it("opens and closes a fold in place, and starts folded for a new text", async () => {
		const old = numbered(12);
		const props = show({ before: old.join("\n"), after: swap(old, 11, "x").join("\n") });
		const fold = buttons()[0];
		expect(fold.textContent!.trim()).toBe("8 unchanged lines");
		expect(rows("same")).toHaveLength(3);
		await press(fold);
		expect(fold.isConnected).toBe(true);
		expect(fold.getAttribute("aria-expanded")).toBe("true");
		expect(rows("same")).toHaveLength(11);
		await press(fold);
		expect(rows("same")).toHaveLength(3);
		await press(fold);
		props.after = swap(old, 11, "y").join("\n");
		flushSync();
		expect(rows("same")).toHaveLength(3);
	});

	it("marks changed words only when asked", () => {
		const props = show({ before: "a team of four", after: "a team of six", words: true });
		expect([...document.querySelectorAll("[data-changed]")].map((e) => e.textContent)).toEqual(["four", "six"]);
		props.words = false;
		flushSync();
		expect(document.querySelector("[data-changed]")).toBeNull();
	});

	it("says when nothing changed, and does not say so when the line endings did", () => {
		const props = show({ before: "a\nb", after: "a\nb" });
		expect(document.body.textContent!.trim()).toBe("No changes.");
		props.after = "a\r\nb";
		flushSync();
		expect(document.body.textContent!.trim()).toBe("The two versions end their lines differently.");
	});

	it("draws 2,000 rows at a time and keeps the focus after the last of them", async () => {
		show({ before: "", after: numbered(4500).join("\n") });
		expect(rows()).toHaveLength(2000);
		await press(buttons()[0]);
		expect(rows()).toHaveLength(4000);
		await press(buttons()[0]);
		expect(rows()).toHaveLength(4500);
		expect(buttons()).toHaveLength(0);
		expect(document.activeElement).toBe(document.querySelector("[data-slot=text-diff]"));
	});
});
