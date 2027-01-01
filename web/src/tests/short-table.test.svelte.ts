// DataTable's short list: the first few rows, then a button that opens the whole list.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import { firstRows } from "../lib/components/data-table/index.js";
import PagedTableFixture from "./PagedTableFixture.svelte";

let app: Record<string, unknown> | undefined;

afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	forcePhone(null);
});

type Item = { id: string; name: string; n: number };
const items = (count: number): Item[] => Array.from({ length: count }, (_, i) => ({ id: `item-${i + 1}`, name: `item ${i + 1}`, n: i + 1 }));
const rows = () => [...document.querySelectorAll<HTMLElement>("tbody > [data-slot=table-row]")];
const ids = () => rows().map((row) => Number(row.querySelector<HTMLElement>("[data-act]")!.dataset.act!.slice(5)));
const button = () => [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) => /^Show /.test(b.textContent!.trim()));
const pager = () => document.querySelector("[data-slot=pager]");

function show(props: Record<string, unknown>) {
	const p = $state({ limit: 3, ...props } as Record<string, any>);
	app = mount(PagedTableFixture as never, { target: document.body, props: p } as never);
	flushSync();
	return p;
}

describe("firstRows", () => {
	it("keeps the order, adds the kept rows once", () => {
		expect(firstRows([1, 2, 3, 4, 5, 6], 2, (n) => n === 1 || n === 5)).toEqual([1, 2, 5]);
		expect(firstRows([1, 2], 3)).toEqual([1, 2]);
	});
});

describe("DataTable limit", () => {
	it.each([true, false])("shows the first rows, then all of them, and moves focus to the first new one (phone: %s)", async (isPhone) => {
		forcePhone(isPhone);
		show({ rows: items(8) });
		expect(ids()).toEqual([1, 2, 3]);
		expect(button()!.textContent!.trim()).toBe("Show 5 more");
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[3]));
		expect(ids()).toEqual([1, 2, 3, 4, 5, 6, 7, 8]);
		expect(button()).toBeUndefined();
	});

	it("keeps a marked row in view, counts only what is hidden, and focuses the first row that was", async () => {
		show({ rows: items(8), keep: (row: Item) => row.n === 4 || row.n === 7 });
		expect(ids()).toEqual([1, 2, 3, 4, 7]);
		expect(button()!.textContent!.trim()).toBe("Show 3 more");
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[4]));
	});

	it("opens a long list on its first page, with the pager", async () => {
		show({ rows: items(25), pageSize: 10 });
		expect(pager()).toBeNull();
		expect(button()!.textContent!.trim()).toBe("Show all");
		button()!.click();
		await tick();
		expect(ids()).toHaveLength(10);
		expect(pager()).not.toBeNull();
	});

	it.each([
		["limit above the page size", { limit: 12 }],
		["as many kept rows as a page", { keep: (row: Item) => row.n <= 11 }],
	])("keeps focus in the table when the page that opens brings no new row: %s", async (_, props) => {
		show({ rows: items(25), pageSize: 10, ...props });
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[0]));
		expect(ids()).toHaveLength(10);
	});

	it("opens on the page the product set while the list was short", async () => {
		const p = show({ rows: items(25), pageSize: 10 });
		p.page = 2;
		flushSync();
		expect(ids()).toEqual([1, 2, 3]);
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[0]));
		expect(ids()[0]).toBe(11);
	});

	it("opens with Load more on a phone that has phoneMore", async () => {
		forcePhone(true);
		show({ rows: items(25), pageSize: 10, phoneMore: true });
		expect(document.querySelector("[data-slot=load-more]")).toBeNull();
		button()!.click();
		await tick();
		expect(ids()).toHaveLength(10);
		expect(document.querySelector("[data-slot=load-more]")).not.toBeNull();
	});

	it("takes the first rows of the sort, and stays open on new rows, a new sort and new filters", async () => {
		const p = show({ rows: items(8), sort: { key: "n", dir: "desc" }, resetOn: "" });
		expect(ids()).toEqual([8, 7, 6]);
		button()!.click();
		await tick();
		p.rows = items(9);
		p.sort = { key: "n", dir: "asc" };
		p.resetOn = "bug";
		flushSync();
		expect(ids()).toHaveLength(9);
		expect(button()).toBeUndefined();
	});

	it("starts open on a later page, and is off when nothing would hide or the limit is no row", () => {
		show({ rows: items(25), pageSize: 10, page: 2 });
		expect(ids()[0]).toBe(11);
		unmount(app!);
		show({ rows: items(3) });
		expect(button()).toBeUndefined();
		unmount(app!);
		show({ rows: items(8), limit: 0 });
		expect(ids()).toHaveLength(8);
		expect(button()).toBeUndefined();
	});

	it("selects only the rows on view with the header's checkbox", () => {
		show({ rows: items(8), selectable: true, selected: new Set<string>() });
		document.querySelector<HTMLElement>("thead [role=checkbox]")!.click();
		flushSync();
		expect(document.querySelectorAll("tbody [role=checkbox][aria-checked=true]")).toHaveLength(3);
		expect(document.querySelector("[data-slot=data-table-pager]")!.textContent).toContain("3");
	});

	it("skips detail rows when it moves focus", async () => {
		show({ rows: items(8), detailed: true });
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[3]));
	});

	it("leaves a table without a limit as it was", () => {
		show({ rows: items(8), limit: undefined });
		expect(ids()).toHaveLength(8);
		expect(rows()[0]!.hasAttribute("tabindex")).toBe(false);
	});
});
