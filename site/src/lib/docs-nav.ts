/**
 * Marks the section being read in the page's `DocsNav`, in every browser, until the returned function is
 * called. `DocsNav` calls it itself where a site runs Svelte in the browser; `docsNavScript()` sends its
 * source to the others, so it must use nothing from outside itself.
 */
export function markSection(): () => void {
	const nav = document.querySelector("[data-site-docs-nav]");
	if (!nav) return () => {};
	// From here on the script marks, not the browser's own CSS: docs-nav.css.
	nav.setAttribute("data-marked", "");
	let chosen = "";
	let frame = 0;

	function mark() {
		frame = 0;
		const links = [...nav!.querySelectorAll<HTMLAnchorElement>(".sections a")];
		if (links.some((link) => link.hash === location.hash)) chosen = location.hash;

		const top = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0;
		const hashes = [...new Set(links.map((link) => link.hash))];
		// Above the first section it is that one, as in the browsers that mark by themselves.
		let reading = 0;
		hashes.forEach((hash, i) => {
			const section = document.getElementById(decodeURIComponent(hash.slice(1)));
			if (!section) return;
			// Read from where a press on its link would bring it, with 2 px for rounding.
			const margin = parseFloat(getComputedStyle(section).scrollMarginTop) || 0;
			if (section.getBoundingClientRect().top - margin <= top + 2) reading = i;
		});
		// At the page's end, and on a page that fits the window, a chosen section can't come up that far: it
		// counts all the same. Scrolled to the end with none chosen there, the last one does.
		const wanted = hashes.indexOf(chosen);
		const boxes = [document.documentElement, document.body];
		const page = boxes.find((box) => box.scrollTop > 0);
		if (page ? page.scrollTop + innerHeight >= page.scrollHeight - 2 : boxes.every((box) => box.scrollHeight <= innerHeight + 2)) {
			if (wanted >= reading) reading = wanted;
			else if (page) reading = hashes.length - 1;
		}

		for (const link of links) {
			if (link.hash === hashes[reading]) link.setAttribute("aria-current", "true");
			else link.removeAttribute("aria-current");
		}
	}
	function soon() {
		frame ||= requestAnimationFrame(mark);
	}

	const stop = new AbortController();
	// Capture: a page that scrolls inside `body` sends its scroll event there, and it does not bubble.
	addEventListener("scroll", soon, { capture: true, passive: true, signal: stop.signal });
	for (const event of ["resize", "hashchange", "load"]) addEventListener(event, soon, { signal: stop.signal });
	mark();
	return () => {
		stop.abort();
		cancelAnimationFrame(frame);
	};
}

/**
 * The script file for `DocsNav`'s `script`, on a site that runs no Svelte in the browser. A site serves it
 * from a prerendered endpoint:
 *
 * ```js
 * // src/routes/docs-nav.js/+server.js
 * export const prerender = true;
 * export const GET = () => docsNavScript();
 * ```
 */
export function docsNavScript(): Response {
	return new Response(`(${markSection})();\n`, { headers: { "content-type": "text/javascript" } });
}
