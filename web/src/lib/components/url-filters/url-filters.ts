/**
 * A list page's filters in the URL's query string, so a filtered view can be bookmarked, shared
 * and linked to. Plain functions over `URLSearchParams`; values are strings (a flag is `'1'` or
 * `''`). Lifted from Defect Drainer's console (`console/src/lib/listState.ts`), with an optional `prefix` for
 * pages with more than one list (Deploybot's `<id>.q`).
 */
import type { Sort, SortDir } from "../data-table/data-table.js";

export type FilterValues = Record<string, string>;

/** Each key of `defaults` from the URL (as `prefix + key`), or its default when absent or blank. */
export function readParams<T extends FilterValues>(params: URLSearchParams, defaults: T, prefix = ""): T {
	const out: FilterValues = {};
	for (const [key, fallback] of Object.entries(defaults)) out[key] = params.get(prefix + key)?.trim() || fallback;
	return out as T;
}

/**
 * The URL's search string with `values` written in: a value equal to its default (or blank) is
 * removed, other params are kept as they are. Returns `''` or a string starting with `'?'`.
 */
export function writeParams(params: URLSearchParams, values: FilterValues, defaults: FilterValues, prefix = ""): string {
	const next = new URLSearchParams(params);
	for (const [key, value] of Object.entries(values)) {
		if (!value || value === defaults[key]) next.delete(prefix + key);
		else next.set(prefix + key, value);
	}
	const search = next.toString();
	return search ? `?${search}` : "";
}

/** `loads:desc` → `{ key: 'loads', dir: 'desc' }`; anything else is no sort. */
export function parseSort(raw: string | null | undefined): Sort {
	const match = /^([\w-]+):(asc|desc)$/.exec(raw?.trim() ?? "");
	return match ? { key: match[1]!, dir: match[2] as SortDir } : null;
}

export function formatSort(sort: Sort): string {
	return sort ? `${sort.key}:${sort.dir}` : "";
}
