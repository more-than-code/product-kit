// The list of a record's versions and the comparison of two (Product Kit svqn, part 3).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { byText, VersionCompare } from "../lib/components/version-history/index.js";
import VersionListFixture, { type Saved } from "./VersionListFixture.svelte";

let app: Record<string, unknown> | undefined;
beforeAll(() => {
	window.ResizeObserver ??= class {
		observe() {}
		unobserve() {}
		disconnect() {}
	};
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const versions: Saved[] = [
	{ number: 4, hash: "d", at: "2026-12-04T10:00:00Z", by: { name: "Joe" }, restoredFrom: 2 },
	{ number: 3, hash: "c", at: "2026-12-03T10:00:00Z", by: { name: "Joe", agent: "<b>Claude</b>" }, note: "Shorter\nsteps" },
	{ number: 2, hash: "b", at: "2026-12-02T10:00:00Z", by: { name: "Mira" }, approved: true },
];
const formatDate = (iso: string) => iso.slice(0, 10);
const text = (el: Element | null | undefined) => el?.textContent?.replace(/\s+/g, " ").trim();
const button = (name: string) => [...document.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") ?? text(b)) === name);
const settle = async () => {
	await new Promise((r) => setTimeout(r, 0));
	await tick();
	flushSync();
};
const press = async (name: string) => {
	button(name)!.click();
	await settle();
};

describe("VersionList", () => {
	const show = (props: Record<string, unknown> = {}) => {
		const state = $state({ versions, formatDate, ...props });
		app = mount(VersionListFixture, { target: document.body, props: state as never });
		flushSync();
		return state;
	};
	const rows = () => [...document.querySelectorAll("li")];

	it("shows characters that turn a line around as their codes, in both names and the note", () => {
		expect(byText({ name: "Jo\u200be\u2066", agent: "Claude\u202e" })).toBe("ClaudeU+202E, for JoU+200BeU+2066");
		expect(byText({ name: "Zoë 李\u{1f469}\u{1f3fd}\u200d\u{1f4bb}" })).toBe("Zoë 李\u{1f469}\u{1f3fd}\u200d\u{1f4bb}");
		app = mount(VersionListFixture, { target: document.body, props: { versions: [{ ...versions[1], by: { name: "Joe", agent: "Claude\u202e" }, note: "a\u202eb\nc" }] } });
		flushSync();
		expect(document.querySelector("bdi")?.textContent).toBe("ClaudeU+202E, for Joe");
		expect(document.querySelector("li p")?.textContent).toBe("aU+202Eb\nc");
	});
	it("shows each version with who, when, the note, where it came from and the product's marks", () => {
		show();
		expect(rows().map(text)).toEqual([
			"Version 4 newest Joe 2026-12-04 Restored from version 2",
			"Version 3 <b>Claude</b>, for Joe agent 2026-12-03 Shorter steps",
			"Version 2 Approved Mira 2026-12-02",
		]);
		expect(document.querySelectorAll("button")).toHaveLength(0);
	});

	it("offers Compare where there is a version before, and Restore on all but the newest", () => {
		const oncompare = vi.fn();
		const props = show({ oncompare, onrestore: vi.fn() });
		const names = () => [...document.querySelectorAll("li button")].map((b) => b.getAttribute("aria-label"));
		expect(names()).toEqual(["Compare version 4", "Compare version 3", "Restore version 3", "Restore version 2"]);
		button("Compare version 3")!.click();
		expect(oncompare).toHaveBeenCalledWith(expect.objectContaining({ number: 3 }));
		(props as { more?: boolean }).more = true;
		app = (void unmount(app!), undefined);
		document.body.innerHTML = "";
		show({ oncompare, more: true });
		expect(names()).toContain("Compare version 2");
	});

	it("restores only after the question, and stays open with the reason when it is refused", async () => {
		const onrestore = vi.fn<(v: Saved) => Promise<unknown>>().mockRejectedValueOnce({ error: "version_conflict", version: 5 }).mockRejectedValueOnce(new Error("x")).mockResolvedValueOnce(undefined);
		show({ onrestore });
		const dialog = () => document.querySelector("[role=alertdialog]");
		await press("Restore version 2");
		expect(onrestore).not.toHaveBeenCalled();
		expect(text(dialog())).toContain("Restore version 2?");
		await press("Restore");
		expect(onrestore).toHaveBeenCalledWith(expect.objectContaining({ number: 2 }));
		expect(text(dialog()!.querySelector("[role=alert]"))).toContain("Someone saved a newer version");
		await press("Restore");
		expect(text(dialog()!.querySelector("[role=alert]"))).toBe("The version was not restored. Try again.");
		await press("Restore");
		await vi.waitFor(() => expect(dialog()).toBeNull());
		await vi.waitFor(() => expect(document.activeElement).toBe(button("Restore version 2")));
	});

	it("loads older versions, moves the focus to the first of them, and says when it failed", async () => {
		const first: Saved = { number: 1, hash: "a", at: "2026-12-01T10:00:00Z", by: { name: "Joe" } };
		let fail = true;
		const props = show({
			more: true,
			onmore: async () => {
				if (fail) throw new Error("x");
				props.versions = [...versions, first];
				(props as { more?: boolean }).more = false;
			},
		});
		await press("Show older versions");
		expect(text(document.body)).toContain("The older versions could not be loaded.");
		fail = false;
		await press("Show older versions");
		expect(rows()).toHaveLength(4);
		expect(document.activeElement).toBe(rows()[3]);
		expect(text(document.body)).not.toContain("could not be loaded");
	});

	it("says when there are none", () => {
		show({ versions: [] });
		expect(text(document.body)).toBe("No versions yet.");
	});
});

describe("VersionCompare", () => {
	const show = (props: Record<string, unknown> = {}) => {
		const read = vi.fn(async (number: number) => `text ${number}`);
		const state = $state<Record<string, unknown>>({ versions, label: "Pack", text: read, formatDate, ...props });
		app = mount(VersionCompare, { target: document.body, props: state as never });
		flushSync();
		return { state, read };
	};
	const selects = () => [...document.querySelectorAll("select")];
	const diff = () => [...document.querySelectorAll("[data-op]")].map(text);
	const pick = async (which: number, value: string) => {
		selects()[which].value = value;
		selects()[which].dispatchEvent(new Event("change", { bubbles: true }));
		await settle();
	};

	it("starts with the newest against the one before it, and reads each version once", async () => {
		const { read } = show();
		expect(document.querySelector("[role=status]")).not.toBeNull();
		await settle();
		expect(selects().map((s) => s.value)).toEqual(["3", "4"]);
		expect([...selects()[0].options].map(text)).toEqual(["Version 4, 2026-12-04", "Version 3, 2026-12-03", "Version 2, 2026-12-02", "Nothing, before the first version"]);
		expect(diff()).toEqual(["− Removed: text 3", "+ Added: text 4"]);
		await pick(1, "3");
		expect(diff()).toEqual(["− Removed: text 2", "+ Added: text 3"]);
		await pick(0, "0");
		expect(diff()).toEqual(["+ Added: text 3"]);
		expect(read.mock.calls.map(([n]) => n).sort()).toEqual([2, 3, 4]);
	});

	it("compares the oldest listed one with the one before it, when there are more", async () => {
		show({ to: 2, more: true });
		await settle();
		expect(selects()[0].value).toBe("1");
		expect(diff()).toEqual(["− Removed: text 1", "+ Added: text 2"]);
	});

	it("shows the last pick when an earlier read answers later", async () => {
		let slow = (_: string) => {};
		const { state } = show({ text: (n: number) => (n === 2 ? new Promise<string>((r) => (slow = r)) : Promise.resolve(`text ${n}`)) });
		state.from = 2;
		flushSync();
		state.from = 3;
		await settle();
		slow("late");
		await settle();
		expect(diff()).toEqual(["− Removed: text 3", "+ Added: text 4"]);
	});

	it("says when a version could not be read, and reads it again on Try again", async () => {
		let fail = true;
		show({ text: async (n: number) => (fail && n === 3 ? Promise.reject(new Error("x")) : `text ${n}`) });
		await settle();
		expect(text(document.querySelector("[data-slot=error-state-message]"))).toBe("A version could not be read.");
		fail = false;
		await press("Try again");
		expect(diff()).toHaveLength(2);
	});
});
