import type { LinkDecision } from "../markdown/index.js";

/**
 * Which links of a reply can be opened. `"self"` is the product's own pages; an origin
 * (`https://deploybot.dev`) is every page there; anything else is that one address, such as
 * `mailto:help@deploybot.dev`. A reply can repeat what a stranger wrote into a record, so every other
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
