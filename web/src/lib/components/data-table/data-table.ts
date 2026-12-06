/**
 * Sort and phone layout over rows a page has already loaded, for `DataTable`. Plain functions
 * over plain data. The comparison (empty values last, stable, numbers by value, text with a
 * numeric, case-insensitive `localeCompare`) is Defect Drainer's (`console/src/lib/table.ts`); the header's click
 * order (first click in the column's `firstDir`, then toggle) and the stacked phone rows are
 * Deploybot's (`console/src/lib/table.ts`, `phone-stack.ts`).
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
