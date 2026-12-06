import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import {
	ariaSort,
	effectiveSort,
	nextSort,
	sortRows,
	stackKinds,
	type Column,
} from "../lib/components/data-table/index.js";
import { StarToggle } from "../lib/components/star-toggle/index.js";
import { formatSort, parseSort, readParams, writeParams } from "../lib/components/url-filters/index.js";
import BottomSheetFixture from "./BottomSheetFixture.svelte";
import ConfirmFixture from "./ConfirmFixture.svelte";
import DataTableFixture from "./DataTableFixture.svelte";
import FilterBarFixture from "./FilterBarFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	forcePhone(null);
});

beforeAll(() => {
	// jsdom has no matchMedia, which svelte/reactivity's MediaQuery reads.
	window.matchMedia ??= ((media: string) => ({
		matches: false,
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

type Item = { name: string; n: number | null };
const cols: Column<Item>[] = [
	{ key: "name", label: "Name", value: (r) => r.name, sortable: true },
	{ key: "n", label: "N", value: (r) => r.n, sortable: true, numeric: true, firstDir: "desc" },
	{ key: "plain", label: "Plain", value: (r) => r.name },
];
const items: Item[] = [
	{ name: "b10", n: 2 },
	{ name: "B2", n: null },
	{ name: "a", n: 10 },
	{ name: "c", n: 2 },
];

describe("DataTable sort functions", () => {
	it("sorts numbers by value with empty values last in both directions, keeping ties in input order", () => {
		expect(sortRows(items, cols, { key: "n", dir: "asc" }).map((r) => r.name)).toEqual(["b10", "c", "a", "B2"]);
		expect(sortRows(items, cols, { key: "n", dir: "desc" }).map((r) => r.name)).toEqual(["a", "b10", "c", "B2"]);
	});

	it("sorts text case-insensitively with numbers inside it in numeric order", () => {
		expect(sortRows(items, cols, { key: "name", dir: "asc" }).map((r) => r.name)).toEqual(["a", "B2", "b10", "c"]);
	});

	it("uses compare over value, and keeps the input order for an unknown or unsortable key", () => {
		const byLength: Column<Item>[] = [{ key: "len", label: "Len", sortable: true, compare: (a, b) => a.name.length - b.name.length }];
		expect(sortRows(items, byLength, { key: "len", dir: "desc" }).map((r) => r.name)).toEqual(["b10", "B2", "a", "c"]);
		expect(sortRows(items, cols, { key: "plain", dir: "asc" })).toEqual(items);
		expect(sortRows(items, cols, { key: "nope", dir: "asc" })).toEqual(items);
	});

	it("opens a column in its firstDir, then toggles, with no unsorted state", () => {
		expect(nextSort(cols[1]!, null)).toEqual({ key: "n", dir: "desc" });
		expect(nextSort(cols[1]!, { key: "n", dir: "desc" })).toEqual({ key: "n", dir: "asc" });
		expect(nextSort(cols[1]!, { key: "n", dir: "asc" })).toEqual({ key: "n", dir: "desc" });
		expect(nextSort(cols[0]!, { key: "n", dir: "desc" })).toEqual({ key: "name", dir: "asc" });
	});

	it("falls back to the default sort for an unknown key", () => {
		expect(effectiveSort(cols, { key: "nope", dir: "asc" }, { key: "n", dir: "desc" })).toEqual({ key: "n", dir: "desc" });
		expect(effectiveSort(cols, null, null)).toBeNull();
		expect(ariaSort(cols[2]!, null)).toBeUndefined();
		expect(ariaSort(cols[0]!, { key: "n", dir: "asc" })).toBe("none");
		expect(ariaSort(cols[1]!, { key: "n", dir: "asc" })).toBe("ascending");
	});

	it("stacks the phoneTitle (else the first labelled) column as the title, srLabel columns as actions", () => {
		expect(stackKinds([{ srLabel: true }, {}, {}])).toEqual(["actions", "title", "field"]);
		expect(stackKinds([{}, { phoneTitle: true }, { srLabel: true }])).toEqual(["field", "title", "actions"]);
	});
});

describe("DataTable", () => {
	const rows = [
		{ name: "alpha", loads: 3, note: "" },
		{ name: "beta", loads: 7, note: "kept" },
	];
	const names = () => [...document.querySelectorAll("tbody tr")].map((tr) => tr.querySelectorAll("td")[1]?.textContent?.trim());

	it("renders the default sort, sets aria-sort, and toggles from the header", () => {
		const props = $state({ rows, sort: null as null | { key: string; dir: "asc" | "desc" } });
		app = mount(DataTableFixture, { target: document.body, props });
		flushSync();
		expect(names()).toEqual(["beta", "alpha"]);
		const heads = [...document.querySelectorAll("thead th")];
		expect(heads.map((th) => th.getAttribute("aria-sort"))).toEqual([null, "none", "descending", null]);
		heads[2]!.querySelector("button")!.click();
		flushSync();
		expect(props.sort).toEqual({ key: "loads", dir: "asc" });
		expect(names()).toEqual(["alpha", "beta"]);
		heads[1]!.querySelector("button")!.click();
		flushSync();
		expect(props.sort).toEqual({ key: "name", dir: "asc" });
	});

	it("marks cells for the stacked phone layout and hides empty fields there", () => {
		app = mount(DataTableFixture, { target: document.body, props: { rows, withCell: true } });
		flushSync();
		expect(document.querySelector("table")!.getAttribute("role")).toBe("table");
		const [star, name, loads, note] = [...document.querySelector("tbody tr")!.querySelectorAll("td")];
		expect(star!.dataset.stack).toBe("actions");
		expect(name!.dataset.stack).toBe("title");
		expect(name!.dataset.label).toBeUndefined();
		expect(name!.querySelector("a")?.getAttribute("href")).toBe("/x/beta");
		expect(loads!.dataset.label).toBe("Loads");
		expect(loads!.getAttribute("role")).toBe("cell");
		expect(note!.className).not.toContain("max-sm:hidden");
		const alphaNote = document.querySelectorAll("tbody tr")[1]!.querySelectorAll("td")[3]!;
		expect(alphaNote.className).toContain("max-sm:hidden");
		expect(document.querySelector("thead")!.className).toContain("max-sm:hidden");
	});

	it("shows a Sort button for phones that opens a sheet of sortable columns", async () => {
		app = mount(DataTableFixture, { target: document.body, props: { rows } });
		flushSync();
		const button = [...document.querySelectorAll("button")].find((b) => b.className.includes("sm:hidden"))!;
		expect(button.getAttribute("aria-label")).toBe("Sort: Loads, descending");
		button.click();
		flushSync();
		await tick();
		const sheetRows = [...document.querySelectorAll("[data-phone-sheet] button[aria-label^=Sort]")];
		expect(sheetRows.map((b) => b.getAttribute("aria-label"))).toEqual(["Sort by Name", "Sorted by Loads"]);
	});

	it("says whether there are no rows or the filters hid them", () => {
		app = mount(DataTableFixture, { target: document.body, props: { rows: [], total: 0 } });
		flushSync();
		expect(document.body.textContent).toContain("No skills yet.");
		unmount(app);
		app = mount(DataTableFixture, { target: document.body, props: { rows: [], total: 4 } });
		flushSync();
		expect(document.body.textContent).toContain("No skills match.");
	});
});

describe("Confirm", () => {
	it("is an alertdialog pinned to the bottom on phones, by classes", async () => {
		app = mount(ConfirmFixture, { target: document.body, props: { onconfirm: () => {} } });
		flushSync();
		await tick();
		const dialog = document.querySelector<HTMLElement>("[role=alertdialog]")!;
		expect(dialog.textContent).toContain("Remove acme/web?");
		expect(dialog.className).toContain("max-sm:bottom-[var(--keyboard-inset,0px)]");
		expect(dialog.className).toContain("max-sm:max-w-none!");
	});

	it("disables both buttons while onconfirm runs and leaves closing to the caller", async () => {
		let finish!: () => void;
		const onconfirm = vi.fn(() => new Promise<void>((r) => (finish = r)));
		const props = $state({ open: true, onconfirm });
		app = mount(ConfirmFixture, { target: document.body, props });
		flushSync();
		await tick();
		const confirm = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Yes, remove")!;
		const cancel = document.querySelector<HTMLButtonElement>("[data-confirm-cancel]")!;
		confirm.click();
		flushSync();
		expect(onconfirm).toHaveBeenCalledTimes(1);
		await tick();
		expect(confirm.disabled).toBe(true);
		expect(cancel.disabled).toBe(true);
		confirm.click();
		expect(onconfirm).toHaveBeenCalledTimes(1);
		finish();
		await tick();
		await tick();
		flushSync();
		expect(confirm.disabled).toBe(false);
		expect(props.open).toBe(true);
	});

	it("calls oncancel once when Cancel closes it", async () => {
		const oncancel = vi.fn();
		const props = $state({ open: true, onconfirm: () => {}, oncancel });
		app = mount(ConfirmFixture, { target: document.body, props });
		flushSync();
		await tick();
		document.querySelector<HTMLButtonElement>("[data-confirm-cancel]")!.click();
		flushSync();
		expect(props.open).toBe(false);
		expect(oncancel).toHaveBeenCalledTimes(1);
	});
});

describe("BottomSheet", () => {
	it("opens from state alone, with a title and a 44 px close button on phones", async () => {
		const props = $state({ open: true });
		app = mount(BottomSheetFixture, { target: document.body, props });
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-phone-sheet]")!;
		expect(sheet.dataset.side).toBe("bottom");
		expect(sheet.textContent).toContain("Sort");
		const close = sheet.querySelector<HTMLButtonElement>("[data-slot=sheet-close]")!;
		expect(close.className).toContain("max-sm:size-11");
		close.click();
		flushSync();
		expect(props.open).toBe(false);
	});
});

describe("FilterBar", () => {
	it("binds the search, clears it, and shows the count as a status", () => {
		const props = $state({ query: "ab" });
		app = mount(FilterBarFixture, { target: document.body, props });
		flushSync();
		const input = document.querySelector<HTMLInputElement>("input[type=search]")!;
		expect(input.value).toBe("ab");
		expect(input.getAttribute("aria-label")).toBe("Search skills");
		expect(document.querySelector("[role=status]")!.textContent).toBe("3 of 10");
		document.querySelector<HTMLButtonElement>("button[aria-label='Clear search']")!.click();
		flushSync();
		expect(props.query).toBe("");
		expect(document.querySelector("button[aria-label='Clear search']")).toBeNull();
	});

	it("renders the fields once inline at 640 px and wider", () => {
		app = mount(FilterBarFixture, { target: document.body, props: {} });
		flushSync();
		expect(document.querySelectorAll("#project")).toHaveLength(1);
		expect(document.body.textContent).not.toContain("Filters");
	});

	it("moves the fields behind a Filters (n) sheet on phones, with a Show n button", async () => {
		forcePhone(true);
		app = mount(FilterBarFixture, { target: document.body, props: { changed: 2 } });
		flushSync();
		expect(document.querySelectorAll("#project")).toHaveLength(0);
		const trigger = document.querySelector<HTMLButtonElement>("button[aria-label='Filters (2 changed)']")!;
		expect(trigger.textContent).toContain("Filters (2)");
		trigger.click();
		flushSync();
		await tick();
		expect(document.querySelectorAll("#project")).toHaveLength(1);
		const show = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Show 3")!;
		show.click();
		flushSync();
		await tick();
		expect(document.querySelectorAll("#project")).toHaveLength(0);
	});

	it("offers Clear filters only when something is set", () => {
		const onclear = vi.fn();
		app = mount(FilterBarFixture, { target: document.body, props: { active: true, onclear } });
		flushSync();
		[...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Clear filters")!.click();
		expect(onclear).toHaveBeenCalledTimes(1);
	});
});

describe("StarToggle", () => {
	it("flips aria-pressed, its name and the filled star, and reports the change", () => {
		const onchange = vi.fn();
		app = mount(StarToggle, { target: document.body, props: { onchange } });
		flushSync();
		const button = document.querySelector<HTMLButtonElement>("[data-slot=star-toggle]")!;
		expect(button.getAttribute("aria-pressed")).toBe("false");
		expect(button.getAttribute("aria-label")).toBe("Star");
		expect(button.querySelector("svg")!.getAttribute("class")).not.toContain("fill-current");
		button.click();
		flushSync();
		expect(onchange).toHaveBeenCalledWith(true);
		expect(button.getAttribute("aria-pressed")).toBe("true");
		expect(button.getAttribute("aria-label")).toBe("Unstar");
		expect(button.querySelector("svg")!.getAttribute("class")).toContain("fill-current");
		expect(button.className).not.toMatch(/amber|yellow/);
	});
});

describe("url-filters functions", () => {
	const defaults = { q: "", days: "30", sort: "loads:desc" };

	beforeEach(() => vi.useRealTimers());

	it("reads each key or its default, with a prefix", () => {
		const params = new URLSearchParams("q=+git+&days=&t.q=x&other=1");
		expect(readParams(params, defaults)).toEqual({ q: "git", days: "30", sort: "loads:desc" });
		expect(readParams(params, defaults, "t.")).toEqual({ q: "x", days: "30", sort: "loads:desc" });
	});

	it("writes values, leaves out defaults and keeps other params", () => {
		const params = new URLSearchParams("other=1&days=7");
		expect(writeParams(params, { q: "git", days: "30", sort: "name:asc" }, defaults)).toBe("?other=1&q=git&sort=name%3Aasc");
		expect(writeParams(new URLSearchParams(), defaults, defaults)).toBe("");
		expect(writeParams(new URLSearchParams(), { q: "x" }, { q: "" }, "t.")).toBe("?t.q=x");
	});

	it("parses and formats a key:dir sort", () => {
		expect(parseSort("loads:desc")).toEqual({ key: "loads", dir: "desc" });
		expect(parseSort("loads:sideways")).toBeNull();
		expect(parseSort(null)).toBeNull();
		expect(formatSort({ key: "name", dir: "asc" })).toBe("name:asc");
		expect(formatSort(null)).toBe("");
	});
});

describe("SHEET_ROW", () => {
	it("keeps rows 48 px with !, so a product's 44 px button rule cannot shrink them", async () => {
		const { SHEET_ROW } = await import("../lib/index.js");
		expect(SHEET_ROW.split(" ")).toContain("min-h-12!");
	});
});
