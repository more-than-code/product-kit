import { readFileSync } from "node:fs";
import { join } from "node:path";
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import {
	pageRows,
	pageState,
	rangeLabel,
	searchRows,
	setPage,
	toggleKey,
	type Column,
} from "../lib/components/data-table/index.js";
import {
	ThemeSwitch,
	applyTheme,
	createTheme,
	parseTheme,
	resolveDark,
} from "../lib/components/theme/index.js";
import PagedTableFixture from "./PagedTableFixture.svelte";

let app: Record<string, unknown> | undefined;
let systemDark = false;
const mediaListeners: Array<() => void> = [];

beforeAll(() => {
	window.matchMedia = ((media: string) => ({
		get matches() {
			return media.includes("prefers-color-scheme: dark") ? systemDark : false;
		},
		media,
		addEventListener(_: string, fn: () => void) {
			mediaListeners.push(fn);
		},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

type Item = { id: string; name: string; n: number };
const items = (count: number, prefix = "item"): Item[] =>
	Array.from({ length: count }, (_, i) => ({ id: `${prefix}-${i + 1}`, name: `${prefix} ${i + 1}`, n: i + 1 }));

function bodyRows(): HTMLElement[] {
	return [...document.querySelectorAll<HTMLElement>("tbody tr")];
}
function range(): string | undefined {
	return document.querySelector("[data-slot=pager-range]")?.textContent ?? undefined;
}
function button(label: string): HTMLButtonElement {
	return document.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
}

describe("DataTable search, paging and selection functions", () => {
	type Row = { title: string; status: string; tags: string };
	const columns: Column<Row>[] = [
		{ key: "title", label: "Title", value: (r) => r.title },
		{ key: "status", label: "Status", value: (r) => r.status, searchValue: (r) => `status ${r.status}` },
		{ key: "hidden", label: "Hidden", value: (r) => r.tags, searchable: false },
	];
	const rows: Row[] = [
		{ title: "Login button broken", status: "open", tags: "secret" },
		{ title: "Logout slow", status: "resolved", tags: "x" },
	];

	it("searchRows keeps rows that contain every word, case-insensitive, in any column", () => {
		expect(searchRows(rows, columns, "  LOG  button ").map((r) => r.title)).toEqual(["Login button broken"]);
		expect(searchRows(rows, columns, "status resolved").map((r) => r.title)).toEqual(["Logout slow"]);
		expect(searchRows(rows, columns, "secret")).toEqual([]);
		expect(searchRows(rows, columns, "secret", (r) => r.tags).map((r) => r.title)).toEqual(["Login button broken"]);
		expect(searchRows(rows, columns, "   ")).toEqual(rows);
	});

	it("pageRows counts pages from 1 and clamps the page", () => {
		const list = items(57);
		expect(pageRows(list, 2, 20).rows.map((r) => r.n)).toEqual(list.slice(20, 40).map((r) => r.n));
		expect(pageRows(list, 9, 20)).toMatchObject({ page: 3, pages: 3 });
		expect(pageRows(list, 0, 20).page).toBe(1);
		expect(pageRows([], 3, 20)).toMatchObject({ rows: [], page: 1, pages: 1 });
	});

	it("rangeLabel says which rows show", () => {
		expect(rangeLabel(57, 2, 20)).toBe("21–40 of 57");
		expect(rangeLabel(57, 3, 20)).toBe("41–57 of 57");
		expect(rangeLabel(0, 1, 20)).toBe("0 of 0");
	});

	it("selection is kept by key across pages", () => {
		let selected = toggleKey(new Set(), "a");
		expect([...selected]).toEqual(["a"]);
		expect(pageState(selected, ["a", "b"])).toBe("some");
		selected = setPage(selected, ["b", "c"], true);
		expect(pageState(selected, ["b", "c"])).toBe("all");
		selected = setPage(selected, ["b", "c"], false);
		expect([...selected]).toEqual(["a"]);
		expect(pageState(selected, ["b"])).toBe("none");
		expect(pageState(selected, [])).toBe("none");
		expect([...toggleKey(selected, "a")]).toEqual([]);
	});
});

describe("DataTable paging", () => {
	it("shows one page with a pager, and moves between pages", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(25), pageSize: 10 } });
		flushSync();
		expect(bodyRows()).toHaveLength(10);
		expect(range()).toBe("1–10 of 25");
		expect(button("Previous page").disabled).toBe(true);
		button("Next page").click();
		flushSync();
		expect(range()).toBe("11–20 of 25");
		expect(bodyRows()[0].textContent).toContain("item 11");
		button("Next page").click();
		flushSync();
		expect(range()).toBe("21–25 of 25");
		expect(button("Next page").disabled).toBe(true);
	});

	it("has no pager while every row fits, and no paging without a page size", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(10), pageSize: 10 } });
		flushSync();
		expect(document.querySelector("[data-slot=data-table-pager]")).toBeNull();
		unmount(app);
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(60) } });
		flushSync();
		expect(bodyRows()).toHaveLength(60);
		expect(document.querySelector("[data-slot=data-table-pager]")).toBeNull();
	});

	it("keeps the page when only the rows change (a refresh), clamping it into range", () => {
		const props = $state({ rows: items(25), pageSize: 10, page: 2 });
		app = mount(PagedTableFixture, { target: document.body, props });
		flushSync();
		expect(range()).toBe("11–20 of 25");
		props.rows = [...items(25), { id: "new", name: "new", n: 99 }];
		flushSync();
		expect(props.page).toBe(2);
		expect(range()).toBe("11–20 of 26");
		props.rows = items(25, "other");
		flushSync();
		expect(props.page).toBe(2);
		props.page = 9;
		flushSync();
		expect(range()).toBe("21–25 of 25");
		props.rows = items(5);
		flushSync();
		expect(range()).toBe(undefined); // one page: no pager
		expect(bodyRows()).toHaveLength(5);
	});

	it("starts again at 1 on a new sort, page size or resetOn", () => {
		const props = $state({
			rows: items(60),
			pageSize: 10,
			page: 3,
			sort: null as { key: string; dir: "asc" | "desc" } | null,
			resetOn: ["", "open"] as unknown,
		});
		app = mount(PagedTableFixture, { target: document.body, props });
		flushSync();
		expect(range()).toBe("21–30 of 60");
		props.resetOn = ["", "open"]; // equal value: no reset
		flushSync();
		expect(props.page).toBe(3);
		props.resetOn = ["bug", "open"];
		flushSync();
		expect(props.page).toBe(1);
		props.page = 2;
		flushSync();
		props.sort = { key: "n", dir: "desc" };
		flushSync();
		expect(props.page).toBe(1);
		props.page = 2;
		flushSync();
		props.pageSize = 20;
		flushSync();
		expect(props.page).toBe(1);
	});

	it("gives a stacked row's checkbox a 44 px target on phones", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(2), selectable: true } });
		flushSync();
		const label = bodyRows()[0].querySelector("td label")!;
		expect(label.className).toContain("max-sm:size-11");
		const page = [...document.querySelectorAll("label")].find((l) => l.textContent?.includes("Select page"))!;
		expect(page.className).toContain("min-h-11");
		expect(page.querySelector("button[role=checkbox]")).not.toBeNull();
	});

	it("keeps a page from the URL while the rows are still loading", () => {
		const props = $state({ rows: [] as Item[], pageSize: 10, page: 2 });
		app = mount(PagedTableFixture, { target: document.body, props });
		flushSync();
		props.rows = items(25);
		flushSync();
		expect(props.page).toBe(2);
		expect(range()).toBe("11–20 of 25");
	});

	it("offers Rows per page when pageSizes is given, defaulting to the first", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(25), pageSizes: [10, 20, 50] } });
		flushSync();
		expect(bodyRows()).toHaveLength(10);
		expect(document.querySelector("[aria-label='Rows per page']")?.textContent).toContain("10");
	});
});

describe("DataTable selection and row click", () => {
	it("selects rows by key, and the header checkbox selects the page", () => {
		const props = $state({ rows: items(15), pageSize: 10, selectable: true, selected: new Set<string>() });
		app = mount(PagedTableFixture, { target: document.body, props });
		flushSync();
		button("Select Open item 2").click();
		flushSync();
		expect([...props.selected]).toEqual(["item-2"]);
		expect(bodyRows()[1].dataset.state).toBe("selected");
		expect(button("Select all rows on this page").getAttribute("data-state")).toBe("indeterminate");
		button("Select all rows on this page").click();
		flushSync();
		expect(props.selected.size).toBe(10);
		button("Next page").click();
		flushSync();
		button("Select all rows on this page").click();
		flushSync();
		expect(props.selected.size).toBe(15);
		expect(document.body.textContent).toContain("15 selected");
	});

	it("opens a row on click, Enter and Space, but not from an interactive cell or the checkbox", () => {
		const onrowclick = vi.fn();
		app = mount(PagedTableFixture, {
			target: document.body,
			props: { rows: items(3), selectable: true, onrowclick, activeKey: "item-2" },
		});
		flushSync();
		const [first, second] = bodyRows();
		expect(first.getAttribute("tabindex")).toBe("0");
		expect(first.getAttribute("aria-label")).toBe("Open item 1");
		expect(second.getAttribute("aria-current")).toBe("true");
		first.click();
		first.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
		first.dispatchEvent(new KeyboardEvent("keydown", { key: " ", bubbles: true }));
		first.dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true }));
		expect(onrowclick).toHaveBeenCalledTimes(3);
		expect(onrowclick.mock.calls[0][0].id).toBe("item-1");
		document.querySelector<HTMLButtonElement>("[data-act=item-1]")!.click();
		button("Select Open item 1").click();
		expect(onrowclick).toHaveBeenCalledTimes(3);
	});

	it("rows without onrowclick are not focusable", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(2) } });
		flushSync();
		expect(bodyRows()[0].hasAttribute("tabindex")).toBe(false);
	});
});

describe("DataTable stack and empty", () => {
	it("stack={false} keeps the table layout on phones", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(2), stack: false } });
		flushSync();
		expect(document.querySelector("table")!.className).not.toContain("max-sm:");
		expect(document.querySelector("thead")!.className).not.toContain("max-sm:hidden");
		expect(document.querySelector("[data-stack]")).toBeNull();
		unmount(app);
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(2) } });
		flushSync();
		expect(document.querySelector("thead")!.className).toContain("max-sm:hidden");
	});

	it("empty may be a snippet", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: [], emptySnippet: true } });
		flushSync();
		const empty = document.querySelector("[data-slot=data-table-empty]")!;
		expect(empty.textContent).toContain("Nothing yet.");
		expect(empty.querySelector("a")?.getAttribute("href")).toBe("/new");
	});
});

describe("theme", () => {
	const root = document.documentElement;
	beforeEach(() => {
		localStorage.clear();
		root.className = "";
		root.style.colorScheme = "";
		systemDark = false;
		mediaListeners.length = 0;
	});

	it("parseTheme allows light and dark in any case, anything else is system", () => {
		expect(parseTheme(" LIGHT ")).toBe("light");
		expect(parseTheme("dark")).toBe("dark");
		expect(parseTheme("system")).toBe("system");
		expect(parseTheme("blue")).toBe("system");
		expect(parseTheme(null)).toBe("system");
	});

	it("resolveDark and applyTheme set the class and color-scheme", () => {
		expect(resolveDark("system", true)).toBe(true);
		expect(resolveDark("light", true)).toBe(false);
		expect(resolveDark("dark", false)).toBe(true);
		applyTheme(root, "dark", false);
		expect(root.classList.contains("dark")).toBe(true);
		expect(root.style.colorScheme).toBe("dark");
		applyTheme(root, "system", false);
		expect(root.classList.contains("dark")).toBe(false);
		expect(root.style.colorScheme).toBe("light");
	});

	it("createTheme reads, applies and saves the choice, and follows the system while it is system", () => {
		localStorage.setItem("p.theme", "dark");
		const cleanup = $effect.root(() => {
			const theme = createTheme({ key: "p.theme" });
			expect(theme.choice).toBe("dark");
			expect(root.classList.contains("dark")).toBe(true);
			theme.set("system");
			expect(localStorage.getItem("p.theme")).toBe("system");
			expect(root.classList.contains("dark")).toBe(false);
			systemDark = true;
			mediaListeners.forEach((fn) => fn());
			expect(root.classList.contains("dark")).toBe(true);
			theme.set("light");
			mediaListeners.forEach((fn) => fn());
			expect(root.classList.contains("dark")).toBe(false);
			expect(root.style.colorScheme).toBe("light");
		});
		cleanup();
	});

	it("theme-init.js applies the saved choice under the key its tag names", () => {
		const source = readFileSync(join(process.cwd(), "src/lib/components/theme/theme-init.js"), "utf8");
		const run = (key: string | null) => {
			const doc = {
				documentElement: root,
				currentScript: { getAttribute: (name: string) => (name === "data-key" ? key : null) },
			};
			new Function("document", "localStorage", "window", source)(doc, localStorage, window);
		};
		localStorage.setItem("example.colorMode", " Dark ");
		run("example.colorMode");
		expect(root.classList.contains("dark")).toBe(true);
		expect(root.style.colorScheme).toBe("dark");
		localStorage.setItem("example.colorMode", "light");
		systemDark = true;
		run("example.colorMode");
		expect(root.classList.contains("dark")).toBe(false);
		run(null);
		expect(root.classList.contains("dark")).toBe(true);
	});

	it("ThemeSwitch shows three choices and sets the theme", () => {
		const cleanup = $effect.root(() => {
			const theme = createTheme({ key: "p.theme" });
			app = mount(ThemeSwitch, { target: document.body, props: { theme, labels: { dark: "Night" } } });
		});
		flushSync();
		const items = [...document.querySelectorAll<HTMLButtonElement>("[data-slot=theme-switch] button")];
		expect(items.map((b) => b.getAttribute("aria-label"))).toEqual(["System", "Light", "Night"]);
		expect(items[0].getAttribute("aria-current")).toBe("true");
		items[2].click();
		flushSync();
		expect(localStorage.getItem("p.theme")).toBe("dark");
		expect(root.classList.contains("dark")).toBe(true);
		expect(items[2].getAttribute("aria-current")).toBe("true");
		// Pressing the current choice again keeps it pressed.
		items[2].click();
		flushSync();
		expect(items[2].getAttribute("data-state")).toBe("on");
		expect(items[2].getAttribute("aria-checked")).toBe("true");
		expect(localStorage.getItem("p.theme")).toBe("dark");
		cleanup();
	});
});
