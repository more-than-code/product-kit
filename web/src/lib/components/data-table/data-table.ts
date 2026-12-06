/**
 * Sort over rows a page has already loaded, for `DataTable`. Plain functions over plain data.
 * The comparison (nulls last, stable, numbers as numbers, text case-insensitive) and the header's
 * click order (first click in the column's `firstDir`, then toggle) are Deploybot's (`$lib/table`);
 * the `key:dir` URL form is Defect Drainer's (`$lib/listState`).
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
	sortable?: boolean;
	/** Direction the first time this column is chosen. Default ascending. */
	firstDir?: SortDir;
	/** Keep the label for assistive tech without showing it (an actions column). */
	srLabel?: boolean;
	/** The row's title when rows stack below 640 px. Default: the first column with a visible label. */
	phoneTitle?: boolean;
	/** Classes for the column's header and cells (width, alignment). */
	class?: string;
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

/** Stable: equal rows keep their input order in both directions. An unknown or unsortable key keeps the input order. */
export function sortRows<Row>(rows: readonly Row[], columns: readonly Column<Row>[], sort: Sort): Row[] {
	const column = sort ? columns.find((c) => c.key === sort.key && c.sortable && (c.compare || c.value)) : undefined;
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

/** `loads:desc` → `{ key: 'loads', dir: 'desc' }`; anything else is no sort. For a sort kept in the URL. */
export function parseSort(raw: string | null | undefined): Sort {
	const match = /^([\w-]+):(asc|desc)$/.exec(raw?.trim() ?? "");
	return match ? { key: match[1]!, dir: match[2] as SortDir } : null;
}

export function formatSort(sort: Sort): string {
	return sort ? `${sort.key}:${sort.dir}` : "";
}
