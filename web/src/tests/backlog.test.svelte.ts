import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import BacklogTableFixture from "./BacklogTableFixture.svelte";
import RowFixture from "./RowFixture.svelte";
import { ThemeSwitch, createTheme } from "../lib/components/theme/index.js";

// Kit backlog fixes (Product Kit DD hmz6, n9nz, l9ev, s3lc, gee3, 9ar2, 1xst). jsdom has no layout,
// so phone sizes are checked through the `max-sm:` classes.

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const rows = [
	{ id: "a", name: "api", when: 2, owner: "", path: "/very/long/path/to/a/file" },
	{ id: "b", name: "web", when: 1, owner: "jo", path: "/b" },
];
const classes = (el: Element | null) => (el?.getAttribute("class") ?? "").split(/\s+/);
const sortButton = () => document.querySelector<HTMLButtonElement>('button[aria-label^="Sort"]');

describe("DataTable stack={false} (hmz6)", () => {
	it("still offers the phone Sort button, with the default sort on a column hidden below 640 px", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows, stack: false } });
		flushSync();
		const button = sortButton();
		expect(button).not.toBeNull();
		expect(button!.getAttribute("aria-label")).toBe("Sort: Last deployed, descending");
		expect(classes(button!.parentElement)).toContain("sm:hidden");
		button!.click();
		flushSync();
		const choices = [...document.querySelectorAll('[role="dialog"] button[aria-label^="Sort"]')].map((b) => b.getAttribute("aria-label"));
		expect(choices).toEqual(["Sort by Name", "Sorted by Last deployed"]);
	});

	it("keeps the header checkbox, not a phone Select page box, when the table does not stack", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows, stack: false, selectable: true } });
		flushSync();
		expect([...document.querySelectorAll("label")].some((l) => l.textContent?.includes("Select page"))).toBe(false);
	});
});

describe("DataTable rowOpenLabel (n9nz)", () => {
	it("names the clickable row apart from its checkbox", () => {
		app = mount(BacklogTableFixture, {
			target: document.body,
			props: { rows, selectable: true, onrowclick: vi.fn(), rowOpenLabel: (r: { name: string }) => `Open ${r.name}` },
		});
		flushSync();
		const row = document.querySelector('tbody tr[tabindex="0"]')!;
		expect(row.getAttribute("aria-label")).toBe("Open api");
		expect(row.querySelector("[aria-label='Select api']")).not.toBeNull();
	});

	it("falls back to rowLabel for the row", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows, onrowclick: vi.fn() } });
		flushSync();
		expect(document.querySelector('tbody tr[tabindex="0"]')!.getAttribute("aria-label")).toBe("api");
	});
});

describe("DataTable stacked cells", () => {
	const cellOf = (selector: string) => document.querySelector(selector)!.closest("td");
	/** The stacked link variant: every link but a Badge. */
	const LINK = "max-sm:[&_a:not([data-slot=badge])]";

	it("gives links in the title and fields a 44 px tap height (l9ev)", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows } });
		flushSync();
		const title = cellOf('a[href="/x/a"]');
		expect(title!.getAttribute("data-stack")).toBe("title");
		for (const c of ["inline-flex", "min-h-11", "items-center"]) expect(classes(title)).toContain(`${LINK}:${c}`);
		expect(classes(cellOf("[data-path=a]"))).toContain(`${LINK}:min-h-11`);
	});

	it("leaves a Badge link its pill height (i1dp)", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows } });
		flushSync();
		const c = classes(cellOf('a[href="/x/a"]'));
		expect(c.filter((k) => k.startsWith("max-sm:[&_a]:"))).toEqual([]);
		for (const k of ["inline-flex", "min-h-11", "items-center"]) expect(c).toContain(`${LINK}:${k}`);
	});

	it("keeps an interactive field whose value is blank, and still hides a plain blank one (s3lc)", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows: [{ ...rows[0], path: "" }] } });
		flushSync();
		expect(classes(cellOf("[data-owner=a]"))).not.toContain("max-sm:hidden");
		expect(classes(cellOf("[data-path=a]"))).toContain("max-sm:hidden");
	});

	it("lets truncated text wrap when rows stack (gee3)", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows } });
		flushSync();
		const c = classes(cellOf("[data-path=a]"));
		for (const k of ["max-sm:[&_.truncate]:whitespace-normal", "max-sm:[&_.truncate]:overflow-visible", "max-sm:[&_.truncate]:[overflow-wrap:anywhere]"]) {
			expect(c).toContain(k);
		}
	});

	it("adds none of the stacked classes with stack={false}", () => {
		app = mount(BacklogTableFixture, { target: document.body, props: { rows, stack: false } });
		flushSync();
		expect(classes(cellOf('a[href="/x/a"]'))).not.toContain(`${LINK}:min-h-11`);
	});
});

describe("RowAction disabled (9ar2)", () => {
	it("does not pass a click on a disabled action to the row", () => {
		const onrowclick = vi.fn();
		const onaction = vi.fn();
		app = mount(BacklogTableFixture, { target: document.body, props: { rows, onrowclick, onaction } });
		flushSync();
		const button = document.querySelector<HTMLButtonElement>('button[aria-label="Edit api"]')!;
		expect(button.disabled).toBe(true);
		(button.parentElement as HTMLElement).click();
		expect(onrowclick).not.toHaveBeenCalled();
		expect(onaction).not.toHaveBeenCalled();
	});

	it("an enabled action still runs without clicking the row", () => {
		const onrow = vi.fn();
		const onaction = vi.fn();
		app = mount(RowFixture, { target: document.body, props: { items: [], onrow, onaction } });
		document.querySelector<HTMLButtonElement>('button[aria-label="Edit api"]')!.click();
		expect(onaction).toHaveBeenCalledOnce();
		expect(onrow).not.toHaveBeenCalled();
	});
});

describe("ThemeSwitch on phones (1xst)", () => {
	it("makes each choice 44 x 44 px below 640 px", () => {
		const cleanup = $effect.root(() => {
			const theme = createTheme({ key: "b.theme" });
			app = mount(ThemeSwitch, { target: document.body, props: { theme } });
		});
		flushSync();
		const items = [...document.querySelectorAll("[data-slot=theme-switch] button")];
		expect(items).toHaveLength(3);
		for (const item of items) {
			expect(classes(item)).toContain("max-sm:min-h-11");
			expect(classes(item)).toContain("max-sm:min-w-11");
		}
		cleanup();
	});
});
