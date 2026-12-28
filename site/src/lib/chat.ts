/**
 * Closes `SiteChat`'s panel when the page in its frame, and only that page, says that the visitor pressed
 * Escape there: a key pressed inside a frame never reaches the page around it. Listens until the returned
 * function is called. `SiteChat` calls it itself where a site runs Svelte in the browser; `siteChatScript()`
 * sends its source to the others, so it must use nothing from outside itself.
 */
export function closeOnWord(): () => void {
	const chat = document.querySelector("[data-site-chat]");
	const panel = chat?.querySelector<HTMLElement>("[popover]");
	const frame = panel?.querySelector("iframe");
	if (!chat || !panel || !frame) return () => {};

	function onmessage(event: MessageEvent) {
		if (event.data !== "kit-site-chat:close" || event.source !== frame!.contentWindow) return;
		if (event.origin !== new URL(frame!.src).origin || !panel!.matches(":popover-open")) return;
		panel!.hidePopover();
		chat!.querySelector<HTMLElement>("button[popovertarget]")?.focus();
	}
	addEventListener("message", onmessage);
	return () => removeEventListener("message", onmessage);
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
	return new Response(`(${closeOnWord})();\n`, { headers: { "content-type": "text/javascript" } });
}
