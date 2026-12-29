import type { LinkDecision } from "../markdown/index.js";

/**
 * Which links of a reply can be opened. `"self"` is the product's own pages; an origin
 * (`https://example.com`) is every page there; anything else is that one address, such as
 * `mailto:help@example.com`. A reply can repeat what a stranger wrote into a record, so every other
 * link shows as its text only.
 */
export type ChatLinks = readonly string[];

const parse = (url: string, base?: string): URL | undefined => {
	try {
		return new URL(url, base);
	} catch {
		return undefined;
	}
};

const isWeb = (url: URL) => url.protocol === "https:" || url.protocol === "http:";

/** `MarkdownOptions.link` for a chat's allowed links; `page` is the address of the page it is on. */
export function linkRule(links: ChatLinks, page: string): (url: string) => LinkDecision {
	const here = parse(page);
	const allowed = links.flatMap((entry) => (entry === "self" ? [] : (parse(entry) ?? [])));
	return (address) => {
		const url = parse(address, page);
		if (!url) return "text";
		if (isWeb(url) && url.origin === here?.origin) return links.includes("self") ? "internal" : "text";
		const known = allowed.some((entry) => {
			const wholeSite = isWeb(entry) && entry.pathname === "/" && !entry.search && !entry.hash;
			return wholeSite ? isWeb(url) && url.origin === entry.origin : url.href === entry.href;
		});
		return known ? "external" : "text";
	};
}

/** The link of a plain click: not one that asks for a new tab or a file. */
export function plainPress(event: MouseEvent): HTMLAnchorElement | undefined {
	if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return undefined;
	const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>("a[href]") : null;
	return link && !link.hasAttribute("download") ? link : undefined;
}

/** A plain click on a link to a page of the product itself, which opens in this tab. */
export function opensOwnPage(event: MouseEvent): boolean {
	const link = plainPress(event);
	return link !== undefined && link.origin === location.origin && (link.target === "" || link.target === "_self");
}
