/**
 * Sort and phone layout over rows a page has already loaded, for `DataTable`. Plain functions
 * over plain data. It holds the comparison (empty values last, stable, numbers by value, text with a
 * numeric, case-insensitive `localeCompare`), the header's click order (first click in the column's
 * `firstDir`, then toggle), the stacked phone rows, search, selection, and paging with pages counted
 * from 1.
 */

export type SortDir = "asc" | "desc";
export type Sort = { key: string; dir: SortDir } | null;
export type CellValue = string | number | null | undefined;

export type Column<Row> = {
	key: string;
	label: string;
	/** Sort value, and the cell's text when no `cell` snippet is given. Null sorts last. */
	value?: (row: Row) => CellValue;
	/** Ascending order of two rows, when `value` alone does not say it. Overrides `value` for sorting. */
	compare?: (a: Row, b: Row) => number;
	/** Right-aligned, and its values compare as numbers. */
	numeric?: boolean;
	/** Default false. */
	sortable?: boolean;
	/** Direction the first time this column is chosen. Default ascending. */
	firstDir?: SortDir;
	/** Keep the label for assistive tech without showing it (an actions column). */
	srLabel?: boolean;
	/**
	 * What the column means, behind a help icon beside its heading. Below 640 px, where stacked rows
	 * hide the headings, one "About the columns" button above the rows holds every column's tip.
	 */
	tip?: string;
	/** The row's title when rows stack below 640 px. Default: the first column with a visible label. */
	phoneTitle?: boolean;
	/** Classes for the column's header and cells (width, alignment). */
	class?: string;
	/** Searched by `searchRows`. Default true when the column has a `value` or `searchValue`. */
	searchable?: boolean;
	/** The text `searchRows` matches, when it differs from `value` (a status's label, say). */
	searchValue?: (row: Row) => string;
	/** The cell holds its own control: a click in it does not open the row (`onrowclick`). */
	interactive?: boolean;
	/** Hidden below 640 px, header and cells (a table with `stack={false}` that shows fewer columns on a phone). */
	hideBelowSm?: boolean;
};

function asCell(value: CellValue, numeric: boolean): string | number | null {
	if (value == null || value === "") return null;
	if (!numeric) return String(value);
	const number = typeof value === "number" ? value : Number(value);
	return Number.isFinite(number) ? number : null;
}

/** Ascending order of two values. Nulls (and blanks) sort last in both directions; ties return 0. */
export function compareCells(left: CellValue, right: CellValue, dir: SortDir, numeric: boolean): number {
	const a = asCell(left, numeric);
	const b = asCell(right, numeric);
	if (a == null && b == null) return 0;
	if (a == null) return 1;
	if (b == null) return -1;
	let order: number;
	if (typeof a === "number" && typeof b === "number") order = a - b;
	else order = String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: "base" });
	return dir === "asc" ? order : -order;
}

function sortColumn<Row>(columns: readonly Column<Row>[], sort: Sort): Column<Row> | undefined {
	return sort ? columns.find((c) => c.key === sort.key && c.sortable && (c.compare || c.value)) : undefined;
}

/** The sort in effect: `sort` when it names a sortable column, else `fallback` when that does, else none. */
export function effectiveSort<Row>(columns: readonly Column<Row>[], sort: Sort, fallback: Sort = null): Sort {
	if (sortColumn(columns, sort)) return sort;
	if (sortColumn(columns, fallback)) return fallback;
	return null;
}

/** Stable: equal rows keep their input order in both directions. An unknown or unsortable key keeps the input order. */
export function sortRows<Row>(rows: readonly Row[], columns: readonly Column<Row>[], sort: Sort): Row[] {
	const column = sortColumn(columns, sort);
	if (!sort || !column) return [...rows];
	const { compare, value } = column;
	const numeric = column.numeric === true;
	const sign = sort.dir === "asc" ? 1 : -1;
	const order = compare
		? (a: Row, b: Row) => sign * compare(a, b)
		: (a: Row, b: Row) => compareCells(value!(a), value!(b), sort.dir, numeric);
	return rows
		.map((row, index) => ({ row, index }))
		.sort((a, b) => order(a.row, b.row) || a.index - b.index)
		.map((item) => item.row);
}

/** A header click: a new column opens in its `firstDir`, the sorted column toggles. */
export function nextSort(column: { key: string; firstDir?: SortDir }, sort: Sort): Sort {
	if (sort?.key === column.key) return { key: column.key, dir: sort.dir === "asc" ? "desc" : "asc" };
	return { key: column.key, dir: column.firstDir ?? "asc" };
}

/** `aria-sort` for one header. Unsortable columns do not set it. */
export function ariaSort(column: { key: string; sortable?: boolean }, sort: Sort): "ascending" | "descending" | "none" | undefined {
	if (!column.sortable) return undefined;
	if (sort?.key !== column.key) return "none";
	return sort.dir === "asc" ? "ascending" : "descending";
}

/** The stacked row's title column: the one marked `phoneTitle`, else the first with a visible label, else the first. */
export function stackTitleIndex(columns: readonly { srLabel?: boolean; phoneTitle?: boolean }[]): number {
	const marked = columns.findIndex((column) => column.phoneTitle);
	if (marked >= 0) return marked;
	const labelled = columns.findIndex((column) => !column.srLabel);
	return labelled >= 0 ? labelled : 0;
}

/** What each cell is when rows stack below 640 px: the title, a labelled field, or the actions (an `srLabel` column). */
export function stackKinds(columns: readonly { srLabel?: boolean; phoneTitle?: boolean }[]): Array<"title" | "field" | "actions"> {
	const title = stackTitleIndex(columns);
	return columns.map((column, index) => (index === title ? "title" : column.srLabel ? "actions" : "field"));
}

/**
 * Rows whose searchable text contains every word of `query`, case-insensitive. A column is searched
 * through `searchValue`, else `value`, unless `searchable` is false; `extra` adds text that has no
 * column. A blank query returns the rows as they are.
 */
export function searchRows<Row>(
	rows: readonly Row[],
	columns: readonly Column<Row>[],
	query: string,
	extra?: (row: Row) => string,
): Row[] {
	const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
	if (words.length === 0) return [...rows];
	const searched = columns.filter((column) => column.searchable !== false && (column.searchValue || column.value));
	return rows.filter((row) => {
		const parts = searched.map((column) => {
			if (column.searchValue) return column.searchValue(row);
			const value = column.value!(row);
			return value == null ? "" : String(value);
		});
		if (extra) parts.push(extra(row));
		const text = parts.join("\u0000").toLowerCase();
		return words.every((word) => text.includes(word));
	});
}

/** How many pages `total` rows fill, at least 1. */
export function pageCount(total: number, size: number): number {
	return Math.max(1, Math.ceil(total / Math.max(1, size)));
}

/** One page of rows. `page` counts from 1 and is clamped into range; the answer says which page it shows. */
export function pageRows<Row>(rows: readonly Row[], page: number, size: number): { rows: Row[]; page: number; pages: number } {
	const pages = pageCount(rows.length, size);
	const current = Math.min(Math.max(1, Math.floor(page) || 1), pages);
	const start = (current - 1) * size;
	return { rows: rows.slice(start, start + size), page: current, pages };
}

/** A short list: the first `limit` rows and every later row that `keep` names, in the rows' own order. */
export function firstRows<Row>(rows: readonly Row[], limit: number, keep?: (row: Row) => boolean): Row[] {
	return rows.filter((row, index) => index < limit || keep?.(row) === true);
}

/** The pager's text, such as "21–40 of 57". */
export function rangeLabel(total: number, page: number, size: number): string {
	if (total <= 0) return "0 of 0";
	const from = (page - 1) * size + 1;
	const to = Math.min(total, from + size - 1);
	return `${from}–${to} of ${total}`;
}

/** Selection is kept by row key, so it survives paging, sorting and filtering. */
export function toggleKey(selected: ReadonlySet<string>, key: string): Set<string> {
	const next = new Set(selected);
	if (next.has(key)) next.delete(key);
	else next.add(key);
	return next;
}

/** The header checkbox: selects or clears every row on the page; other pages keep theirs. */
export function setPage(selected: ReadonlySet<string>, pageKeys: readonly string[], checked: boolean): Set<string> {
	const next = new Set(selected);
	for (const key of pageKeys) {
		if (checked) next.add(key);
		else next.delete(key);
	}
	return next;
}

/** The header checkbox's state for the page's rows. */
export function pageState(selected: ReadonlySet<string>, pageKeys: readonly string[]): "none" | "some" | "all" {
	const count = pageKeys.filter((key) => selected.has(key)).length;
	if (count === 0) return "none";
	return count === pageKeys.length ? "all" : "some";
}

/**
 * What a click on a row may land on and still toggle its detail row: not a control, a link, a
 * menu or anything marked `data-no-row-toggle`.
 */
export const ROW_CLICK_IGNORE =
	'button, a, input, select, textarea, label, summary, [role="button"], [role="checkbox"], [role="menuitem"], [role="menu"], [data-no-row-toggle]';

/** True when a click landed on the row itself, not on a control in it, and did not end a text selection. */
export function rowClickToggles(
	target: { closest(selector: string): unknown } | null,
	selection: { isCollapsed: boolean } | null = null,
): boolean {
	if (target == null) return false;
	if (selection != null && !selection.isCollapsed) return false;
	return target.closest(ROW_CLICK_IGNORE) == null;
}

/**
 * How the detail row spans: one cell under the leading cells (selection, toggle), then the
 * detail. `wide` spans every column; `narrow` spans the columns shown below 640 px, and is null
 * when no column hides there (one cell does for both).
 */
export function detailSpans(columns: readonly { hideBelowSm?: boolean }[]): { wide: number; narrow: number | null } {
	const shown = columns.filter((column) => !column.hideBelowSm).length;
	return { wide: columns.length, narrow: shown === columns.length ? null : Math.max(1, shown) };
}
