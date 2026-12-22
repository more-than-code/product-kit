// The short activity list (Product Kit hz8n).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ActivityList } from "../lib/components/activity-list/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const entries = (n: number) => Array.from({ length: n }, (_, i) => ({ text: `Entry ${i + 1}`, time: "Today" }));
const rows = () => [...document.querySelectorAll("li")];
const button = () => document.querySelector("button");
function show(props: Record<string, unknown>) {
	const p = $state({ emptyText: "No activity yet.", ...props } as Record<string, any>);
	app = mount(ActivityList as never, { target: document.body, props: p } as never);
	flushSync();
	return p;
}

describe("ActivityList", () => {
	it("shows the newest five, then the rest in place, and moves focus to the first new one", async () => {
		show({ entries: entries(8) });
		expect(rows().map((r) => r.querySelector("p")!.textContent!.trim())).toEqual(["Entry 1", "Entry 2", "Entry 3", "Entry 4", "Entry 5"]);
		expect(button()!.textContent).toBe("Show all");
		button()!.click();
		await vi.waitFor(() => expect(document.activeElement).toBe(rows()[5]));
		expect(rows()).toHaveLength(8);
		expect(button()).toBeNull();
	});

	it("has no button when everything shows, and takes the product's limit and label", () => {
		show({ entries: entries(5) });
		expect(button()).toBeNull();
		unmount(app!);
		show({ entries: entries(5), limit: 3, showAllLabel: "Everything" });
		expect(rows()).toHaveLength(3);
		expect(button()!.textContent).toBe("Everything");
	});

	it("stays open when the entries are read again", () => {
		const p = show({ entries: entries(8) });
		button()!.click();
		p.entries = entries(9);
		flushSync();
		expect(rows()).toHaveLength(9);
	});

	it("says so when there is nothing", () => {
		show({ entries: [] });
		expect(document.querySelector("ul")).toBeNull();
		expect(document.querySelector("[data-slot=activity-empty]")!.textContent).toBe("No activity yet.");
	});

	it("shows the outcome, and every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)>";
		show({ entries: [{ text: hostile, outcome: hostile, time: hostile }] });
		expect(document.querySelectorAll("img")).toHaveLength(0);
		expect(rows()[0].querySelector("p")!.textContent!.trim()).toBe(`${hostile} · ${hostile}`);
	});
});
