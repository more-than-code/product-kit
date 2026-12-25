// The limits card (DD gj39): what server/limits answers, one bar for each limit.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { createI18n } from "../lib/components/i18n/index.js";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { kitTable } from "../lib/components/i18n/kit-tables.js";
import { LimitsCard, type LimitUse } from "../lib/components/limits-card/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.lang = "";
	setKitTable(kitTable("en"));
});

const use = (more: Partial<LimitUse> = {}): LimitUse => ({
	limit: "projects", used: 3, max: 20, percent: 15, level: "fine", what: "projects", help: "delete one first", ...more,
});

function show(limits: LimitUse[], rest: Record<string, unknown> = {}) {
	app = mount(LimitsCard as never, { target: document.body, props: { limits, ...rest } } as never);
	flushSync();
	return [...document.querySelectorAll<HTMLElement>("[data-slot=bar-list-item]")].map((row) => {
		const slot = (name: string) => row.querySelector<HTMLElement>(`[data-slot=bar-list-${name}]`);
		return {
			name: slot("name")?.textContent, value: slot("value")?.textContent, tag: slot("tag")?.textContent,
			note: slot("note")?.textContent, tone: row.dataset.tone, width: slot("bar")?.style.width,
		};
	});
}

describe("LimitsCard", () => {
	it("is a region and a list, named by its heading", () => {
		show([use()]);
		const heading = document.querySelector("[role=heading]")!;
		expect(heading.textContent).toBe("Use and limits");
		expect(document.querySelector("[role=region]")!.getAttribute("aria-labelledby")).toBe(heading.id);
		expect(document.querySelector("ul")!.getAttribute("aria-labelledby")).toBe(heading.id);
	});

	it("shows a limit with room left with its numbers and no help", () => {
		expect(show([use()])).toEqual([{ name: "Projects", value: "3 of 20", tag: undefined, note: undefined, tone: undefined, width: "15%" }]);
	});

	it("marks one that is near and one that is full in words too, with what helps", () => {
		const [near, full] = show([use({ used: 16, percent: 80, level: "near" }), use({ limit: "tokens", used: 25, percent: 125, level: "full" })]);
		expect(near).toMatchObject({ value: "16 of 20", tag: "Near the limit", note: "Delete one first", tone: "warning", width: "80%" });
		expect(full).toMatchObject({ value: "25 of 20", tag: "At the limit", note: "Delete one first", tone: "error", width: "100%" });
	});

	it("goes by the server's level, not by the percent", () => {
		expect(show([use({ percent: 99, level: "fine" })])[0].tone).toBeUndefined();
	});

	it("says when a daily limit starts again, and what helps too when it is full", () => {
		const daily = { limit: "records", what: "records a day", resetsAt: "2026-12-26T00:00:00Z" };
		const rows = show([use(daily), use({ ...daily, level: "full", percent: 100 })], { formatTime: (iso: string) => `<${iso}>` });
		expect(rows.map((r) => r.note)).toEqual(["Starts again at <2026-12-26T00:00:00Z>", "Delete one first · Starts again at <2026-12-26T00:00:00Z>"]);
	});

	it("draws no share for a limit the account does not have", () => {
		expect(show([use({ used: 1234, max: null, percent: 0 })])[0]).toMatchObject({ value: "1,234, no limit", width: undefined, tone: undefined });
	});

	it("shows bytes as a size, in the page's language", () => {
		document.documentElement.lang = "de";
		expect(show([use({ limit: "file_bytes", used: 12.5 * 1024 * 1024, max: 50 * 1024 * 1024 })])[0].value).toBe("12,5 MB of 50 MB");
	});

	it("takes the product's words, and the server's where it has none", () => {
		const rows = show([use({ level: "near" }), use({ limit: "new_one", what: "new things", level: "near" })], {
			title: "Limites", description: "Tout compris",
			words: (code: string) => (code === "projects" ? { what: "projets", help: "supprimez-en un" } : undefined),
		});
		expect(rows.map((r) => [r.name, r.note])).toEqual([["Projets", "Supprimez-en un"], ["New things", "Delete one first"]]);
		expect(document.body.textContent).toContain("Limites");
		expect(document.body.textContent).toContain("Tout compris");
	});

	it("follows the language", async () => {
		const i18n = createI18n({ key: "test.locale", base: { a: "a" }, locales: { "zh-CN": { a: "a" } } });
		show([use({ level: "full", percent: 100, used: 20 })]);
		await i18n.setLocale("zh-CN");
		flushSync();
		expect(document.body.textContent).toContain("已达上限");
		expect(document.body.textContent).toContain("20 / 20");
	});

	it("shows nothing without limits", () => {
		show([]);
		expect(document.querySelector("[data-slot=card]")).toBeNull();
	});
});
