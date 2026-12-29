import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import SiteChat from "../lib/SiteChat.svelte";
import { runSiteChat, siteChatScript } from "../lib/chat.js";

const WORD = "kit-site-chat:close";
const ORIGIN = "https://ask.example.com";
const PAGE = { page: `${ORIGIN}/ask?lang=en`, title: "Ask about Example" };
let app: Record<string, unknown> | undefined;
let stop: (() => void) | undefined;
let width: number;
let widthChanged: (() => void)[];
const goes = vi.fn();
const said = vi.fn();

const button = () => document.querySelector<HTMLElement>("button[popovertarget]")!;
const size = () => document.querySelector<HTMLElement>("button[aria-pressed]")!;
const panel = () => document.querySelector<HTMLElement>("[popover]")!;
const frame = () => document.querySelector("iframe")!.contentWindow;
const isOpen = () => panel().matches(":popover-open");
const kind = () => panel().getAttribute("popover");
function says(data: unknown, from: { origin?: string; source?: Window | null } = {}) {
	window.dispatchEvent(new MessageEvent("message", { data, origin: ORIGIN, source: frame(), ...from }));
}
const asksFor = (href: unknown) => says({ type: "kit-site-chat:go", href });
function widen(to: number) {
	width = to;
	for (const tell of widthChanged) tell();
}

/** jsdom has no popovers. As in a browser, one that changes its kind closes, and `toggle` comes a little later. */
const opened = new WeakSet<Element>();
const toggled = (element: Element) => void element.dispatchEvent(new Event("toggle"));
const matches = Element.prototype.matches;
const setAttribute = Element.prototype.setAttribute;

beforeEach(() => {
	sessionStorage.clear();
	width = 1280;
	widthChanged = [];
	Object.assign(HTMLElement.prototype, {
		showPopover(this: HTMLElement) {
			if (opened.has(this)) throw new Error("open already");
			opened.add(this);
			toggled(this);
		},
		hidePopover(this: HTMLElement) {
			opened.delete(this);
			toggled(this);
		},
	});
	vi.spyOn(Element.prototype, "matches").mockImplementation(function (this: Element, selector: string) {
		return selector === ":popover-open" ? opened.has(this) : matches.call(this, selector);
	});
	vi.spyOn(Element.prototype, "setAttribute").mockImplementation(function (this: Element, name: string, value: string) {
		if (name === "popover" && this.getAttribute(name) !== value) opened.delete(this);
		setAttribute.call(this, name, value);
	});
	vi.stubGlobal("matchMedia", (query: string) => {
		const [, side, px] = query.match(/(min|max)-width: (\d+)px/)!;
		return {
			get matches() {
				return side === "min" ? width >= Number(px) : width <= Number(px);
			},
			addEventListener: (_: string, tell: () => void) => widthChanged.push(tell),
			removeEventListener: (_: string, tell: () => void) => (widthChanged = widthChanged.filter((one) => one !== tell)),
		};
	});
	// jsdom can't change the page, and its `location` can't be spied on.
	vi.stubGlobal("location", { origin: "https://example.com", protocol: "https:", href: "https://example.com/pricing", assign: goes });
	vi.stubGlobal("navigator", { userActivation: { isActive: true } });
	window.focus = vi.fn();
	page();
});
afterEach(() => {
	leave();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
	goes.mockClear();
	said.mockClear();
});

/** One page of the site, as the visitor comes to it. */
function page() {
	app = mount(SiteChat, { target: document.body, props: PAGE });
	flushSync();
	frame()!.postMessage = said as typeof window.postMessage;
}
function leave() {
	stop?.();
	stop = undefined;
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
}
function nextPage() {
	leave();
	page();
}

test("the framed page's word closes the panel and gives the button, and WebKit's window, the focus back", () => {
	panel().showPopover();
	says(WORD);
	expect(isOpen()).toBe(false);
	expect(document.activeElement).toBe(button());
	expect(window.focus).toHaveBeenCalledOnce();
});

test("no other word, origin or window closes it or changes the page", () => {
	panel().showPopover();
	says("close");
	says({ type: WORD });
	says(null);
	for (const from of [{ origin: "https://evil.example.net" }, { origin: "https://example.com" }, { source: window }, { source: null }]) {
		says(WORD, from);
		says({ type: "kit-site-chat:go", href: "https://example.com/docs" }, from);
		says("kit-site-chat:hello", from);
	}
	expect(isOpen()).toBe(true);
	expect(goes).not.toHaveBeenCalled();
	expect(said).not.toHaveBeenCalled();
});

test("a word that comes while the panel is closed leaves the visitor's focus and page alone", () => {
	says(WORD);
	asksFor("https://example.com/docs");
	expect(document.activeElement).toBe(document.body);
	expect(goes).not.toHaveBeenCalled();
});

test("the size button makes a wide window's panel a pane that a press on the page leaves open", () => {
	expect(size().hidden).toBe(false);
	panel().showPopover();
	expect(kind()).toBe("auto");
	const held = document.querySelector("iframe");
	size().click();
	expect([kind(), isOpen(), size().getAttribute("aria-pressed"), panel().hasAttribute("data-large")]).toEqual(["manual", true, "true", true]);
	expect(document.querySelector("iframe")).toBe(held);
	size().click();
	expect([kind(), isOpen(), size().getAttribute("aria-pressed"), panel().hasAttribute("data-large")]).toEqual(["auto", true, "false", false]);
});

test("Escape on the pane's own bar closes it: the browser does that for the small panel only", () => {
	panel().showPopover();
	const escape = () => size().dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
	escape();
	expect(isOpen()).toBe(true);
	size().click();
	escape();
	expect(isOpen()).toBe(false);
	expect(document.activeElement).toBe(button());
});

test("a window that gets narrower turns the open pane into a floating box, and back", () => {
	panel().showPopover();
	size().click();
	widen(900);
	expect([kind(), isOpen()]).toEqual(["auto", true]);
	widen(1280);
	expect([kind(), isOpen()]).toEqual(["manual", true]);
});

test("a link to a page of the site changes the page, and the chat opens there again at its size", () => {
	panel().showPopover();
	size().click();
	asksFor("https://example.com/docs?a=1#hosts");
	expect(goes).toHaveBeenCalledExactlyOnceWith("https://example.com/docs?a=1#hosts");
	nextPage();
	expect([isOpen(), kind(), size().getAttribute("aria-pressed")]).toEqual([true, "manual", "true"]);
	says(WORD);
	nextPage();
	expect(isOpen()).toBe(false);
});

test("where the larger box would cover the page, a link makes it small", () => {
	width = 900;
	panel().showPopover();
	size().click();
	asksFor("https://example.com/docs");
	expect(goes).toHaveBeenCalledOnce();
	nextPage();
	expect([isOpen(), size().getAttribute("aria-pressed")]).toEqual([true, "false"]);
});

test("on a phone a link closes the chat, and the next page starts without it", () => {
	width = 390;
	panel().showPopover();
	asksFor("https://example.com/docs");
	expect(isOpen()).toBe(false);
	expect(goes).toHaveBeenCalledOnce();
	nextPage();
	expect(isOpen()).toBe(false);
});

test.each([
	"https://evil.example.net/",
	"https://example.com.evil.example.net/",
	"https://example.com@evil.example.net/",
	"http://example.com/docs",
	"https://example.com:8443/docs",
	"//evil.example.net/",
	"/docs",
	"javascript:alert(1)",
	"data:text/html,x",
	"blob:https://example.com/5e6b2c1e-0000-4000-8000-000000000000",
	"",
	undefined,
	["https://example.com/docs"],
])("the chat may not send the visitor to %s", (href) => {
	panel().showPopover();
	asksFor(href);
	expect(goes).not.toHaveBeenCalled();
	expect(isOpen()).toBe(true);
});

test("the chat may not change the page without a press of the visitor's", () => {
	vi.stubGlobal("navigator", { userActivation: { isActive: false } });
	panel().showPopover();
	asksFor("https://example.com/docs");
	expect(goes).not.toHaveBeenCalled();
	// A browser that can't tell.
	vi.stubGlobal("navigator", {});
	asksFor("https://example.com/docs");
	expect(goes).toHaveBeenCalledOnce();
});

test("answers the chat's hello, and says when the panel closes, only to the chat's origin", () => {
	panel().showPopover();
	panel().hidePopover();
	expect(said).not.toHaveBeenCalled(); // a page that knows none of this
	panel().showPopover();
	says("kit-site-chat:hello");
	panel().hidePopover();
	expect(said.mock.calls).toEqual([
		["kit-site-chat:here", ORIGIN],
		["kit-site-chat:closed", ORIGIN],
	]);
});

test("a script that loads after the panel was opened says that it is there", () => {
	const html = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	document.body.innerHTML = html;
	frame()!.postMessage = said as typeof window.postMessage;
	panel().showPopover();
	stop = runSiteChat();
	expect(said.mock.calls).toEqual([["kit-site-chat:here", ORIGIN]]);
	expect(isOpen()).toBe(true);
	// And a link right after it takes the open chat along.
	asksFor("https://example.com/docs");
	nextPage();
	expect(isOpen()).toBe(true);
});

test("works with storage blocked", () => {
	vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
		throw new Error("blocked");
	});
	vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
		throw new Error("blocked");
	});
	nextPage();
	panel().showPopover();
	size().click();
	expect([isOpen(), kind()]).toEqual([true, "manual"]);
});

test("stops with the component, and does nothing on a page without the button", () => {
	const html = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	document.body.innerHTML = html;
	panel().showPopover();
	says(WORD);
	expect(isOpen()).toBe(true);
	expect(widthChanged).toEqual([]);
	document.body.innerHTML = "";
	expect(() => runSiteChat()()).not.toThrow();
});

test("the script file does the same by itself, for a site that runs no Svelte in the browser", async () => {
	const response = siteChatScript();
	expect(response.headers.get("content-type")).toBe("text/javascript");
	const html = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	document.body.innerHTML = html;
	// Global scope only, so a name from the module that the function used would fail here.
	stop = new Function(`return ${(await response.text()).trim().replace(/;$/, "")}`)();
	panel().showPopover();
	size().click();
	expect(kind()).toBe("manual");
	asksFor("https://example.com/docs");
	expect(goes).toHaveBeenCalledOnce();
	says(WORD);
	expect(isOpen()).toBe(false);
});
