// The terminal as a page uses it: bytes in and out, its size, every way of pasting, and the keys of the page.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Terminal, type TerminalSize } from "../lib/components/terminal/index.js";
import { browserParts } from "./terminal-dom.js";

type Api = { write(bytes: Uint8Array, options?: { old?: boolean }): void; reset(): void; focus(): void };

let app: Api | undefined;
let typed: Uint8Array[];
let sizes: TerminalSize[];
let drawn: number[];
let resized: () => void;
let screen: { width: number; height: number };

const encode = (text: string) => new TextEncoder().encode(text);
const sent = () => typed.map((bytes) => new TextDecoder().decode(bytes));
const field = () => document.querySelector<HTMLTextAreaElement>(".xterm-helper-textarea")!;
const dialog = () => document.querySelector('[role="dialog"]');
const button = (name: string, within: ParentNode = document) =>
	[...within.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") ?? b.textContent!.trim()) === name)!;
const settle = () => new Promise((resolve) => setTimeout(resolve, 20));

beforeEach(() => {
	browserParts();
	vi.stubGlobal("ResizeObserver", class {
		constructor(run: () => void) {
			resized = run;
		}
		observe() {}
		unobserve() {}
		disconnect() {}
	});
	typed = [];
	sizes = [];
	drawn = [];
	screen = { width: 814, height: 400 };
	// A cell of 10 by 20 pixels, in a box of `screen`.
	vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
		if (this.classList.contains("xterm-screen")) return { width: 800, height: document.querySelectorAll(".xterm-rows > div").length * 20, top: 0 } as DOMRect;
		return { ...screen, top: 0 } as DOMRect;
	});
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
	document.body.innerHTML = "";
});

async function open(props: Record<string, unknown> = {}) {
	app = mount(Terminal, {
		target: document.body,
		props: {
			label: "example-host",
			onType: (bytes: Uint8Array) => typed.push(bytes),
			onSize: (size: TerminalSize) => sizes.push(size),
			onDrawn: (count: number) => drawn.push(count),
			...props,
		},
	}) as Api;
	await vi.waitFor(() => expect(field()).toBeTruthy());
	flushSync();
	return app;
}
async function write(text: string, options?: { old?: boolean }) {
	app!.write(encode(text), options);
	await settle();
}
function key(init: KeyboardEventInit & { keyCode: number }, type = "keydown") {
	const event = new KeyboardEvent(type, { bubbles: true, cancelable: true, ...init });
	field().dispatchEvent(event);
	flushSync();
	return event;
}
function pasteEvent(text: string, type = "paste", target: Element = field()) {
	const event = new Event(type, { bubbles: true, cancelable: true });
	Object.assign(event, { [type === "drop" ? "dataTransfer" : "clipboardData"]: { getData: () => text } });
	target.dispatchEvent(event);
	flushSync();
	return event;
}
function input(inputType: string, data: string) {
	const event = new InputEvent("beforeinput", { inputType, data, bubbles: true, cancelable: true });
	field().dispatchEvent(event);
	flushSync();
	return event;
}

describe("Terminal: bytes", () => {
	it("draws what was written before it was loaded, in order, and counts bytes as they are drawn", async () => {
		app = mount(Terminal, { target: document.body, props: { label: "h", onType: () => {}, onDrawn: (n: number) => drawn.push(n) } }) as Api;
		app.write(encode("grü"));
		app.write(encode("ße"));
		await vi.waitFor(() => expect(drawn).toEqual([4, 3]));
	});

	it("sends typed keys as UTF-8", async () => {
		await open();
		key({ key: "a", keyCode: 65 });
		key({ key: "Tab", keyCode: 9 });
		key({ key: "c", keyCode: 67, ctrlKey: true });
		expect(sent()).toEqual(["a", "\t", "\x03"]);
		field().dispatchEvent(new InputEvent("input", { inputType: "insertText", data: "é" }));
		expect([...typed.at(-1)!]).toEqual([0xc3, 0xa9]);
	});

	it("answers a program once: not again for old output", async () => {
		await open();
		await write("\x1b[c\x1b[6n", { old: true });
		expect(sent()).toEqual([]);
		// Old and new in one go: each keeps its own rule.
		app!.write(encode("\x1b[H\x1b[c"), { old: true });
		app!.write(encode("\x1b[6n"));
		app!.write(encode("\x1b[c"), { old: true });
		await settle();
		expect(sent()).toEqual(["\x1b[1;1R"]);
	});

	it("starts empty after a reset, also when a sequence was cut in the middle", async () => {
		await open();
		app!.write(encode("abc\x1b[?1h\x1b[?2004h\x1b]0;half a tit"));
		app!.reset();
		await write("x\x1b[6n");
		expect(sent()).toEqual(["\x1b[1;2R"]);
		button("Arrow up").click();
		expect(sent().at(-1)).toBe("\x1b[A");
		// The reset is not something the product wrote.
		expect(drawn).toEqual([encode("abc\x1b[?1h\x1b[?2004h\x1b]0;half a tit").length, 5]);
	});

	it("does nothing after it is gone", async () => {
		const gone = await open();
		await unmount(app!);
		app = undefined;
		expect(() => gone.write(encode("x"))).not.toThrow();
	});
});

describe("Terminal: size", () => {
	it("tells the size that fits its box, and each change once", async () => {
		await open();
		expect(sizes).toEqual([{ cols: 80, rows: 20 }]);
		resized();
		expect(sizes).toHaveLength(1);
	});

	it("tells none while it is hidden, and never less than two", async () => {
		screen = { width: 0, height: 0 };
		await open();
		expect(sizes).toEqual([]);
		screen = { width: 15, height: 5 };
		resized();
		expect(sizes).toEqual([{ cols: 2, rows: 2 }]);
	});

	it("ends above the keyboard, and gets its height back", async () => {
		const view = Object.assign(new EventTarget(), { height: 800, offsetTop: 0, scale: 1 });
		vi.stubGlobal("visualViewport", view);
		vi.spyOn(document.documentElement, "clientHeight", "get").mockReturnValue(800);
		screen = { width: 390, height: 760 };
		await open();
		const root = document.querySelector<HTMLElement>('[data-slot="terminal"]')!;
		const at = (change: Partial<typeof view>) => {
			Object.assign(view, change);
			view.dispatchEvent(new Event("resize"));
			return root.style.maxHeight;
		};
		expect(at({ height: 740 })).toBe(""); // Only the browser's own bar.
		expect(at({ height: 450 })).toBe("450px");
		expect(at({ height: 400, offsetTop: 30 })).toBe("430px");
		expect(at({ height: 400, offsetTop: 0, scale: 2 })).toBe(""); // Zoomed in, no keyboard.
		expect(at({ height: 800, scale: 1 })).toBe("");
	});
});

describe("Terminal: pasting", () => {
	const dirty = "a\x1b[201~\x07b";

	it("takes control characters out in every way of pasting", async () => {
		await open();
		const readText = vi.fn(() => Promise.resolve(dirty));
		vi.stubGlobal("navigator", Object.assign(Object.create(navigator), { clipboard: { readText } }));
		expect(pasteEvent(dirty).defaultPrevented).toBe(true);
		pasteEvent(dirty, "paste", document.querySelector(".xterm")!);
		expect(pasteEvent(dirty, "drop").defaultPrevented).toBe(true);
		for (const kind of ["insertFromPaste", "insertFromDrop", "insertFromYank", "insertText"]) expect(input(kind, dirty).defaultPrevented).toBe(true);
		button("Paste").click();
		await settle();
		expect(sent()).toEqual(Array(8).fill("a[201~b"));
	});

	it("takes them out of composed text too", async () => {
		await open();
		field().dispatchEvent(new CompositionEvent("compositionstart"));
		field().value = dirty;
		field().dispatchEvent(new InputEvent("input", { inputType: "insertCompositionText", data: dirty, bubbles: true }));
		field().dispatchEvent(new CompositionEvent("compositionend"));
		await settle();
		expect(sent()).toEqual(["a[201~b"]);
	});

	it("takes no key from text that the browser inserts, also when it is only keys", async () => {
		await open();
		for (const keys of ["\x1b[A\x1bOM", "\x1b\r", "\x1b[201~"]) expect(input("insertText", keys).defaultPrevented).toBe(true);
		await tick();
		expect(sent()).toEqual(["[AOM", "[201~"]);
		expect(dialog()).not.toBeNull();
	});

	it("leaves normal typing alone", async () => {
		await open();
		expect(input("insertText", "hello").defaultPrevented).toBe(false);
		expect(input("insertText", "\n").defaultPrevented).toBe(false);
	});

	it("puts it between the marks when the program asked for them, without a question", async () => {
		await open();
		await write("\x1b[?2004h");
		pasteEvent("one\r\ntwo\x1b[201~");
		expect(sent()).toEqual(["\x1b[200~one\rtwo[201~\x1b[201~"]);
		expect(dialog()).toBeNull();
	});

	it("shows several lines and asks first when it did not", async () => {
		await open();
		pasteEvent("one\r\ntwo\x07");
		await tick();
		expect(sent()).toEqual([]);
		expect(dialog()!.textContent).toContain("Paste this text?");
		expect(dialog()!.querySelector("textarea")!.value).toBe("one\ntwo");
		button("Cancel", dialog()!).click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(sent()).toEqual([]);

		pasteEvent("one\n");
		await tick();
		button("Paste", dialog()!).click();
		await vi.waitFor(() => expect(sent()).toEqual(["one\r"]));
		await vi.waitFor(() => expect(document.activeElement).toBe(field()));
	});

	it("offers a field when the browser does not give the clipboard, and cleans what is put there", async () => {
		await open();
		vi.stubGlobal("navigator", Object.assign(Object.create(navigator), { clipboard: { readText: () => Promise.reject(new Error("no")) } }));
		button("Paste").click();
		await vi.waitFor(() => expect(dialog()?.textContent).toContain("Paste your text here"));
		expect(button("Paste", dialog()!).disabled).toBe(true);
		const area = dialog()!.querySelector("textarea")!;
		area.value = "ls\x1b[A";
		area.dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
		button("Paste", dialog()!).click();
		await vi.waitFor(() => expect(sent()).toEqual(["ls[A"]));
	});
});

describe("Terminal: keys", () => {
	it("has a row of keys that keep the focus where it is", async () => {
		await open();
		button("Esc").click();
		button("Tab").click();
		for (const name of ["Arrow left", "Arrow up", "Arrow down", "Arrow right"]) button(name).click();
		await write("\x1b[?1h");
		button("Arrow up").click();
		expect(sent()).toEqual(["\x1b", "\t", "\x1b[D", "\x1b[A", "\x1b[B", "\x1b[C", "\x1bOA"]);
		for (const each of document.querySelectorAll('[data-slot="terminal-keys"] button')) {
			const press = new MouseEvent("mousedown", { bubbles: true, cancelable: true });
			each.dispatchEvent(press);
			expect(press.defaultPrevented).toBe(true);
		}
	});

	it("holds Ctrl for the next key only, and not for a program's question", async () => {
		await open();
		button("Ctrl").click();
		flushSync();
		expect(button("Ctrl").getAttribute("aria-pressed")).toBe("true");
		await write("\x1b[c");
		key({ key: "c", keyCode: 67 });
		expect(button("Ctrl").getAttribute("aria-pressed")).toBe("false");
		key({ key: "c", keyCode: 67 });
		expect(sent()).toEqual(["\x1b[?1;2c", "\x03", "c"]);
	});

	it("is left with Ctrl+Shift+Enter, which it says, and nothing else", async () => {
		await open();
		field().focus();
		const hint = document.getElementById(field().getAttribute("aria-describedby")!)!;
		expect(hint.textContent).toContain("Ctrl+Shift+Enter leaves the terminal");
		key({ key: "Enter", keyCode: 13, ctrlKey: true });
		expect(document.activeElement).toBe(field());
		await write("\x1bc"); // Also after a program reset the terminal.
		expect(key({ key: "Enter", keyCode: 13, ctrlKey: true, shiftKey: true }).defaultPrevented).toBe(true);
		expect(document.activeElement).toBe(hint);
		expect(sent()).toEqual(["\r"]);
	});

	it("switches the screen reader mode, which the product can keep", async () => {
		await open();
		expect(field().getAttribute("aria-label")).toBe("Terminal: example-host");
		expect(document.querySelector(".xterm-accessibility")).toBeNull();
		button("Screen reader mode").click();
		flushSync();
		expect(document.querySelector(".xterm-accessibility")).not.toBeNull();
		expect(button("Screen reader mode").getAttribute("aria-pressed")).toBe("true");
	});
});
