// The page behind one section of the server settings: what server/settings answers and takes.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { kitTable } from "../lib/components/i18n/kit-tables.js";
import { ServerSettings, settingText, type ServerSetting, type ServerSettingChange } from "../lib/components/server-settings/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.lang = "";
	setKitTable(kitTable("en"));
});

const setting = (more: Partial<ServerSetting> & { key: string }): ServerSetting => ({
	section: "chats", kind: "usd", editable: true, value: "2", source: "default", default: "2", ...more,
});
const saved = (value: string, more: Partial<ServerSetting> = {}) => setting({ key: "day", value, source: "saved", saved: value, savedAt: "2026-12-29T09:00:00Z", ...more });

const labels = { day: { label: "All visitors, a day" }, one: { label: "One chat, a day" } };

function show(settings: ServerSetting[], rest: Record<string, unknown> = {}) {
	const props = $state({ settings, words: labels, onsave: vi.fn(async (_: ServerSettingChange[]): Promise<boolean | void> => {}), ...rest });
	app = mount(ServerSettings as never, { target: document.body, props } as never);
	flushSync();
	return props;
}
const row = (key: string) => document.querySelector<HTMLElement>(`[data-key="${key}"]`)!;
const field = (key: string) => row(key).querySelector<HTMLInputElement>("input")!;
const words = (element: Element | null | undefined) => element?.textContent?.replace(/\s+/g, " ").trim();
const source = (key: string) => words(row(key).querySelector("[data-slot=server-setting-source]"));
const bar = () => document.querySelector<HTMLElement>("[data-slot=server-settings-save]");
const listed = () => [...(bar()?.querySelectorAll("li") ?? [])].map(words);
const button = (name: string) => [...document.querySelectorAll("button")].find((b) => words(b) === name);
function type(key: string, value: string) {
	field(key).value = value;
	field(key).dispatchEvent(new Event("input", { bubbles: true }));
	flushSync();
}
async function save() {
	document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
	await vi.waitFor(() => expect(document.querySelector("input:disabled")).toBeNull());
	await tick();
	flushSync();
}

describe("where a value comes from", () => {
	it("says default, server or saved, and what a saved one wins over", () => {
		show([setting({ key: "day" }), setting({ key: "one", value: "3", source: "server", server: "3", env: "EXAMPLE_ONE_USD" })]);
		expect(source("day")).toBe("Default");
		expect(source("one")).toBe("From the server: EXAMPLE_ONE_USD");
		expect(row("one").querySelector("code")!.textContent).toBe("EXAMPLE_ONE_USD");
		expect(button("Remove the saved value")).toBeUndefined();
	});

	it("offers the value that counts without the saved one", () => {
		show([saved("5", { server: "2", env: "EXAMPLE_DAY_USD" }), saved("7", { key: "one", optional: true, default: "none" })]);
		expect(field("day").value).toBe("5.00");
		expect(source("day")).toBe("Saved here on Dec 29, 2026. Wins over the server's US$2.00.");
		expect(button("Use the server's value (US$2.00)")).toBeDefined();
		expect(source("one")).toBe("Saved here on Dec 29, 2026.");
		expect(button("Use the default (No limit)")).toBeDefined();
	});

	it("locks one that the server wins, and lets the unused saved value go", async () => {
		const { onsave } = show([setting({ key: "day", value: "3", source: "server", server: "3", env: "EXAMPLE_DAY_USD", order: "server_wins", editable: false, saved: "5", problem: "server_wins" })]);
		expect(row("day").querySelector("input")).toBeNull();
		expect(source("day")).toContain("the server wins: EXAMPLE_DAY_USD");
		expect(source("day")).toContain("The value saved here (US$5.00) does not count.");
		button("Remove the saved value")!.click();
		flushSync();
		await tick();
		expect(listed()).toEqual(["All visitors, a day: the value saved here (US$5.00) is removed"]);
		expect(document.activeElement).toBe(bar());
		await save();
		expect(onsave).toHaveBeenCalledWith([{ key: "day", value: null, was: "5" }]);
	});

	it("says a saved value that can't be used does not count", () => {
		show([setting({ key: "day", saved: "junk", problem: "invalid" })]);
		expect(source("day")).toBe("Default The value saved here (junk) can't be used, so it does not count.");
		expect(field("day").value).toBe("2.00");
	});

	it("says which value is still in use until the restart", () => {
		show([saved("5", { inUse: "2", effect: "restart" })]);
		expect(source("day")).toContain("US$2.00 is still in use. The new value counts when the server restarts.");
	});

	it("puts server-only settings and secrets last, and never a secret's value", () => {
		show(
			[
				setting({ key: "key", kind: "secret", editable: false, value: "", default: "", env: "EXAMPLE_KEY", set: true, order: "server_only" }),
				setting({ key: "key2", kind: "secret", editable: false, value: "", default: "", env: "EXAMPLE_KEY_2", order: "server_only" }),
				setting({ key: "model", kind: "text", editable: false, value: "example-1", env: "EXAMPLE_MODEL", order: "server_only" }),
				setting({ key: "day" }), setting({ key: "one" }),
			],
			{ groups: [{ title: "Caps", keys: ["day", "gone", "key"] }] }
		);
		expect([...document.querySelectorAll("section")].map((s) => [words(s.querySelector("h2")), [...s.querySelectorAll<HTMLElement>("[data-key]")].map((r) => r.dataset.key)])).toEqual([
			["Caps", ["day"]], ["Other settings", ["one"]], ["Changed on the server only", ["key", "key2", "model"]],
		]);
		expect(words(row("key"))).toBe("key Set From EXAMPLE_KEY. Its value is never shown.");
		expect(words(row("key2"))).toContain("Not set Set EXAMPLE_KEY_2 on the server.");
		expect(source("model")).toBe("Default. Set EXAMPLE_MODEL on the server to change it.");
	});
});

describe("saving", () => {
	it("lists every change with its old value, marks one that raises a limit, and sends only those", async () => {
		const props = show([setting({ key: "day" }), saved("5", { key: "one", server: "9" }), setting({ key: "same" })]);
		expect(bar()).toBeNull();
		type("day", "8");
		type("one", "3");
		type("same", "2.0");
		expect(source("day")).toBe("Not saved yet.");
		expect(listed()).toEqual(["All visitors, a day: US$2.00 → US$8.00 Raises the limit", "One chat, a day: US$5.00 → US$3.00"]);
		expect(button("Save 2 changes")).toBeDefined();
		props.onsave.mockImplementation(async () => {
			props.settings = [saved("8"), saved("3", { key: "one" }), setting({ key: "same" })];
		});
		await save();
		expect(props.onsave).toHaveBeenCalledWith([{ key: "day", value: "8", was: null }, { key: "one", value: "3", was: "5" }]);
		expect(bar()).toBeNull();
		expect(words(document.querySelector("[role=status]"))).toBe("Saved. In use now, no restart.");
		expect(source("day")).toContain("Saved here");
		expect(words(document.activeElement)).toBe("Saved. In use now, no restart.");
	});

	it("goes back to the server's value, and Discard keeps everything", async () => {
		const { onsave } = show([saved("5", { server: "9" })]);
		button("Use the server's value (US$9.00)")!.click();
		flushSync();
		await tick();
		expect(document.activeElement).toBe(field("day"));
		expect(field("day").value).toBe("9.00");
		expect(listed()).toEqual(["All visitors, a day: US$5.00 → US$9.00 (the server's value) Raises the limit"]);
		button("Discard")!.click();
		flushSync();
		await tick();
		expect(document.activeElement).toBe(document.querySelector("form"));
		expect(field("day").value).toBe("5.00");
		expect(bar()).toBeNull();
		button("Use the server's value (US$9.00)")!.click();
		flushSync();
		await save();
		expect(onsave).toHaveBeenCalledWith([{ key: "day", value: null, was: "5" }]);
	});

	it("does not say in use now for one that waits", async () => {
		show([setting({ key: "day", effect: "restart" })]);
		type("day", "3");
		expect(source("day")).toBe("Not saved yet. The new value counts when the server restarts.");
		await save();
		expect(words(document.querySelector("[role=status]"))).toBe("Saved.");
	});

	it("says what is wrong after the field is left, or at Save, and sends nothing", async () => {
		const { onsave } = show([setting({ key: "day", min: "0.06", max: "50", zero: true })]);
		type("day", "0.05");
		expect(row("day").querySelector("[role=alert]")).toBeNull();
		await save();
		expect(words(row("day").querySelector("[role=alert]"))).toBe("Enter at least US$0.06, or 0.");
		expect(document.activeElement).toBe(field("day"));
		expect(listed()).toEqual(["All visitors, a day: Enter at least US$0.06, or 0."]);
		expect(field("day").getAttribute("aria-invalid")).toBe("true");
		for (const [typed, sentence] of [["51", "Enter at most US$50.00."], ["5,00", "Enter an amount such as 5 or 2.50."], ["", "Enter a value."], ["none", "Enter an amount such as 5 or 2.50."]]) {
			type("day", typed);
			expect(words(row("day").querySelector("[role=alert]")), typed).toBe(sentence);
		}
		type("day", "0");
		expect(row("day").querySelector("[role=alert]")).toBeNull();
		expect(onsave).not.toHaveBeenCalled();
	});

	it("refuses 0 where the setting does not take it, also without a least", async () => {
		const { onsave } = show([setting({ key: "day" }), setting({ key: "one", zero: true })]);
		type("day", "0");
		await save();
		expect(words(row("day").querySelector("[role=alert]"))).toBe("Enter more than 0.");
		type("day", "2");
		type("one", "0");
		await save();
		expect(onsave).toHaveBeenCalledWith([{ key: "one", value: "0", was: null }]);
	});

	it("shows the server's refusal at its field, in the product's words, and keeps the changes", async () => {
		const props = show([setting({ key: "day" })], { words: { day: { label: "Day", errors: { over_month: "More than the month's cap." } } } });
		props.onsave.mockRejectedValue(Object.assign(new Error("400"), { error: "invalid_settings", fields: [{ key: "day", code: "over_month" }] }));
		type("day", "8");
		await save();
		expect(words(row("day").querySelector("[role=alert]"))).toBe("More than the month's cap.");
		expect(bar()!.querySelector("[role=alert]")).toBeNull();
		expect(field("day").value).toBe("8");
		type("day", "7");
		expect(row("day").querySelector("[role=alert]")).toBeNull();
	});

	it("keeps the changes when someone else saved, and sends the new value as was after a reload", async () => {
		const props = show([setting({ key: "day" })], { onreload: () => { props.settings = [saved("4")]; } });
		props.onsave.mockRejectedValueOnce({ error: "settings_changed" });
		type("day", "8");
		await save();
		expect(words(bar()!.querySelector("[role=alert]"))).toContain("Someone changed these settings");
		button("Show the values now")!.click();
		await tick();
		flushSync();
		expect(listed()).toEqual(["All visitors, a day: US$4.00 → US$8.00 Raises the limit"]);
		await save();
		expect(props.onsave).toHaveBeenLastCalledWith([{ key: "day", value: "8", was: "4" }]);
	});

	it("keeps the changes when it fails, and says nothing when the person stopped", async () => {
		const props = show([setting({ key: "day" })]);
		type("day", "8");
		props.onsave.mockResolvedValueOnce(false);
		await save();
		expect(bar()!.querySelector("[role=alert]")).toBeNull();
		props.onsave.mockRejectedValueOnce(new TypeError("fetch failed"));
		await save();
		expect(words(bar()!.querySelector("[role=alert]"))).toBe("The changes were not saved. Try again.");
		expect(document.activeElement).toBe(bar());
		expect(field("day").value).toBe("8");
	});
});

describe("each kind", () => {
	const all = [
		setting({ key: "n", kind: "count", value: "none", default: "none", optional: true }),
		setting({ key: "t", kind: "duration", value: "10m", default: "10m" }),
		setting({ key: "c", kind: "choice", value: "owner", default: "owner", choices: ["owner", "all"] }),
		setting({ key: "s", kind: "switch", value: "off", default: "off" }),
		setting({ key: "x", kind: "text", value: "", default: "" }),
	];

	it("reads and writes a count, a length of time, a choice, a switch and a text", async () => {
		const hint = vi.fn((value: string) => `is ${value}`);
		const { onsave } = show(all, { words: { c: { label: "Who", choices: { owner: "Only the owner", all: "Everyone" } }, t: { label: "Wait", hint } } });
		expect([field("n").value, field("n").placeholder]).toEqual(["", "No limit"]);
		expect(words(row("t").querySelector("[id$=-hint]"))).toBe("is 10m");
		type("n", "40");
		type("t", "60");
		expect(hint).toHaveBeenLastCalledWith("1h");
		const pick = row("c").querySelector("select")!;
		expect([...pick.options].map((o) => o.text)).toEqual(["Only the owner", "Everyone"]);
		pick.value = "all";
		pick.dispatchEvent(new Event("change", { bubbles: true }));
		row("s").querySelector<HTMLElement>("[role=switch]")!.click();
		type("x", " two words ");
		expect(listed()).toEqual([
			"n: No limit → 40", "Wait: 10 minutes → 1 hour", "Who: Only the owner → Everyone", "s: Off → On", "x: Not set → two words",
		]);
		await save();
		expect(onsave.mock.calls[0][0].map((c) => c.value)).toEqual(["40", "1h", "all", "on", "two words"]);
	});

	it("takes 60 minutes as the 1 hour it was, and an emptied text field as no change", () => {
		show([setting({ key: "t", kind: "duration", value: "1h", default: "1h" }), all[4]]);
		const unit = row("t").querySelector("select")!;
		unit.value = "m";
		unit.dispatchEvent(new Event("change", { bubbles: true }));
		flushSync();
		type("t", "60");
		type("x", "a");
		type("x", "");
		expect(bar()).toBeNull();
	});

	it("writes a value for the main page's row in the page's language", () => {
		document.documentElement.lang = "zh-CN";
		setKitTable(kitTable("zh-CN"));
		expect(settingText(all[1])).toBe("10分钟");
		expect(settingText(all[0])).toBe("不限制");
		expect(settingText(setting({ key: "day", value: "1234.5" }))).toBe("US$1,234.50");
	});
});
