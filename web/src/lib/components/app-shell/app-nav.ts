import type { Component } from "svelte";

/**
 * The console's page navigation, as plain functions for `AppNav`. Lifted from SKF Cloud's console
 * (`console/src/lib/nav.ts` and `+layout.svelte`): a phone's bottom tab bar holds at most five
 * places and shows the first four and a "More" tab past that.
 */

export type NavItem = {
	href: string;
	label: string;
	/** The bottom tab bar's icon. */
	icon: Component;
	/** The bottom tab bar's label when `label` is too long for it. */
	short?: string;
	/**
	 * The section the page belongs to. Consecutive items with the same group form one section, and a
	 * new section starts wherever the group changes (no group is a value of its own). A named
	 * section shows its name as a small heading; the phone's bottom bar ignores groups.
	 */
	group?: string;
};

/** A run of consecutive items with the same `group`. */
export type NavSection<Item> = { group?: string; items: Item[] };

/** The bottom tab bar's default size. */
export const BAR_MAX = 5;

/**
 * A page is current on its own path and below it (`/projects` for `/projects/abc`). The home page
 * `/` is current only on itself, or it would be current on every page.
 */
export function isCurrentPath(pathname: string, href: string): boolean {
	if (pathname === href) return true;
	if (href === "/") return false;
	return pathname.startsWith(href.endsWith("/") ? href : `${href}/`);
}

/** The bottom bar's tabs and the "More" sheet's items: all of them up to `barMax`, else `barMax - 1` and the rest. */
export function splitNav<Item>(items: readonly Item[], barMax: number = BAR_MAX): { bar: Item[]; more: Item[] } {
	const max = Math.max(1, Math.floor(barMax));
	if (items.length <= max) return { bar: [...items], more: [] };
	return { bar: items.slice(0, max - 1), more: items.slice(max - 1) };
}

/** The items as sections: a new one wherever `group` differs from the item before it. */
export function groupNav<Item extends { group?: string }>(items: readonly Item[]): NavSection<Item>[] {
	const sections: NavSection<Item>[] = [];
	for (const item of items) {
		const last = sections.at(-1);
		if (last && last.group === item.group) last.items.push(item);
		else sections.push({ group: item.group, items: [item] });
	}
	return sections;
}
