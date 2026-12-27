import { readFileSync } from "node:fs";
import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import DocsNav from "../lib/DocsNav.svelte";
import DocsNavOtherSections from "./DocsNavOtherSections.svelte";
import { docsNavScript, markSection } from "../lib/docs-nav.js";

// jsdom has no layout. This page is 2000 px long in an 800 px window, so it scrolls 1200 px at most: "last"
// and "end" can never reach the top.
const TOPS: Record<string, number> = { start: 200, safety: 900, last: 1500, end: 1800 };
let app: Record<string, unknown> | undefined;
let stop: (() => void) | undefined;
/** What scrolls: the page, or `body` on a site that clips both. */
let scroller: HTMLElement;

const nav = () => document.querySelector("[data-site-docs-nav]")!;
const marked = () => [...document.querySelectorAll<HTMLAnchorElement>(".sections [aria-current]")].map((link) => link.hash);
const frame = () => new Promise((done) => requestAnimationFrame(done));

function scrollTo(y: number) {
	scroller.scrollTop = y;
	(scroller === document.body ? scroller : document).dispatchEvent(new Event("scroll"));
	return frame();
}
async function press(id: string, y: number) {
	history.replaceState(null, "", `#${id}`);
	window.dispatchEvent(new Event("hashchange"));
	await scrollTo(y);
}

beforeEach(() => {
	history.replaceState(null, "", "/");
	scroller = document.documentElement;
	vi.stubGlobal("innerHeight", 800);
	for (const element of [document.documentElement, document.body]) {
		element.scrollTop = 0;
		vi.spyOn(element, "scrollHeight", "get").mockReturnValue(2000);
	}
	vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
		return { top: (TOPS[this.id] ?? 0) - scroller.scrollTop } as DOMRect;
	});
	app = mount(DocsNav, {
		target: document.body,
		props: {
			sections: Object.keys(TOPS).map((id) => ({ id, label: id })),
			pages: [{ href: "/docs", label: "Docs" }],
			path: "/docs",
			children: createRawSnippet(() => ({ render: () => `<div>${Object.keys(TOPS).map((id) => `<h2 id="${id}"></h2>`).join("")}</div>` })),
		},
	});
	flushSync();
});
afterEach(() => {
	stop?.();
	stop = undefined;
	if (app) unmount(app);
	app = undefined;
	document.documentElement.removeAttribute("style");
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

test("marks the section being read in both lists, from where a press on its link would bring it", async () => {
	expect(marked()).toEqual(["#start", "#start"]);
	await scrollTo(890);
	expect(marked()).toEqual(["#start", "#start"]);
	await scrollTo(900);
	expect(marked()).toEqual(["#safety", "#safety"]);
	await scrollTo(300);
	expect(marked()).toEqual(["#start", "#start"]);
});

test("counts the space a site keeps above a chosen section", async () => {
	document.documentElement.style.scrollPaddingTop = "72px";
	document.getElementById("safety")!.style.scrollMarginTop = "48px";
	await scrollTo(777);
	expect(marked()[0]).toBe("#start");
	await scrollTo(780);
	expect(marked()[0]).toBe("#safety");
});

test("at the page's end marks the chosen section, also when it can't reach the top, and otherwise the last", async () => {
	await scrollTo(1200);
	expect(marked()[0]).toBe("#end");
	await press("last", 1200);
	expect(marked()[0]).toBe("#last");
	// Opening and closing the phone's list moves the "#" but is not a choice.
	await press("on-this-page", 1200);
	expect(marked()[0]).toBe("#last");
	// A section passed long ago is not the one at the end.
	await press("start", 1200);
	expect(marked()[0]).toBe("#end");
});

test("follows a press that scrolls nothing", async () => {
	await scrollTo(1200);
	history.replaceState(null, "", "#last");
	window.dispatchEvent(new Event("hashchange"));
	await frame();
	expect(marked()[0]).toBe("#last");
});

test("on a page that fits the window marks the chosen section, and the first before that", async () => {
	vi.stubGlobal("innerHeight", 2000);
	await scrollTo(0);
	expect(marked()[0]).toBe("#start");
	await press("last", 0);
	expect(marked()[0]).toBe("#last");
});

test("marks again when a page gets other sections, with no scroll", () => {
	unmount(app!);
	app = mount(DocsNavOtherSections, { target: document.body });
	flushSync();
	expect(marked()).toEqual(["#one", "#one"]);
	document.querySelector<HTMLButtonElement>("button.other")!.click();
	flushSync();
	expect(marked()).toEqual(["#two", "#two"]);
});

test("the mark the script sets has a look", () => {
	expect(readFileSync("src/lib/docs-nav.css", "utf8")).toMatch(/\.sections a\[aria-current\] \{\s*border-left-color:/);
});

test("follows a page that scrolls inside body", async () => {
	scroller = document.body;
	await scrollTo(900);
	expect(marked()[0]).toBe("#safety");
	await scrollTo(1200);
	expect(marked()[0]).toBe("#end");
});

test("takes the mark over from the browser's own CSS, and leaves the open page's mark alone", () => {
	expect(nav().hasAttribute("data-marked")).toBe(true);
	expect(nav().querySelector('a[href="/docs"]')!.getAttribute("aria-current")).toBe("page");
});

test("stops with the component, and does nothing on a page without the navigation", async () => {
	const query = vi.spyOn(document, "getElementById");
	unmount(app!);
	app = undefined;
	flushSync();
	await scrollTo(900);
	expect(query).not.toHaveBeenCalled();
	expect(() => markSection()()).not.toThrow();
});

test("the script file does the same by itself, for a site that runs no Svelte in the browser", async () => {
	const response = docsNavScript();
	expect(response.headers.get("content-type")).toBe("text/javascript");
	const html = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	// The page as built: nothing marked yet.
	document.body.innerHTML = html.replaceAll(' aria-current="true"', "").replace(' data-marked=""', "");
	expect(marked()).toEqual([]);
	// Global scope only, so a name from the module that the function used would fail here.
	stop = new Function(`return ${(await response.text()).trim().replace(/;$/, "")}`)();
	expect(marked()).toEqual(["#start", "#start"]);
	await scrollTo(900);
	expect(marked()[0]).toBe("#safety");
	stop!();
	stop = undefined;
	document.body.innerHTML = "";
});
