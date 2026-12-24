// The Refresh button (Product Kit b0ti). Widths, the 44 px and reduced motion were checked in a browser (the PR has the pictures).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import RefreshButtonFixture from "./RefreshButtonFixture.svelte";

let app: Record<string, unknown> | undefined;

beforeEach(() => {
	vi.useFakeTimers();
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.restoreAllMocks();
});

/** A read the test ends itself. */
function read() {
	let end!: (value?: unknown) => void;
	let fail!: (error: Error) => void;
	const onrefresh = vi.fn(() => new Promise((resolve, reject) => ((end = resolve), (fail = reject))));
	return { onrefresh, end: (value?: unknown) => end(value), fail: () => fail(new Error("offline")) };
}
const show = (props: Record<string, unknown>) => {
	app = mount(RefreshButtonFixture, { target: document.body, props } as never);
	flushSync();
};
const button = () => document.querySelector<HTMLButtonElement>("[data-slot=page-header] button")!;
/** The button's name: its text without what a screen reader skips. */
const name = () => {
	const copy = button().cloneNode(true) as HTMLElement;
	for (const hidden of copy.querySelectorAll("[aria-hidden=true]")) hidden.remove();
	return copy.textContent!.trim();
};
const status = () => document.querySelector("[role=status]")!.textContent;
const press = () => {
	button().click();
	flushSync();
};
const settle = async () => {
	await vi.advanceTimersByTimeAsync(0);
	await tick();
	flushSync();
};

describe("RefreshButton", () => {
	it("shows that the read runs until it ends, then says so for a moment", async () => {
		const { onrefresh, end } = read();
		show({ onrefresh });
		expect([name(), status()]).toEqual(["Refresh", ""]);
		press();
		expect(onrefresh).toHaveBeenCalledOnce();
		expect([name(), status()]).toEqual(["Refreshing…", "Refreshing…"]);
		await vi.advanceTimersByTimeAsync(60_000);
		expect(name()).toBe("Refreshing…");
		end();
		await settle();
		expect([name(), status()]).toEqual(["Refreshed", "Refreshed"]);
		await vi.advanceTimersByTimeAsync(3_000);
		flushSync();
		expect([name(), status()]).toEqual(["Refresh", ""]);
	});

	it("ignores a press while the read runs, and keeps the focus", async () => {
		const { onrefresh, end } = read();
		show({ onrefresh });
		button().focus();
		press();
		press();
		expect(onrefresh).toHaveBeenCalledOnce();
		expect(button().disabled).toBe(false);
		expect(button().getAttribute("aria-disabled")).toBe("true");
		expect(document.activeElement).toBe(button());
		end();
		await settle();
		expect(button().hasAttribute("aria-disabled")).toBe(false);
		expect(document.activeElement).toBe(button());
		press();
		expect(onrefresh).toHaveBeenCalledTimes(2);
	});

	it("starts the moment again on a second refresh", async () => {
		show({ onrefresh: async () => {} });
		press();
		await settle();
		await vi.advanceTimersByTimeAsync(2_000);
		press();
		await settle();
		await vi.advanceTimersByTimeAsync(2_000);
		flushSync();
		expect(name()).toBe("Refreshed");
	});

	it.each([
		["rejects", () => Promise.reject(new Error("offline"))],
		["resolves to false", async () => false],
		["throws", () => { throw new Error("offline"); }],
	])("does not claim success when the read %s", async (_, onrefresh) => {
		const logged = vi.spyOn(console, "error").mockImplementation(() => {});
		show({ onrefresh });
		press();
		await settle();
		expect([name(), status()]).toEqual(["Not refreshed. Try again", "Not refreshed. Try again"]);
		await vi.advanceTimersByTimeAsync(60_000);
		flushSync();
		expect(name()).toBe("Not refreshed. Try again");
		expect(logged).toHaveBeenCalledTimes(_ === "resolves to false" ? 0 : 1);
	});

	it("tries again after a failure", async () => {
		vi.spyOn(console, "error").mockImplementation(() => {});
		const { onrefresh, end, fail } = read();
		show({ onrefresh });
		press();
		fail();
		await settle();
		press();
		expect(name()).toBe("Refreshing…");
		end();
		await settle();
		expect(name()).toBe("Refreshed");
	});

	it("does nothing after the page is left", async () => {
		const { onrefresh, end } = read();
		show({ onrefresh });
		press();
		await unmount(app!);
		app = undefined;
		end();
		await settle();
		expect(vi.getTimerCount()).toBe(0);
	});

	it("takes the product's own words", async () => {
		const { onrefresh, end } = read();
		show({ onrefresh, label: "Reload", refreshingLabel: "Reading…", refreshedLabel: "Up to date" });
		expect(name()).toBe("Reload");
		press();
		expect(name()).toBe("Reading…");
		end();
		await settle();
		expect(name()).toBe("Up to date");
	});
});
