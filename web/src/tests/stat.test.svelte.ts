// Stat row (DD 1zpj): labelled totals, 2 columns on a phone, `columns` from 640 px up.
import { mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import StatFixture from "./StatFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

describe("StatRow and Stat", () => {
	it("is one description list of label and value pairs", () => {
		app = mount(StatFixture, { target: document.body, props: {} });
		const row = document.querySelector<HTMLElement>("dl[data-slot=stat-row]")!;
		expect(row.getAttribute("aria-label")).toBe("Totals");
		const labels = [...row.querySelectorAll("dt")].map((d) => d.textContent?.trim());
		expect(labels).toEqual(["Sessions", "Spend", "With no skill loaded"]);
		const values = [...row.querySelectorAll("[data-slot=stat-value]")];
		expect(values.map((v) => v.tagName)).toEqual(["DD", "DD", "DD"]);
		expect(values[0].textContent?.trim()).toBe("1204");
		expect(values[0].className).toContain("tabular-nums");
	});

	it("is 2 columns on a phone and 4 from 640 px by default", () => {
		app = mount(StatFixture, { target: document.body, props: {} });
		const row = document.querySelector<HTMLElement>("[data-slot=stat-row]")!;
		expect(row.className).toContain("grid-cols-2");
		expect(row.className).toContain("sm:grid-cols-4");
	});

	it("takes 3 columns from 640 px", () => {
		app = mount(StatFixture, { target: document.body, props: { columns: 3 } });
		const row = document.querySelector<HTMLElement>("[data-slot=stat-row]")!;
		expect(row.className).toContain("sm:grid-cols-3");
		expect(row.className).not.toContain("sm:grid-cols-4");
	});

	it("shows a hint line only when given, as text or a snippet", () => {
		app = mount(StatFixture, { target: document.body, props: {} });
		const stats = [...document.querySelectorAll("[data-slot=stat]")];
		expect(stats[0].querySelector("[data-slot=stat-hint]")).toBeNull();
		expect(stats[1].querySelector("[data-slot=stat-hint]")?.textContent?.trim()).toBe("3 turns unpriced");
		expect(stats[2].querySelector("[data-testid=rich]")?.closest("[data-slot=stat-value]")).not.toBeNull();
		expect(stats[2].querySelector("[data-testid=rich-hint]")?.closest("[data-slot=stat-hint]")).not.toBeNull();
	});
});
