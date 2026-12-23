// Bar list (DD 1q5v): a few named values, one thin bar each on a scale the caller gives.
import { mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { BarList, type BarListItem } from "../lib/components/bar-list/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

function show(items: BarListItem[], max = 10, rest: Record<string, unknown> = {}) {
	app = mount(BarList as never, { target: document.body, props: { items, max, ...rest } } as never);
	return [...document.querySelectorAll<HTMLElement>("[data-slot=bar-list-item]")];
}
const slot = (row: HTMLElement, name: string) => row.querySelector<HTMLElement>(`[data-slot=bar-list-${name}]`);

describe("BarList", () => {
	it("is one named list, in the order given", () => {
		show([{ name: "Spelling", value: 2, amount: 2 }, { name: "Grammar", value: 9, amount: 9 }], 10, { "aria-label": "Slips", class: "gap-6" });
		const list = document.querySelector("ul")!;
		expect(list.getAttribute("aria-label")).toBe("Slips");
		expect(list.className).toContain("gap-6");
		expect([...list.children].map((li) => slot(li as HTMLElement, "name")!.textContent)).toEqual(["Spelling", "Grammar"]);
	});

	it("shows the value as text and hides the bar from screen readers", () => {
		const [row] = show([{ name: "Grammar", value: "9 slips", amount: 9 }]);
		expect(slot(row, "value")!.textContent).toBe("9 slips");
		expect(slot(row, "track")!.getAttribute("aria-hidden")).toBe("true");
		expect(slot(row, "bar")!.style.width).toBe("90%");
	});

	it("keeps every bar inside its track", () => {
		const rows = show([
			{ name: "Over", value: 14, amount: 14 },
			{ name: "Zero", value: 0, amount: 0 },
			{ name: "Below", value: -3, amount: -3 },
			{ name: "Not a number", value: "?", amount: Number.NaN },
		]);
		expect(slot(rows[0], "bar")!.style.width).toBe("100%");
		for (const row of rows.slice(1)) expect(slot(row, "bar")).toBeNull();
	});

	it("fills nothing when the scale is zero", () => {
		const [row] = show([{ name: "Grammar", value: 0, amount: 0 }], 0);
		expect(slot(row, "bar")).toBeNull();
	});

	it("tells a row with too little data from a zero", () => {
		const rows = show([
			{ name: "Spelling", value: "Not enough writing yet" },
			{ name: "Grammar", value: "Not yet", amount: null },
			{ name: "Word choice", value: 0, amount: 0 },
		]);
		for (const row of rows.slice(0, 2)) {
			expect(slot(row, "bar")).toBeNull();
			expect(slot(row, "track")!.className).toContain("border-dashed");
		}
		expect(slot(rows[0], "value")!.textContent).toBe("Not enough writing yet");
		expect(slot(rows[2], "track")!.className).not.toContain("border-dashed");
	});

	it("shows the note and the tag only when given", () => {
		const rows = show([
			{ name: "Grammar", value: 9, amount: 9, note: "Getting better", tag: "Most slips" },
			{ name: "Spelling", value: 2, amount: 2, tag: "Fewest slips" },
			{ name: "Word choice", value: 4, amount: 4 },
		]);
		expect(slot(rows[0], "note")!.textContent).toBe("Getting better");
		expect(slot(rows[0], "tag")!.textContent).toBe("Most slips");
		expect(slot(rows[1], "note")).toBeNull();
		expect(slot(rows[1], "tag")!.className).toContain("ms-auto");
		expect(rows[2].children).toHaveLength(2);
	});

	it("marks one row with a tone, on its bar and its tag", () => {
		const rows = show([
			{ name: "Grammar", value: 9, amount: 9, tag: "Most slips", tone: "warning" },
			{ name: "Spelling", value: 2, amount: 2, tag: "Fewest slips" },
		]);
		expect(slot(rows[0], "bar")!.className).toContain("bg-warning");
		expect(slot(rows[0], "tag")!.className).toContain("text-warning");
		expect(slot(rows[1], "bar")!.className).toContain("bg-primary");
		expect(slot(rows[1], "tag")!.className).not.toContain("text-warning");
	});
});
