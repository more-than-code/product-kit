import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import { detailSpans, rowClickToggles } from "../lib/components/data-table/index.js";
import DetailTableFixture from "./DetailTableFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	forcePhone(null);
	document.body.innerHTML = "";
});

type Item = { id: string; name: string; kind: string };
const rows: Item[] = [
	{ id: "a", name: "alpha", kind: "service" },
	{ id: "b", name: "beta", kind: "none" },
	{ id: "c", name: "gamma", kind: "job" },
];

function arrow(name: string): HTMLButtonElement {
	return document.querySelector<HTMLButtonElement>(`button[aria-label="Services of ${name}"]`)!;
}
function detailRows(): HTMLElement[] {
	return [...document.querySelectorAll<HTMLElement>("[data-slot=data-table-detail]")];
}
function entryRow(id: string): HTMLElement {
	return document.querySelector<HTMLElement>(`button[data-act="${id}"]`)!.closest("tr")!;
}

describe("detail row functions", () => {
	it("rowClickToggles ignores controls and text selections", () => {
		const cell = document.createElement("td");
		const btn = document.createElement("button");
		const marked = document.createElement("span");
		marked.setAttribute("data-no-row-toggle", "");
		cell.append(btn, marked);
		expect(rowClickToggles(cell)).toBe(true);
		expect(rowClickToggles(btn)).toBe(false);
		expect(rowClickToggles(marked)).toBe(false);
		expect(rowClickToggles(cell, { isCollapsed: false })).toBe(false);
		expect(rowClickToggles(null)).toBe(false);
	});

	it("detailSpans adds a phone span only when a column hides below 640 px", () => {
		expect(detailSpans([{}, {}, {}])).toEqual({ wide: 3, narrow: null });
		expect(detailSpans([{}, { hideBelowSm: true }, {}])).toEqual({ wide: 3, narrow: 2 });
	});
});

describe("DataTable detail rows", () => {
	it("renders closed detail rows, hidden, named by the arrow's aria-controls; none for rows that cannot expand", () => {
		app = mount(DetailTableFixture, { target: document.body, props: { rows } });
		flushSync();
		expect(detailRows()).toHaveLength(2);
		const toggle = arrow("alpha");
		expect(toggle.getAttribute("aria-expanded")).toBe("false");
		const target = document.getElementById(toggle.getAttribute("aria-controls")!)!;
		expect(target.dataset.slot).toBe("data-table-detail");
		expect(target.hidden).toBe(true);
		expect(target.querySelector("[data-detail-of]")).toBeNull();
		expect(arrow("beta")).toBeNull();
		expect(entryRow("b").dataset.expanded).toBeUndefined();
	});

	it("opens and closes from the arrow, binding expanded", () => {
		const props = $state({ rows, expanded: new Set<string>() });
		app = mount(DetailTableFixture, { target: document.body, props });
		arrow("alpha").click();
		flushSync();
		expect([...props.expanded]).toEqual(["a"]);
		expect(arrow("alpha").getAttribute("aria-expanded")).toBe("true");
		const target = document.getElementById(arrow("alpha").getAttribute("aria-controls")!)!;
		expect(target.hidden).toBe(false);
		expect(target.querySelector("[data-detail-of=a]")?.textContent).toBe("Services of alpha");
		expect(entryRow("a").dataset.expanded).toBe("true");
		arrow("alpha").click();
		flushSync();
		expect(props.expanded.size).toBe(0);
		expect(target.hidden).toBe(true);
		expect(target.querySelector("[data-detail-of]")).toBeNull();
	});

	it("a click on the row background toggles; a click on a control in it does not", () => {
		const props = $state({ rows, expanded: new Set<string>() });
		app = mount(DetailTableFixture, { target: document.body, props });
		entryRow("c").querySelector("td:nth-child(2)")!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
		flushSync();
		expect([...props.expanded]).toEqual(["c"]);
		document.querySelector<HTMLButtonElement>('button[data-act="c"]')!.click();
		flushSync();
		expect([...props.expanded]).toEqual(["c"]);
		// A row with no detail does nothing.
		entryRow("b").querySelector("td:nth-child(2)")!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
		flushSync();
		expect([...props.expanded]).toEqual(["c"]);
	});

	it("with ontoggle the page keeps the open rows: the table only asks", () => {
		const ontoggle = vi.fn();
		const props = $state({ rows, expanded: new Set<string>(["a"]), ontoggle });
		app = mount(DetailTableFixture, { target: document.body, props });
		arrow("alpha").click();
		arrow("gamma").click();
		flushSync();
		expect(ontoggle.mock.calls.map(([row, open]) => [row.id, open])).toEqual([
			["a", false],
			["c", true],
		]);
		expect([...props.expanded]).toEqual(["a"]);
		expect(arrow("alpha").getAttribute("aria-expanded")).toBe("true");
		props.expanded = new Set(["c"]);
		flushSync();
		expect(arrow("alpha").getAttribute("aria-expanded")).toBe("false");
		expect(arrow("gamma").getAttribute("aria-expanded")).toBe("true");
	});

	it("onrowclick wins over the row toggle; the arrow still toggles", () => {
		const onrowclick = vi.fn();
		const props = $state({ rows, expanded: new Set<string>(), onrowclick });
		app = mount(DetailTableFixture, { target: document.body, props });
		entryRow("a").click();
		flushSync();
		expect(onrowclick).toHaveBeenCalledTimes(1);
		expect(props.expanded.size).toBe(0);
		arrow("alpha").click();
		flushSync();
		expect(onrowclick).toHaveBeenCalledTimes(1);
		expect([...props.expanded]).toEqual(["a"]);
	});

	it("spans the detail under the leading cells and across every column", () => {
		app = mount(DetailTableFixture, { target: document.body, props: { rows, selectable: true, expanded: new Set(["a"]) } });
		flushSync();
		const cells = [...detailRows()[0].children] as HTMLTableCellElement[];
		expect(cells.map((c) => c.colSpan)).toEqual([2, 3]);
		expect(document.querySelectorAll("thead th")).toHaveLength(5);
		expect(entryRow("a").children).toHaveLength(5);
	});

	it("with columns hidden below 640 px, renders the detail in the cell for the layout on view", () => {
		app = mount(DetailTableFixture, {
			target: document.body,
			props: { rows, stack: false, hideKind: true, expanded: new Set(["a"]) },
		});
		flushSync();
		let cells = [...detailRows()[0].children] as HTMLTableCellElement[];
		expect(cells.map((c) => c.colSpan)).toEqual([1, 3, 2]);
		expect(cells[1].querySelector("[data-detail-of=a]")).not.toBeNull();
		expect(cells[2].querySelector("[data-detail-of=a]")).toBeNull();
		unmount(app!);
		document.body.innerHTML = "";
		forcePhone(true);
		app = mount(DetailTableFixture, {
			target: document.body,
			props: { rows, stack: false, hideKind: true, expanded: new Set(["a"]) },
		});
		flushSync();
		cells = [...detailRows()[0].children] as HTMLTableCellElement[];
		expect(cells[1].querySelector("[data-detail-of=a]")).toBeNull();
		expect(cells[2].querySelector("[data-detail-of=a]")).not.toBeNull();
	});

	it("pages count entry rows only, and keep the open rows across pages", () => {
		const props = $state({ rows, expanded: new Set<string>(["a"]), pageSize: 2 });
		app = mount(DetailTableFixture, { target: document.body, props });
		flushSync();
		expect(document.querySelector("[data-slot=data-table-range]")?.textContent).toBe("1–2 of 3");
		expect(document.querySelectorAll("tbody tr:not([data-slot=data-table-detail])")).toHaveLength(2);
	});
});
