// The two-line text (Product Kit vj2m). jsdom has no layout, so these tests say how tall each text is;
// the cut itself, the even rows and the phone's 44 px were checked in a browser (the PR has the pictures).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ClampText } from "../lib/components/clamp-text/index.js";
import ClampTextFixture from "./ClampTextFixture.svelte";

const LONG = "A long description that needs more than two lines in its cell, so its end is hidden behind three dots.";
const OTHER = "Another long description, just as much too long for two lines, to have two of them in one table here.";
const SHORT = "One line.";

let app: Record<string, unknown> | undefined;
let resized: Array<(entries: unknown[]) => void> = [];
/** Texts longer than this are cut. */
let fits = 50;

beforeEach(() => {
	fits = 50;
	resized = [];
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(callback: (entries: unknown[]) => void) {
				resized.push(callback);
			}
			observe() {}
			unobserve() {}
			disconnect() {}
		}
	);
	vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(40);
	vi.spyOn(Element.prototype, "scrollHeight", "get").mockImplementation(function (this: Element) {
		return (this.textContent ?? "").length > fits ? 60 : 40;
	});
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

const show = (component: unknown, props: Record<string, unknown>) => {
	app = mount(component as never, { target: document.body, props } as never);
	flushSync();
};
const texts = () => [...document.querySelectorAll<HTMLElement>("[data-slot=clamp-text]")];
const panel = () => document.querySelector<HTMLElement>("[data-slot=clamp-text-content]");
const expanded = () => texts().map((e) => e.getAttribute("aria-expanded"));
const settle = async (ms = 0) => {
	await new Promise((r) => setTimeout(r, ms));
	await tick();
	flushSync();
};
const pointer = (type: string, pointerType: string) =>
	Object.assign(new MouseEvent(type), { pointerType }) as unknown as PointerEvent;

describe("ClampText", () => {
	it("is plain text while all of it shows", async () => {
		show(ClampText, { text: SHORT });
		const [text] = texts();
		expect(text.textContent!.trim()).toBe(SHORT);
		expect(text.hasAttribute("role")).toBe(false);
		expect(text.hasAttribute("tabindex")).toBe(false);
		text.dispatchEvent(pointer("pointerenter", "mouse"));
		text.click();
		await settle(350);
		expect(panel()).toBeNull();
	});

	it("shows the whole text by tap and hides it by a second tap", async () => {
		show(ClampText, { text: LONG });
		const [text] = texts();
		text.dispatchEvent(pointer("pointerenter", "touch"));
		await settle(350);
		expect(panel()).toBeNull();
		text.click();
		await settle();
		expect(panel()!.textContent!.trim()).toBe(LONG);
		expect(panel()!.contains(document.getElementById(text.getAttribute("aria-controls")!))).toBe(true);
		text.click();
		await settle();
		expect(expanded()).toEqual(["false"]);
	});

	it("shows it when the mouse rests there, not when it only passes", async () => {
		show(ClampText, { text: LONG });
		const [text] = texts();
		text.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle(50);
		text.dispatchEvent(pointer("pointerleave", "mouse"));
		await settle(400);
		expect(expanded()).toEqual(["false"]);
		text.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle(350);
		expect(expanded()).toEqual(["true"]);
		text.dispatchEvent(pointer("pointerleave", "mouse"));
		await settle(200);
		expect(expanded()).toEqual(["false"]);
	});

	it.each(["Enter", " "])("shows it by key %j and hides it by Escape", async (key) => {
		show(ClampText, { text: LONG });
		const [text] = texts();
		expect(text.tabIndex).toBe(0);
		text.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
		await settle();
		expect(expanded()).toEqual(["true"]);
		text.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
		await settle();
		expect(expanded()).toEqual(["false"]);
	});

	it("follows a new width and a new text", async () => {
		const props = $state({ text: LONG });
		show(ClampText, props);
		texts()[0].click();
		await settle();
		fits = 500;
		resized.forEach((callback) => callback([]));
		await settle();
		expect(texts()[0].hasAttribute("role")).toBe(false);
		expect(panel()).toBeNull();
		fits = 50;
		props.text = OTHER;
		await settle();
		expect(expanded()).toEqual(["false"]);
	});
});

describe("ClampText in a full table (Product Kit erjk)", () => {
	it("holds its column open with an invisible line of its text, and says the text once", () => {
		show(ClampText, { text: SHORT });
		const [text] = texts();
		expect(text.dataset.text).toBe(SHORT);
		expect(text.className).toContain("sm:after:content-[attr(data-text)]");
		expect(text.className).toContain("sm:after:max-w-56");
		expect(text.className).toContain("sm:after:invisible");
		expect(text.textContent!.trim()).toBe(SHORT);
	});
});

describe("ClampText and a web font", () => {
	it("measures again when a late font has loaded, and stops when it goes", async () => {
		const fonts = new EventTarget();
		const removed = vi.spyOn(fonts, "removeEventListener");
		Object.defineProperty(document, "fonts", { value: fonts, configurable: true });
		try {
			fits = 500;
			show(ClampText, { text: LONG });
			expect(texts()[0].hasAttribute("role")).toBe(false);
			fits = 50;
			fonts.dispatchEvent(new Event("loadingdone"));
			await settle();
			expect(texts()[0].getAttribute("role")).toBe("button");
			await unmount(app!);
			app = undefined;
			expect(removed).toHaveBeenCalledWith("loadingdone", expect.any(Function));
		} finally {
			Reflect.deleteProperty(document, "fonts");
		}
	});
});

describe("ClampText in a DataTable", () => {
	const rows = [
		{ name: "a", about: LONG },
		{ name: "b", about: OTHER },
		{ name: "c", about: SHORT },
	];

	it("shows one text at a time", async () => {
		show(ClampTextFixture, { rows });
		texts()[0].click();
		await settle();
		texts()[1].click();
		await settle();
		expect(expanded()).toEqual(["false", "true", null]);
	});

	it("lets a click open a row that opens, and still shows the text by hover and keyboard", async () => {
		const onrowclick = vi.fn();
		show(ClampTextFixture, { rows, onrowclick });
		const [text] = texts();
		text.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle(350);
		expect(expanded()[0]).toBe("true");
		text.click();
		await settle();
		expect(onrowclick).toHaveBeenCalledExactlyOnceWith(rows[0]);
		expect(expanded()[0]).toBe("false");
		text.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
		await settle();
		expect(expanded()[0]).toBe("true");
		expect(onrowclick).toHaveBeenCalledOnce();
	});

	it("shows the text on click in a column whose clicks do not open the row", async () => {
		const onrowclick = vi.fn();
		show(ClampTextFixture, { rows, onrowclick, interactive: true });
		texts()[0].click();
		await settle();
		expect(expanded()[0]).toBe("true");
		expect(onrowclick).not.toHaveBeenCalled();
	});
});
