/// <reference types="@sveltejs/kit" />
import { untrack } from "svelte";
import { goto } from "$app/navigation";
import { page } from "$app/state";
import { readParams, writeParams, type FilterValues } from "./url-filters.js";

export type UrlFilters<T extends FilterValues> = {
	/** The current values; change them (or `bind:value` to them) and the URL follows. */
	readonly values: T;
	/** How many of `keys` (default: all) differ from their default. */
	changed(keys?: readonly (keyof T)[]): number;
	/** Puts `keys` (default: all) back to their default. */
	reset(keys?: readonly (keyof T)[]): void;
};

/**
 * Binds a list's filters to the page URL (SvelteKit). Call it while a component initialises.
 * It reads the URL once; a change to `values` takes effect at once and is written to the URL
 * after `debounce` ms with `goto(…, { replaceState, keepFocus, noScroll })`, leaving out values
 * equal to their default and keeping other params. It reads the URL again only when the URL
 * changes for another reason than its own write (back, forward, a link to the same page), so a
 * write in flight never overwrites what the person is typing. The product validates values it
 * cannot trust.
 */
export function urlFilters<T extends FilterValues>(
	defaults: T,
	options: { prefix?: string; debounce?: number } = {}
): UrlFilters<T> {
	const prefix = options.prefix ?? "";
	const wait = options.debounce ?? 250;
	const values = $state(readParams(page.url.searchParams, defaults, prefix)) as T;
	// Search strings this helper wrote that the page has not reached yet, oldest first.
	const pending: string[] = [];

	$effect(() => {
		const snapshot = { ...values };
		const timer = setTimeout(() => {
			const url = page.url;
			const search = writeParams(url.searchParams, snapshot, defaults, prefix);
			if (search === url.search) return;
			pending.push(search);
			void goto(`${url.pathname}${search}${url.hash}`, { replaceState: true, keepFocus: true, noScroll: true });
		}, wait);
		return () => clearTimeout(timer);
	});

	$effect(() => {
		const search = page.url.search;
		const own = pending.indexOf(search);
		if (own >= 0) {
			pending.splice(0, own + 1);
			return;
		}
		untrack(() => {
			const next = readParams(page.url.searchParams, defaults, prefix);
			for (const key of Object.keys(defaults) as (keyof T)[]) {
				if (values[key] !== next[key]) values[key] = next[key];
			}
		});
	});

	const keysOf = (keys?: readonly (keyof T)[]) => keys ?? (Object.keys(defaults) as (keyof T)[]);

	return {
		values,
		changed: (keys) => keysOf(keys).filter((key) => values[key] !== defaults[key]).length,
		reset: (keys) => {
			for (const key of keysOf(keys)) values[key] = defaults[key];
		},
	};
}
