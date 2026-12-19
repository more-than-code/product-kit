// Record header (Product Kit rivn): RecordHeader rows and RecordLabel's three forms.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import RecordHeaderFixture from "./RecordHeaderFixture.svelte";

beforeAll(() => {
	window.matchMedia ??= ((media: string) => ({
		matches: false,
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends HTMLElement = HTMLElement>(s: string) => document.querySelector<T>(s);
const slot = (name: string) => q(`[data-slot=${name}]`);

describe("RecordHeader", () => {
	it("renders the five rows in order, with breadcrumbs first", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const header = slot("record-header")!;
		expect(header.tagName).toBe("HEADER");
		expect(header.className).toContain("@container/record-header");
		const order = [...header.children].map((c) => c.getAttribute("data-slot") ?? c.getAttribute("data-testid"));
		expect(order).toEqual([
			"crumbs",
			"record-header-title",
			"record-header-context",
			"record-header-labels",
			"record-header-details",
			"record-header-toolbar",
		]);
	});

	it("leaves out every row that gets nothing, toolbar and its rules included", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: { full: false } });
		const header = slot("record-header")!;
		expect([...header.children].map((c) => c.getAttribute("data-slot"))).toEqual(["record-header-title"]);
		expect(header.querySelector("ul")).toBeNull();
		expect(header.querySelector(".border-y")).toBeNull();
	});

	it("is an h1 by default and an h2 with level 2, carrying headingId", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		expect(slot("record-header-title")!.tagName).toBe("H1");
		unmount(app);
		app = mount(RecordHeaderFixture, { target: document.body, props: { level: 2, headingId: "defect-title" } });
		const h = slot("record-header-title")!;
		expect(h.tagName).toBe("H2");
		expect(h.id).toBe("defect-title");
		expect(h.textContent?.trim()).toBe("Senior Platform Engineer CV");
	});

	it("writes the id, a middle dot only between two parts, and the product's context", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const line = slot("record-header-context")!;
		expect(line.textContent?.replace(/\s+/g, " ").trim()).toBe("CV 305 · for Acme · Platform Engineer");
		expect(line.querySelector("a")?.getAttribute("href")).toBe("/postings/1");
	});

	it("names the labels list in the product's words and holds no English of its own", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const list = slot("record-header-labels")!;
		expect(list.tagName).toBe("UL");
		expect(list.getAttribute("aria-label")).toBe("About this CV");
		expect([...list.children].every((c) => c.tagName === "LI")).toBe(true);
		unmount(app);
		app = mount(RecordHeaderFixture, { target: document.body, props: { full: false, onlyActions: true } });
		expect(slot("record-header")!.textContent?.replace(/\s+/g, " ").trim()).toBe("Login button does nothing Verify");
	});

	it("puts controls left and actions right, and makes toolbar controls 44 px below 768 px", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const bar = slot("record-header-toolbar")!;
		expect(bar.className).toContain("justify-between");
		expect(bar.className).toContain("max-md:");
		expect(bar.className).toContain("min-h-11");
		expect([...bar.children].map((c) => c.getAttribute("data-slot"))).toEqual(["record-header-controls", "record-header-actions"]);
		expect(bar.querySelector("[data-testid=view]")?.closest("[data-slot=record-header-controls]")).not.toBeNull();
		expect(bar.querySelector("[data-testid=edit]")?.closest("[data-slot=record-header-actions]")).not.toBeNull();
		expect(bar.getAttribute("role")).toBeNull();
	});

	it("uses no viewport layout classes, only the touch height", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		for (const el of slot("record-header")!.querySelectorAll<HTMLElement>("[data-slot^=record-header]")) {
			const own = el.className.split(/\s+/).filter((c) => /^(sm|md|lg|xl|2xl|max-sm|max-lg):/.test(c));
			expect(own, el.getAttribute("data-slot") ?? "").toEqual([]);
		}
	});
});

describe("RecordLabel", () => {
	it("is a plain badge, a link badge or a popover button", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const [score, pages, template] = [...document.querySelectorAll<HTMLElement>("[data-slot=record-label]")];
		expect(pages.querySelector("a, button:not([data-testid])")).toBeNull();
		expect(pages.querySelector("[data-slot=badge]")?.textContent?.trim()).toBe("2 pages");
		expect(pages.querySelector("[data-testid=shorten]")).not.toBeNull();

		const link = template.querySelector("a")!;
		expect(link.getAttribute("href")).toBe("/templates/classic");
		expect(link.querySelector("[data-slot=badge]")?.getAttribute("title")).toBe("Open the template");
		expect(link.className).toContain("max-md:min-h-11");

		const button = score.querySelector("button")!;
		expect(button.getAttribute("aria-label")).toBe("Review: 82 out of 100");
		expect(button.getAttribute("aria-expanded")).toBe("false");
		expect(button.className).toContain("max-md:min-h-11");
		expect(score.querySelector("[data-slot=badge]")?.getAttribute("data-tone")).toBe("success");
	});

	// jsdom opens bits-ui's popover from a click (aria-expanded) but never mounts its content, so
	// the open popover and Escape returning focus are checked in a browser (PR screenshots).
	it("toggles its popover from the button with click, Enter and Space", () => {
		app = mount(RecordHeaderFixture, { target: document.body, props: {} });
		const button = q<HTMLButtonElement>("[data-slot=record-label] button")!;
		expect(button.getAttribute("aria-haspopup")).toBe("dialog");
		button.click();
		flushSync();
		expect(button.getAttribute("aria-expanded")).toBe("true");
		button.click();
		flushSync();
		expect(button.getAttribute("aria-expanded")).toBe("false");
		for (const key of ["Enter", " "]) {
			button.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
			flushSync();
			expect(button.getAttribute("aria-expanded"), key).toBe("true");
			button.click();
			flushSync();
		}
	});
});
