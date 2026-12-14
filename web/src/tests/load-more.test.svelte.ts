// DataTable's Load more on phones (DD 2n1r) and the LoadMore piece.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import { LoadMore } from "../lib/components/pager/index.js";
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
const bodyRows = () => document.querySelectorAll("tbody tr").length;
const moreText = () => document.querySelector("[data-slot=load-more-text]")?.textContent?.trim();
const moreButton = () => document.querySelector<HTMLButtonElement>("[data-slot=load-more] button");
const pager = () => document.querySelector("[data-slot=pager]");

describe("DataTable phoneMore", () => {
	it("grows by a page a tap on a phone, then drops the button and keeps focus on the line", async () => {
		forcePhone(true);
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(25), pageSize: 10, phoneMore: true } });
		flushSync();
		expect(bodyRows()).toBe(10);
		expect(moreText()).toBe("10 of 25");
		expect(pager()).toBeNull();
		expect(moreButton()?.textContent?.trim()).toBe("Load more");
		moreButton()!.click();
		flushSync();
		expect(bodyRows()).toBe(20);
		expect(moreText()).toBe("20 of 25");
		moreButton()!.click();
		await tick();
		expect(bodyRows()).toBe(25);
		expect(moreText()).toBe("25 of 25");
		expect(moreButton()).toBeNull();
		expect(document.activeElement?.getAttribute("data-slot")).toBe("load-more-text");
	});

	it("goes back to one page on a new sort, page size or resetOn", () => {
		forcePhone(true);
		const props = $state({
			rows: items(60),
			pageSize: 10,
			phoneMore: true,
			sort: null as { key: string; dir: "asc" | "desc" } | null,
			resetOn: "" as unknown,
		});
		app = mount(PagedTableFixture, { target: document.body, props });
		flushSync();
		const grow = () => {
			moreButton()!.click();
			flushSync();
			expect(bodyRows()).toBe(props.pageSize * 2);
		};
		grow();
		props.resetOn = "bug";
		flushSync();
		expect(bodyRows()).toBe(10);
		grow();
		props.sort = { key: "n", dir: "desc" };
		flushSync();
		expect(bodyRows()).toBe(10);
		grow();
		props.pageSize = 20;
		flushSync();
		expect(bodyRows()).toBe(20);
		props.rows = items(61); // new rows alone keep what is shown
		flushSync();
		grow();
		props.rows = items(62);
		flushSync();
		expect(bodyRows()).toBe(40);
	});

	it("keeps the pager on wide screens and without phoneMore, and shows nothing when one page holds every row", () => {
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(25), pageSize: 10, phoneMore: true } });
		flushSync();
		expect(pager()).not.toBeNull();
		expect(document.querySelector("[data-slot=load-more]")).toBeNull();
		unmount(app);
		forcePhone(true);
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(25), pageSize: 10 } });
		flushSync();
		expect(pager()).not.toBeNull();
		expect(document.querySelector("[data-slot=load-more]")).toBeNull();
		unmount(app);
		app = mount(PagedTableFixture, { target: document.body, props: { rows: items(10), pageSize: 10, phoneMore: true } });
		flushSync();
		expect(bodyRows()).toBe(10);
		expect(document.querySelector("[data-slot=load-more]")).toBeNull();
	});

	it("takes its words as props", () => {
		forcePhone(true);
		app = mount(PagedTableFixture, {
			target: document.body,
			props: { rows: items(25), pageSize: 10, phoneMore: true, moreLabel: "Mehr laden", moreText: (s: number, c: number) => `${s} von ${c} Skills` },
		});
		flushSync();
		expect(moreText()).toBe("10 von 25 Skills");
		expect(moreButton()?.textContent?.trim()).toBe("Mehr laden");
	});
});

describe("LoadMore", () => {
	it("calls onmore and announces the line", () => {
		const onmore = vi.fn();
		app = mount(LoadMore, { target: document.body, props: { count: 57, shown: 25, onmore } });
		flushSync();
		expect(moreText()).toBe("25 of 57");
		expect(document.querySelector("[data-slot=load-more-text]")?.getAttribute("aria-live")).toBe("polite");
		moreButton()!.click();
		expect(onmore).toHaveBeenCalledOnce();
	});
});
