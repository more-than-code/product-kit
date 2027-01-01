// SaveCard: the page an agent tool's link opens, where a person saves one proposed change.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SAVE_TARGETS_MAX, type SaveState, type SaveTarget } from "../lib/components/approval/index.js";
import { saveResult } from "../lib/components/approval/save.js";
import SaveFixture from "./SaveFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	localStorage.clear();
});

const rtl = String.fromCodePoint(0x202e); // turns the line around
const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
const clean = (e: Element | null) => e?.textContent?.replace(/\s+/g, " ").trim();
const button = () => q<HTMLButtonElement>("[data-approval=save]");
const result = () => clean(q("[data-slot=save-result]"));
const tone = () => q("[data-slot=notice]")?.dataset.tone;
const ticks = () => all("[data-slot=checkbox]");
const click = (e: HTMLElement | null) => {
	e!.click();
	flushSync();
};

function show(initial: Record<string, unknown> = {}) {
	const props = $state(initial);
	app = mount(SaveFixture, { target: document.body, props });
	flushSync();
	return props;
}

const target = (key: string, state: SaveState = "ready", more: Partial<SaveTarget> = {}): SaveTarget => ({ key, name: `Project ${key}`, now: "no limit", state, ...more });
const three = (...states: SaveState[]) => ["a", "b", "c"].map((key, i) => target(key, states[i]));

describe("SaveCard with one place", () => {
	it("is the approval page's form with Save, and no Decline", () => {
		show({ targets: [target("a")], changes: [{ key: "days", label: "Delete after", now: "90 days", next: "30 days" }], hint: "Your passkey is asked." });
		expect(clean(q("h1"))).toBe("Delete records after 30 days");
		expect(clean(q("[data-slot=approval-level]"))).toContain("High");
		expect(all("[data-slot=approval-who] dt").map(clean)).toEqual(["Saving for", "Who it affects", "You save as"]);
		expect(all("[data-touch]")).toHaveLength(2);
		expect(clean(q("[data-slot=approval-effects] p"))).toBe("What saving does");
		expect(clean(q("[data-change=days]"))).toBe("Delete after Now: 90 days New: 30 days");
		expect(all("button").map(clean)).toEqual(["Show everything", "Save"]);
		expect(clean(document.getElementById(button()!.getAttribute("aria-describedby")!))).toBe("Your passkey is asked.");
		expect(ticks()).toHaveLength(0);
		expect(result()).toBe("");
		expect(q("[data-slot=notice]")).toBeNull();
		expect(document.activeElement).toBe(document.body);
	});

	it("opens the full view, for the parts inside too", () => {
		show();
		click(q("[data-slot=approval-view-toggle]"));
		expect(clean(q("[data-slot=approval-view-toggle]"))).toBe("Show less");
		expect(q("[data-slot=approval-effects] p")!.className).not.toContain("sr-only");
	});

	it("says what could not be read, and shows no old value where there is none", () => {
		const props = show({ changes: [{ key: "x", label: "Limit", now: null, next: "10%" }] });
		expect(clean(q("[data-change=x]"))).toBe("Limit Now: could not be read New: 10%");
		props.changes = [{ key: "x", label: "Limit", next: "10%" }];
		flushSync();
		expect(clean(q("[data-change=x]"))).toBe("Limit New: 10%");
	});

	it("shows what the link holds as text, hidden characters as their codes", () => {
		const hostile = "<img src=x onerror=alert(1)>" + rtl;
		show({ title: hostile, changes: [{ key: "x", label: hostile, now: hostile, next: hostile }], targets: [target("a", "failed", { reason: hostile })] });
		expect(q("img")).toBeNull();
		expect(all("[data-hidden]")).toHaveLength(5);
		expect(document.body.textContent).not.toContain(rtl);
	});

	it.each([
		["saved", "success", "Saved"],
		["same", "info", "Already so. Nothing to save."],
		["refused", "error", "Nothing here can be saved."],
		["anything else", "error", "Nothing here can be saved."],
	])("has a line and no button once it is %s", (state, color, text) => {
		show({ targets: [target("a", state as SaveState, { reason: "Because." })], withFields: true, hint: "Hint" });
		expect([tone(), result()]).toEqual([color, text]);
		expect(clean(q("[data-reason]"))).toBe("Because.");
		expect(all("button, #password, [data-slot=save-hint], [data-slot=approval-who], [data-slot=approval-effects]")).toEqual([]);
	});

	it("asks to check a value that changed, and can still save it", () => {
		const onsave = vi.fn();
		show({ targets: [target("a", "changed")], onsave });
		expect([tone(), result()]).toEqual(["warning", "Something changed while this page was open. Check the values, then save."]);
		click(button());
		expect(onsave).toHaveBeenCalledExactlyOnceWith(["a"]);
	});

	it("takes the product's own words for the button and the result", () => {
		const props = show({ saveLabel: "Save login" });
		expect(clean(button())).toBe("Save login");
		props.targets = [target("a", "saved")];
		props.status = "The login is saved.";
		flushSync();
		expect([tone(), result()]).toEqual(["success", "The login is saved."]);
	});

	it("saves on Enter in a field of the product, which the browser checks first", () => {
		const onsave = vi.fn();
		show({ withFields: true, onsave });
		click(button());
		expect(onsave).not.toHaveBeenCalled();
		q<HTMLInputElement>("#password")!.value = "x";
		q<HTMLInputElement>("#password")!.form!.requestSubmit();
		expect(onsave).toHaveBeenCalledOnce();
	});

	it.each([["/settings?days=30", "/settings?days=30"], ["https://evil.example", undefined], ["//evil.example", undefined], ["javascript:alert(1)", undefined]])(
		"links to the settings only on this site: %s",
		(href, shown) => {
			show({ settings: { href, label: "Choose another value" } });
			expect(q("[data-slot=save-settings]")?.getAttribute("href")).toBe(shown);
		},
	);
});

describe("SaveCard with several places", () => {
	it("ticks every place it can save, and leaves the others out with the reason", () => {
		const onsave = vi.fn();
		show({ targets: [...three("ready", "same", "ready"), target("d", "refused", { reason: "Only an owner can." }), target("e", "odd" as SaveState)], onsave });
		expect(all("[data-change]").map(clean)).toEqual(["New value: 30 days"]);
		expect(all("[data-target]").map(clean)).toEqual([
			"Project a Now: no limit",
			"Project b Now: no limit Already so, left out",
			"Project c Now: no limit",
			"Project d Now: no limit Only an owner can.",
			"Project e Now: no limit Can't be saved",
		]);
		expect(ticks().map((tick) => tick.getAttribute("aria-checked"))).toEqual(["true", "true"]);
		expect(clean(button())).toBe("Save 2 of 5");
		click(ticks()[0]!);
		expect(clean(button())).toBe("Save 1 of 5");
		click(button());
		expect(onsave).toHaveBeenCalledExactlyOnceWith(["c"]);
	});

	it("names each tick by its row, and can't save with none", () => {
		const onsave = vi.fn();
		show({ targets: three("ready", "ready", "same"), onsave, saveLabel: (keys: string[]) => `Save for ${keys.length} projects` });
		expect(clean(button())).toBe("Save for 2 projects");
		for (const tick of ticks()) {
			expect(clean(q(`label[for="${tick.id}"]`))).toMatch(/^Project [ab] Now: no limit$/);
			click(tick);
		}
		expect(button()!.disabled).toBe(true);
		q("form")!.dispatchEvent(new Event("submit", { cancelable: true }));
		expect(onsave).not.toHaveBeenCalled();
	});

	it("keeps a tick of its own for a place whose key is one of the card's words", () => {
		const onsave = vi.fn();
		show({ targets: ["title", "hint", "other"].map((key) => target(key)), hint: "Your passkey is asked.", onsave });
		const ids = all("[id]").map((e) => e.id);
		expect(new Set(ids).size).toBe(ids.length);
		for (const key of ["title", "hint"]) click(q(`[data-target=${key}] label`));
		click(button());
		expect(onsave).toHaveBeenCalledExactlyOnceWith(["other"]);
	});

	it("shows a place that the link names twice once, and alone when it is the only one", () => {
		const onsave = vi.fn();
		const props = show({ targets: [target("a"), target("b"), target("a")], onsave });
		expect(all("[data-target]").map(clean)).toEqual(["Project a Now: no limit", "Project b Now: no limit"]);
		expect(clean(button())).toBe("Save 2 of 2");
		props.targets = [target("a"), target("a")];
		flushSync();
		expect(all("[data-target]")).toEqual([]);
		click(button());
		expect(onsave).toHaveBeenCalledExactlyOnceWith(["a"]);
	});

	it("shows hidden characters as their codes in every text around the places too", () => {
		const text = `x${rtl}`;
		const props = show({ targets: [target("a", "saved"), target("b", "failed", { name: text })], status: text, error: text, hint: text, settings: { href: "/s", label: text } });
		expect(clean(button())).toMatch(/^Try x\S+ again$/);
		props.saveLabel = text;
		props.targets = three("ready", "ready", "ready");
		flushSync();
		expect(document.body.textContent).not.toContain(rtl);
		expect(q("[data-approval=save] [data-hidden], [data-slot=save-settings] [data-hidden]")).not.toBeNull();
	});

	it("saves one after the other, tells how it went, then tries only the one that failed", () => {
		const onsave = vi.fn();
		const props = show({ targets: three("ready", "ready", "ready"), onsave, busy: false });
		button()!.focus();
		click(button());
		props.busy = true;
		props.targets = three("saved", "saving", "ready");
		flushSync();
		expect(button()!.disabled).toBe(true);
		expect(clean(button())).toBe("Save 3 of 3");
		expect(ticks().every((tick) => (tick as HTMLButtonElement).disabled)).toBe(true);
		expect(all("[data-target]").map(clean)).toEqual(["Project a Saved", "Project b Now: no limit Saving…", "Project c Now: no limit"]);
		expect(result()).toBe("");
		click(button());
		expect(onsave).toHaveBeenCalledOnce();

		button()!.blur(); // a browser drops the focus of a disabled button; jsdom does not
		props.targets = [target("a", "saved"), target("b", "failed", { reason: "It is locked." }), target("c", "saved")];
		props.busy = false;
		flushSync();
		expect([tone(), result()]).toEqual(["error", "2 of 3 saved"]);
		expect(clean(all("[data-target]")[1]!)).toBe("Project b Now: no limit It is locked.");
		expect(document.activeElement).toBe(q("h1"));
		expect(q("[data-slot=approval-who]")).toBeNull();
		expect(clean(button())).toBe("Try Project b again");

		click(button());
		expect(onsave).toHaveBeenLastCalledWith(["b"]);
		props.targets = three("saved", "saved", "saved");
		flushSync();
		expect([tone(), result()]).toEqual(["success", "Saved"]);
		expect(button()).toBeNull();
		expect(document.activeElement).toBe(q("h1"));
	});

	it("moves the focus to the result also when the product only changes the states, in place", () => {
		const props = show({ targets: three("ready", "ready", "ready") });
		button()!.focus();
		click(button());
		expect(document.activeElement).toBe(button());
		for (const one of props.targets as SaveTarget[]) one.state = "saved";
		flushSync();
		expect(document.activeElement).toBe(q("h1"));
	});

	it("keeps the level in view while nothing is saved yet", () => {
		const props = show({ targets: three("ready", "ready", "ready") });
		click(button());
		props.targets = three("failed", "failed", "failed");
		flushSync();
		expect([tone(), result(), clean(button())]).toEqual(["error", "Not saved", "Try again"]);
		expect(q("[data-slot=approval-level]")).not.toBeNull();
	});

	it("gives the focus back to the button when nothing was sent, and leaves it where the person moved it", () => {
		const props = show({ targets: three("ready", "ready", "ready"), busy: false, error: "" });
		const press = (next?: HTMLElement) => {
			button()!.focus();
			click(button());
			props.busy = true;
			flushSync();
			if (next) next.focus();
			else button()!.blur();
			props.error = "Couldn't reach Example.";
			props.busy = false;
			flushSync();
		};
		press();
		expect(document.activeElement).toBe(button());
		expect(clean(q("[role=alert]"))).toBe("Couldn't reach Example.");
		press(q("#elsewhere")!);
		expect(document.activeElement).toBe(q("#elsewhere"));
	});

	it(`takes ${SAVE_TARGETS_MAX} places and refuses more`, () => {
		const many = (n: number) => Array.from({ length: n }, (_, i) => target(String(i)));
		const props = show({ targets: many(SAVE_TARGETS_MAX) });
		expect(ticks()).toHaveLength(SAVE_TARGETS_MAX);
		props.targets = many(SAVE_TARGETS_MAX + 1);
		flushSync();
		expect(all("[data-target], button")).toEqual([]);
		expect([tone(), result()]).toEqual(["error", "Too many places for one page: 16 at most. Nothing was changed."]);
	});
});

describe("saveResult", () => {
	it.each([
		[[], "none"],
		[["ready", "same"], undefined],
		[["same", "same"], "same"],
		[["same", "refused"], "none"],
		[["same", "odd"], "none"],
		[["saved", "odd"], "partly"],
		[["saved", "ready"], "partly"],
		[["saved", "failed", "changed"], "partly"],
		[["failed", "ready"], "failed"],
		[["saved", "changed"], "changed"],
	])("%j is %s", (states, text) => {
		expect(saveResult(states.map((state, i) => target(String(i), state as SaveState)))?.text).toBe(text);
	});
});
