/** A section of this page: `id` is its element's id and its link (`#repositories`). */
export type SectionNavSection = { id: string; label: string; href?: undefined };
/** Another page of the product, marked as current when it is the open one. */
export type SectionNavLink = { href: string; label: string; id?: undefined };
export type SectionNavItem = SectionNavSection | SectionNavLink;
/** Items under a heading of their own. */
export type SectionNavGroup = { heading?: string; items: readonly SectionNavItem[] };

/** From how many items a page gets the navigation. */
export const SECTION_NAV_MIN = 5;
/** From how many a long tab gets it: the tabs above take room, and hide what else is there. */
export const SECTION_NAV_MIN_IN_TAB = 3;

export function toGroups(sections: readonly SectionNavItem[] | readonly SectionNavGroup[]): SectionNavGroup[] {
	const groups = sections.filter((entry): entry is SectionNavGroup => "items" in entry);
	return groups.length ? groups.filter((group) => group.items.length > 0) : [{ items: sections as readonly SectionNavItem[] }];
}

/**
 * The section in view: the last one whose top is at or above `line`, the first while none is, and
 * the last at the bottom of the page, where a short last section never reaches the line.
 */
export function activeSection(tops: readonly { id: string; top: number }[], line: number, atBottom: boolean): string {
	const above = atBottom ? tops : tops.filter((section) => section.top <= line);
	return (above.at(-1) ?? tops[0])?.id ?? "";
}

/** The id a `#hash` names. A hash that is not valid encoding is taken as it is. */
export function idFromHash(hash: string): string {
	const id = hash.replace(/^#/, "");
	try {
		return decodeURIComponent(id);
	} catch {
		return id;
	}
}

/** What scrolls `el`: a scrolling element around it, or the page. */
export function scrollerOf(el: Element): Element {
	for (let parent = el.parentElement; parent && parent !== document.body; parent = parent.parentElement) {
		if (/auto|scroll/.test(getComputedStyle(parent).overflowY) && parent.scrollHeight > parent.clientHeight) return parent;
	}
	return document.scrollingElement ?? document.documentElement;
}
