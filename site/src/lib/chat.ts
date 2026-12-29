/**
 * What `SiteChat` does with JavaScript: it closes on the framed page's word, grows to a side pane, follows a
 * link in the chat to a page of this site, and opens again on the next page. Runs until the returned function
 * is called. `SiteChat` calls it itself where a site runs Svelte in the browser; `siteChatScript()` sends its
 * source to the others, so it must use nothing from outside itself.
 *
 * The framed page is on another origin and is not trusted: a word counts only from its window and its origin,
 * and all it can ask for is to close the panel or, right after a press of the visitor's, to show a page of
 * this site.
 */
export function runSiteChat(): () => void {
	const chat = document.querySelector("[data-site-chat]");
	const panel = chat?.querySelector<HTMLElement>("[popover]");
	const frame = panel?.querySelector("iframe");
	const size = panel?.querySelector<HTMLElement>("button[aria-pressed]");
	const button = chat?.querySelector<HTMLElement>("button[popovertarget]");
	if (!chat || !panel || !frame || !size || !panel.showPopover) return () => {};

	const KEY = "kit-site-chat";
	const origin = new URL(frame.src).origin;
	// The widths of SiteChat's styles.
	const beside = matchMedia("(min-width: 1200px)");
	const phone = matchMedia("(max-width: 640px)");
	let large = false;
	/** The framed page knows these words. */
	let answers = false;

	const isOpen = () => panel.matches(":popover-open");
	const say = (word: string) => frame.contentWindow?.postMessage(word, origin);

	/** For the next page of this tab. On a phone the chat would cover that page, so it stays closed there. */
	function remember() {
		try {
			sessionStorage.setItem(KEY, `${isOpen() && !phone.matches ? "open" : "closed"} ${large ? "large" : "small"}`);
		} catch {
			// Blocked: the next page starts with the chat closed.
		}
	}

	/** Beside the page a press on the page must not close the panel. A new kind of popover closes it, so it opens again at once: the frame stays as it is. */
	function fit() {
		panel!.toggleAttribute("data-large", large);
		size!.setAttribute("aria-pressed", String(large));
		const kind = large && beside.matches ? "manual" : "auto";
		if (panel!.getAttribute("popover") === kind) return;
		const wasOpen = isOpen();
		const held = document.activeElement as HTMLElement | null;
		panel!.setAttribute("popover", kind);
		if (!wasOpen) return;
		panel!.showPopover();
		if (panel!.contains(held)) held!.focus();
	}

	function resize(to: boolean) {
		large = to;
		fit();
		remember();
	}

	function close() {
		panel!.hidePopover();
		button?.focus();
		// WebKit goes on sending keys to the hidden frame until the window itself is given the focus.
		window.focus();
	}

	function go(href: unknown) {
		if (typeof href !== "string" || !URL.canParse(href)) return;
		const url = new URL(href);
		// The protocol too: a blob: address has the origin of the site that made it.
		if (url.origin !== location.origin || url.protocol !== location.protocol) return;
		// A press in the frame counts for this page as well. An older browser can't tell.
		if (navigator.userActivation && !navigator.userActivation.isActive) return;
		if (phone.matches) close();
		else if (large && !beside.matches) resize(false);
		if (url.href !== location.href) location.assign(url.href);
	}

	function onmessage(event: MessageEvent) {
		if (event.source !== frame!.contentWindow || event.origin !== origin) return;
		if (event.data === "kit-site-chat:hello") {
			answers = true;
			say("kit-site-chat:here");
		} else if (!isOpen()) return;
		else if (event.data === "kit-site-chat:close") close();
		else if (event.data?.type === "kit-site-chat:go") go(event.data.href);
	}
	const onpress = () => resize(!large);
	function onkeydown(event: KeyboardEvent) {
		if (event.key === "Escape" && !event.defaultPrevented && panel!.getAttribute("popover") === "manual") close();
	}
	function ontoggle() {
		remember();
		// The browser gives the focus back itself only when it closes the small panel.
		if (!isOpen() && panel!.getAttribute("popover") === "manual") button?.focus();
		// The framed page can't see that it is hidden, and may be using the microphone.
		if (!isOpen() && answers) say("kit-site-chat:closed");
	}

	let last = "";
	try {
		last = sessionStorage.getItem(KEY) ?? "";
	} catch {
		// Blocked.
	}
	// Opened before this script had loaded: the framed page's hello came too early.
	if (isOpen()) say("kit-site-chat:here");
	large = last.endsWith("large");
	fit();
	if (isOpen()) remember();
	else if (last.startsWith("open") && !phone.matches) panel.showPopover();
	size.hidden = false;

	addEventListener("message", onmessage);
	size.addEventListener("click", onpress);
	panel.addEventListener("keydown", onkeydown);
	panel.addEventListener("toggle", ontoggle);
	beside.addEventListener("change", fit);
	return () => {
		removeEventListener("message", onmessage);
		size.removeEventListener("click", onpress);
		panel.removeEventListener("keydown", onkeydown);
		panel.removeEventListener("toggle", ontoggle);
		beside.removeEventListener("change", fit);
	};
}

/**
 * The script file for `SiteChat`'s `script`, on a site that runs no Svelte in the browser. A site serves it
 * from a prerendered endpoint:
 *
 * ```js
 * // src/routes/site-chat.js/+server.js
 * export const prerender = true;
 * export const GET = () => siteChatScript();
 * ```
 */
export function siteChatScript(): Response {
	return new Response(`(${runSiteChat})();\n`, { headers: { "content-type": "text/javascript" } });
}
