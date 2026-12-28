import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import SiteChat from "../lib/SiteChat.svelte";
import { closeOnWord, siteChatScript } from "../lib/chat.js";

const WORD = "kit-site-chat:close";
const ORIGIN = "https://ask.example.com";
let app: Record<string, unknown> | undefined;
let stop: (() => void) | undefined;
let open: boolean;
/** The panel's own hidePopover: jsdom has no popovers. */
const hide = vi.fn(() => void (open = false));

const button = () => document.querySelector<HTMLElement>("button[popovertarget]")!;
const frame = () => document.querySelector("iframe")!.contentWindow;
function says(data: unknown, from: { origin?: string; source?: Window | null } = {}) {
	window.dispatchEvent(new MessageEvent("message", { data, origin: ORIGIN, source: frame(), ...from }));
}
/** What happens on a popover is the browser's; here only whether it is open and that it was closed. */
function fakePopover() {
	const panel = document.querySelector<HTMLElement>("[popover]")!;
	const matches = panel.matches.bind(panel);
	panel.matches = (selector: string) => (selector === ":popover-open" ? open : matches(selector));
	panel.hidePopover = hide;
}

beforeEach(() => {
	open = true;
	app = mount(SiteChat, { target: document.body, props: { page: `${ORIGIN}/ask?lang=en`, title: "Ask about Example" } });
	flushSync();
	fakePopover();
});
afterEach(() => {
	stop?.();
	stop = undefined;
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	hide.mockClear();
});

test("the framed page's word closes the panel and gives the button the focus back", () => {
	says(WORD);
	expect(hide).toHaveBeenCalledOnce();
	expect(document.activeElement).toBe(button());
});

test("nothing else closes it: another word, origin or window", () => {
	says("close");
	says({ type: WORD });
	says(WORD, { origin: "https://evil.example.net" });
	says(WORD, { origin: location.origin });
	says(WORD, { source: window });
	says(WORD, { source: null });
	expect(hide).not.toHaveBeenCalled();
});

test("a word that comes while the panel is closed leaves the visitor's focus alone", () => {
	open = false;
	says(WORD);
	expect(hide).not.toHaveBeenCalled();
	expect(document.activeElement).toBe(document.body);
});

test("stops with the component, and does nothing on a page without the button", () => {
	const page = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	document.body.innerHTML = page;
	fakePopover();
	says(WORD);
	expect(hide).not.toHaveBeenCalled();
	document.body.innerHTML = "";
	expect(() => closeOnWord()()).not.toThrow();
});

test("the script file does the same by itself, for a site that runs no Svelte in the browser", async () => {
	const response = siteChatScript();
	expect(response.headers.get("content-type")).toBe("text/javascript");
	const page = document.body.innerHTML;
	unmount(app!);
	app = undefined;
	document.body.innerHTML = page;
	fakePopover();
	// Global scope only, so a name from the module that the function used would fail here.
	stop = new Function(`return ${(await response.text()).trim().replace(/;$/, "")}`)();
	says(WORD);
	expect(hide).toHaveBeenCalledOnce();
	expect(document.activeElement).toBe(button());
});
