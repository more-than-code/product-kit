// Shared translation: createI18n, formats, error text, the language switch and the kit's own text.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from "vitest";
import KitTextFixture, { PARTS } from "./KitTextFixture.svelte";
import { AccountMenu } from "../lib/components/account-menu/index.js";
import { createI18n, kitEnglish as kitList, LanguageLinks, type KitMessages, LanguageSwitch, matchLocale } from "../lib/components/i18n/index.js";
import { en as kitEnglish } from "../lib/components/i18n/kit-en.js";
import { kitText, setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { zhCN as kitChinese } from "../lib/components/i18n/kit-zh-cn.js";
import { bellLabel } from "../lib/components/notifications-bell/index.js";
import { createTheme } from "../lib/components/theme/index.js";
import { forcePhone } from "../lib/phone.js";
import { findTableProblems } from "../lib/guard/i18n.js";

const base = {
	hello: "Hello",
	greet: "Hello {name}",
	hosts_one: "{count} host",
	hosts_other: "{count} hosts",
	english_only: "Only English",
	error_not_found: "That is gone.",
	error_bad_request_name_taken: "{name} is taken.",
} as const;
const chinese = { hello: "你好", greet: "{name}，你好", hosts_other: "{count} 台主机", error_not_found: "已不存在。" };
const japanese = { hello: "こんにちは" };

const make = (options = {}) => createI18n({ key: "t.locale", base, locales: { "zh-CN": chinese, ja: japanese }, ...options });
const settle = async () => {
	for (let i = 0; i < 3; i++) await tick();
	await new Promise((r) => setTimeout(r, 0));
	flushSync();
};
/** Presses the button that opens a phone's bottom sheet. */
const openSheet = () => (document.querySelector('button[aria-haspopup="dialog"]') as HTMLElement).click();
const browserLanguage = (...tags: string[]) => vi.spyOn(navigator, "languages", "get").mockReturnValue(tags);

let app: Record<string, unknown> | undefined;
beforeEach(() => {
	localStorage.clear();
	window.ResizeObserver ??= class {
		observe() {}
		unobserve() {}
		disconnect() {}
	};
	window.matchMedia ??= ((media: string) => ({
		matches: false,
		media,
		onchange: null,
		addEventListener() {},
		removeEventListener() {},
	})) as unknown as typeof window.matchMedia;
	Element.prototype.scrollIntoView ??= () => {};
});
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.lang = "";
	setKitTable(kitEnglish);
	forcePhone(null);
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

describe("createI18n: text", () => {
	it("starts in English and shows English where a language has no text", async () => {
		const i18n = make();
		expect(i18n.locale).toBe("en");
		expect(i18n.t("hello")).toBe("Hello");
		await i18n.setLocale("zh-CN");
		expect(i18n.t("hello")).toBe("你好");
		expect(i18n.t("english_only")).toBe("Only English");
	});

	it("fills values once, so a value with braces stays as typed and a missing one shows its name", () => {
		const i18n = make();
		expect(i18n.t("greet", { name: "{count} $& <b>" })).toBe("Hello {count} $& <b>");
		expect(i18n.t("greet")).toBe("Hello {name}");
		expect(i18n.t("greet", { other: 1 })).toBe("Hello {name}");
	});

	it("picks the plural form the language uses, and one form for Chinese", async () => {
		const i18n = make();
		expect([0, 1, 2].map((count) => i18n.t("hosts", { count }))).toEqual(["0 hosts", "1 host", "2 hosts"]);
		expect([1, 2].map((count) => i18n.tIn("zh-CN", "hosts", { count }))).toEqual(["1 台主机", "2 台主机"]);
		// Japanese lacks it: the English form for that number.
		expect(i18n.tIn("ja", "hosts", { count: 1 })).toBe("1 host");
	});

	it("has: true for the English table's keys only", () => {
		const i18n = make();
		expect(i18n.has("hello")).toBe(true);
		expect(i18n.has("toString")).toBe(false);
	});

	it("types the keys from the English table, with a plural's base key", () => {
		const i18n = make();
		type Key = Parameters<typeof i18n.t>[0];
		expectTypeOf<"hosts">().toExtend<Key>();
		expectTypeOf<"hello">().toExtend<Key>();
		expectTypeOf<"nope">().not.toExtend<Key>();
		expectTypeOf(i18n.locale).toEqualTypeOf<"en" | "zh-CN" | "ja">();
	});
});

describe("createI18n: the choice", () => {
	it("lists English first, then the product's order, each under its own name", () => {
		expect(make().locales).toEqual([
			{ id: "en", label: "English" },
			{ id: "zh-CN", label: "简体中文" },
			{ id: "ja", label: "日本語" },
		]);
	});

	it("saves the choice, sets the page's language, and start() brings it back", async () => {
		await make().setLocale("zh-CN");
		expect(localStorage.getItem("t.locale")).toBe("zh-CN");
		expect(document.documentElement.lang).toBe("zh-CN");
		const next = make();
		expect(next.locale).toBe("en"); // Until start: a prerendered page hydrates in English.
		await next.start();
		expect(next.locale).toBe("zh-CN");
	});

	it("starts in English in a Chinese browser unless the product opts in", async () => {
		browserLanguage("zh-CN", "en");
		const plain = make();
		await plain.start();
		expect(plain.locale).toBe("en");
		const detecting = make({ detect: true });
		await detecting.start();
		expect(detecting.locale).toBe("zh-CN");
		expect(localStorage.getItem("t.locale")).toBeNull();
	});

	it("keeps a saved English over the browser's language, and ignores a saved language it does not have", async () => {
		browserLanguage("zh-CN");
		localStorage.setItem("t.locale", "en");
		const i18n = make({ detect: true });
		await i18n.start();
		expect(i18n.locale).toBe("en");
		localStorage.setItem("t.locale", "xx");
		const plain = make();
		await plain.start();
		expect(plain.locale).toBe("en");
	});

	it("works with storage turned off", async () => {
		vi.stubGlobal("localStorage", {
			getItem() {
				throw new Error("denied");
			},
			setItem() {
				throw new Error("denied");
			},
		});
		const i18n = make();
		await i18n.start();
		await i18n.setLocale("ja");
		expect(i18n.locale).toBe("ja");
	});

	it("refuses a language it does not have", async () => {
		const i18n = make();
		await expect(i18n.setLocale("fr" as "ja")).rejects.toThrow("no language fr");
		expect(i18n.locale).toBe("en");
	});
});

describe("createI18n: tables that load", () => {
	it("switches once the table is here, from a default export or the module itself", async () => {
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": async () => ({ default: chinese }), ja: async () => japanese } });
		const done = i18n.setLocale("zh-CN");
		expect(i18n.locale).toBe("en");
		await done;
		expect(i18n.t("hello")).toBe("你好");
		await i18n.setLocale("ja");
		expect(i18n.t("hello")).toBe("こんにちは");
	});

	it("changes nothing when the table can't be loaded, and tries again next time", async () => {
		const load = vi.fn<() => Promise<{ default: typeof chinese }>>().mockRejectedValueOnce(new Error("offline")).mockResolvedValue({ default: chinese });
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": load } });
		await expect(i18n.setLocale("zh-CN")).rejects.toThrow("offline");
		expect([i18n.locale, localStorage.getItem("t.locale")]).toEqual(["en", null]);
		await i18n.setLocale("zh-CN");
		expect(i18n.locale).toBe("zh-CN");
	});

	it("start() leaves English when the saved language can't be loaded, and keeps it saved", async () => {
		vi.spyOn(console, "warn").mockImplementation(() => {});
		localStorage.setItem("t.locale", "zh-CN");
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": () => Promise.reject(new Error("offline")) } });
		await i18n.start();
		expect([i18n.locale, localStorage.getItem("t.locale")]).toEqual(["en", "zh-CN"]);
	});

	it("a slow load does not undo a later choice", async () => {
		let arrive = (_: { default: typeof chinese }) => {};
		const slow = () => new Promise<{ default: typeof chinese }>((resolve) => (arrive = resolve));
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": slow, ja: japanese } });
		const first = i18n.setLocale("zh-CN");
		await i18n.setLocale("ja");
		arrive({ default: chinese });
		await first;
		expect([i18n.locale, localStorage.getItem("t.locale")]).toEqual(["ja", "ja"]);
	});
});

describe("createI18n: the kit's own text from the product", () => {
	const traditional = { cancel: "取消", clear_filters: "清除篩選", selected_count: "已選取 {count} 項" } satisfies KitMessages;

	it("shows the product's text, and English for what it leaves out", async () => {
		const i18n = make({ kit: { ja: { cancel: "キャンセル", close: undefined } } });
		await i18n.setLocale("ja");
		expect([kitText("cancel"), kitText("close"), kitText("copy")]).toEqual(["キャンセル", "Close", "Copy"]);
		await i18n.setLocale("en");
		expect(kitText("cancel")).toBe("Cancel");
	});

	it("goes over the kit's own Chinese, which shows for the rest", async () => {
		const i18n = make({ kit: { "zh-CN": { cancel: "算了", close: undefined } } });
		await i18n.setLocale("zh-CN");
		expect([kitText("cancel"), kitText("close"), kitText("copy")]).toEqual(["算了", kitChinese.close, kitChinese.copy]);
	});

	it("without it, shows the kit's Chinese and English elsewhere, as before", async () => {
		const i18n = make();
		await i18n.setLocale("zh-CN");
		for (const key of Object.keys(kitEnglish) as (keyof typeof kitEnglish)[]) expect(kitText(key)).toBe(kitChinese[key]);
		await i18n.setLocale("ja");
		expect(kitText("cancel")).toBe("Cancel");
	});

	it("loads with the language, which switches once both tables are here", async () => {
		let arrive = (_: { default: KitMessages }) => {};
		const kit = vi.fn(() => new Promise<{ default: KitMessages }>((resolve) => (arrive = resolve)));
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-TW": async () => ({ default: { hello: "你好" } }), ja: japanese }, kit: { "zh-TW": kit } });
		await i18n.setLocale("ja");
		expect(kit).not.toHaveBeenCalled();
		const done = i18n.setLocale("zh-TW");
		await settle();
		expect([i18n.locale, kitText("cancel")]).toEqual(["ja", "Cancel"]);
		arrive({ default: traditional });
		await done;
		expect([i18n.t("hello"), kitText("clear_filters"), kitText("selected_count", { count: 3 })]).toEqual(["你好", "清除篩選", "已選取 3 項"]);
		await i18n.setLocale("en");
		await i18n.setLocale("zh-TW");
		expect(kit).toHaveBeenCalledOnce();
	});

	it("start() brings it back with the saved language", async () => {
		localStorage.setItem("t.locale", "zh-TW");
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-TW": {} }, kit: { "zh-TW": async () => ({ default: traditional }) } });
		await i18n.start();
		expect([i18n.locale, kitText("cancel")]).toEqual(["zh-TW", "取消"]);
	});

	it("changes nothing when it can't be loaded, and fetches only that part next time", async () => {
		const own = vi.fn(async () => ({ default: { hello: "你好" } }));
		const kit = vi.fn<() => Promise<{ default: KitMessages }>>().mockRejectedValueOnce(new Error("offline")).mockResolvedValue({ default: traditional });
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-TW": own }, kit: { "zh-TW": kit } });
		await expect(i18n.setLocale("zh-TW")).rejects.toThrow("offline");
		expect([i18n.locale, kitText("cancel"), localStorage.getItem("t.locale")]).toEqual(["en", "Cancel", null]);
		await i18n.setLocale("zh-TW");
		expect([i18n.locale, kitText("cancel")]).toEqual(["zh-TW", "取消"]);
		expect([own.mock.calls.length, kit.mock.calls.length]).toEqual([1, 2]);
	});

	it("publishes the list of texts, typed, and takes only the product's languages", () => {
		expect(kitList).toBe(kitEnglish);
		expectTypeOf<{ cancel: string }>().toExtend<KitMessages>();
		// @ts-expect-error not one of the kit's texts
		({ cancell: "取消" }) satisfies KitMessages;
		// @ts-expect-error fr is not one of the product's languages
		createI18n({ key: "t.locale", base, locales: { ja: japanese }, kit: { fr: { cancel: "Annuler" } } });
	});
});

describe("matchLocale", () => {
	it("matches by language and script", () => {
		const ids = ["en", "zh-CN", "zh-TW", "fr"] as const;
		const wanted = { "en-NZ": "en", zh: "zh-CN", "zh-SG": "zh-CN", "zh-HK": "zh-TW", "zh-Hant": "zh-TW", "ZH-tw": "zh-TW", "fr-CA": "fr", de: undefined, "not a tag": undefined, "": undefined };
		for (const [tag, id] of Object.entries(wanted)) expect(matchLocale(tag, ids), tag).toBe(id);
	});
});

describe("formats", () => {
	const at = "2026-12-22T01:05:00Z";
	const utc = { timeZone: "UTC" };
	const plain = (s: string) => s.replace(/[\u202f\u00a0]/g, " ");

	it("follows the language, and the product's region", async () => {
		const i18n = make({ regions: { en: "en-NZ" } });
		expect(i18n.formatDate(at, utc)).toBe("22 Dec 2026");
		expect(plain(i18n.formatTime(at, utc))).toBe("1:05 am");
		await i18n.setLocale("zh-CN");
		expect(i18n.formatDate(at, utc)).toBe("2026年12月22日");
		expect(i18n.formatTime(at, utc)).toMatch(/^0?1:05$/);
	});

	it("shows a calendar day as that day in every time zone", () => {
		expect(make().formatDate("2026-12-22", { timeZone: "America/Los_Angeles" })).toBe("Dec 22, 2026");
	});

	it("writes sizes in 1024s or 1000s, moving up a unit after rounding", () => {
		const { formatBytes } = make();
		expect([0, 512, 1536, 13_002_342, 1024 ** 2 - 1].map((n) => plain(formatBytes(n)))).toEqual(["0 B", "512 B", "1.5 kB", "12.4 MB", "1 MB"]);
		expect(plain(formatBytes(1_500_000, { base: 1000 }))).toBe("1.5 MB");
	});

	it("says how long ago, to the nearest unit", async () => {
		const i18n = make();
		const now = Date.parse(at);
		const ago = (ms: number) => i18n.relativeTime(new Date(now - ms), now);
		expect([0, 20_000, 120_000, 3 * 3_600_000, 86_400_000, 14 * 86_400_000, -3_600_000].map(ago)).toEqual([
			"now", "now", "2 minutes ago", "3 hours ago", "yesterday", "2 weeks ago", "in 1 hour",
		]);
		await i18n.setLocale("zh-CN");
		expect(ago(120_000)).toBe("2分钟前");
	});

	it('gives "" for nothing and for what it can\'t read', () => {
		const i18n = make();
		expect([i18n.formatDate(null), i18n.formatDate("soon"), i18n.formatTime(undefined), i18n.formatNumber(NaN), i18n.formatBytes(null), i18n.formatBytes(-1), i18n.relativeTime("")]).toEqual(["", "", "", "", "", "", ""]);
	});
});

describe("errorText", () => {
	it("reads the kit's answer and the code, msg and payload envelope: reason first, then code", async () => {
		const i18n = make();
		await i18n.setLocale("zh-CN");
		expect(i18n.errorText({ error: "not_found" })).toBe("已不存在。");
		expect(i18n.errorText(Object.assign(new Error("404: gone"), { code: "not_found", msg: "gone" }))).toBe("已不存在。");
		// This language has no text for the reason: English, with the answer's field in it.
		expect(i18n.errorText({ code: "bad_request", msg: "taken", payload: { reason: "name_taken", name: "web-1" } })).toBe("web-1 is taken.");
	});

	it("falls back to the server's sentence, then to a general one", async () => {
		const i18n = make();
		expect(i18n.errorText({ error: "teapot", message: "I am a teapot." })).toBe("I am a teapot.");
		expect(i18n.errorText(new TypeError("Failed to fetch"))).toBe(kitEnglish.error_general);
		expect(i18n.errorText(undefined)).toBe(kitEnglish.error_general);
		await i18n.setLocale("zh-CN");
		expect(i18n.errorText({ error: "teapot" })).toBe(kitChinese.error_general);
	});
});

describe("LanguageSwitch", () => {
	const choose = (select: HTMLSelectElement, id: string) => {
		select.value = id;
		select.dispatchEvent(new Event("change", { bubbles: true }));
		flushSync();
	};

	it("is a select of the languages, each marked as its own, that switches at once", async () => {
		const i18n = make();
		app = mount(LanguageSwitch, { target: document.body, props: { i18n } });
		const select = document.querySelector("select")!;
		expect(select.getAttribute("aria-label")).toBe("Language");
		expect([...select.options].map((o) => [o.value, o.lang, o.textContent])).toEqual([["en", "en", "English"], ["zh-CN", "zh-CN", "简体中文"], ["ja", "ja", "日本語"]]);
		choose(select, "zh-CN");
		await settle();
		expect(i18n.locale).toBe("zh-CN");
		expect(select.value).toBe("zh-CN");
		expect(select.getAttribute("aria-label")).toBe("语言");
	});

	it("shows the choice while it loads, and goes back with a message when it fails", async () => {
		let fail = (_: Error) => {};
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": () => new Promise<never>((_, reject) => (fail = reject)) } });
		app = mount(LanguageSwitch, { target: document.body, props: { i18n } });
		const select = document.querySelector("select")!;
		choose(select, "zh-CN");
		expect([select.value, select.getAttribute("aria-busy")]).toEqual(["zh-CN", "true"]);
		fail(new Error("offline"));
		await settle();
		expect([select.value, select.getAttribute("aria-busy")]).toEqual(["en", "false"]);
		expect(document.querySelector('[role="alert"]')?.textContent).toBe(kitEnglish.language_failed);
	});

	it("is a submenu in the account menu, where a select would lose the arrow keys", async () => {
		const i18n = createI18n({ key: "t.locale", base, locales: { "zh-CN": chinese, ja: japanese } });
		app = mount(AccountMenu, { target: document.body, props: { user: { name: "Ada" }, i18n, onsignout: () => {} } });
		await settle();
		const press = (el: Element, key: string) => el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
		press(document.querySelector("[data-slot=account-menu] button")!, "Enter");
		await settle();
		const row = document.querySelector<HTMLElement>("[data-slot=dropdown-menu-sub-trigger]")!;
		expect(document.querySelector("[role=menu] select")).toBeNull();
		expect(row.textContent?.replace(/\s+/g, " ").trim()).toBe("Language English");
		row.focus();
		press(row, "ArrowRight");
		await settle();
		const items = [...document.querySelectorAll<HTMLElement>("[role=menuitemradio]")];
		expect(items.map((el) => el.textContent?.trim())).toEqual(["English", "简体中文", "日本語"]);
		items[1].click();
		await settle();
		expect(i18n.locale).toBe("zh-CN");
		expect(row.textContent?.replace(/\s+/g, " ").trim()).toBe("语言 简体中文");
	});

	it("shows nothing while the product has one language, in the account menu too", async () => {
		const i18n = createI18n({ key: "t.locale", base, locales: {} });
		app = mount(LanguageSwitch, { target: document.body, props: { i18n } });
		expect(document.querySelector("select")).toBeNull();
		unmount(app);
		app = mount(AccountMenu, { target: document.body, props: { user: { name: "Ada" }, i18n, onsignout: () => {} } });
		await settle();
		openSheet();
		await settle();
		expect(document.querySelector('[role="dialog"]')?.textContent).toContain("Sign out");
		expect(document.body.textContent).not.toContain("Language");
	});
});

describe("LanguageLinks", () => {
	const languages = [
		{ id: "en", label: "English", href: "#en" },
		{ id: "zh-CN", label: "简体中文", href: "#zh-cn" },
	];
	const show = (props = {}) => {
		app = mount(LanguageLinks, { target: document.body, props: { languages, current: "zh-CN", ...props } });
		flushSync();
		return document.querySelector("details")!;
	};

	it("names the current language and links to each language's page", () => {
		const details = show({ label: "语言" });
		const summary = details.querySelector("summary")!;
		expect(summary.textContent?.replace(/\s+/g, " ").trim()).toBe("语言 简体中文");
		expect(summary.querySelector("[lang]")?.getAttribute("lang")).toBe("zh-CN");
		expect(summary.querySelectorAll("svg[aria-hidden=true]")).toHaveLength(2);
		const links = [...details.querySelectorAll("a")];
		expect(links.map((a) => [a.getAttribute("href"), a.lang, a.hreflang, a.getAttribute("aria-current"), a.textContent?.trim()])).toEqual([
			["#en", "en", "en", null, "English"],
			["#zh-cn", "zh-CN", "zh-CN", "page", "简体中文"],
		]);
	});

	it("closes on Escape with the focus back on the button, on a press outside and on a choice", () => {
		const details = show();
		const link = details.querySelector("a")!;
		details.open = true;
		link.focus();
		link.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
		expect([details.open, document.activeElement]).toEqual([false, details.querySelector("summary")]);
		details.open = true;
		document.body.click();
		expect(details.open).toBe(false);
		details.open = true;
		link.click();
		expect(details.open).toBe(false);
	});

	it("shows nothing with one language", () => {
		app = mount(LanguageLinks, { target: document.body, props: { languages: languages.slice(0, 1), current: "en" } });
		expect(document.querySelector("details")).toBeNull();
	});
});

describe("the kit's own text", () => {
	it("is complete in Chinese", () => {
		expect(findTableProblems(kitEnglish, { "zh-CN": kitChinese })).toEqual([]);
		expect(Object.keys(kitChinese).sort()).toEqual(Object.keys(kitEnglish).sort());
		for (const [key, text] of Object.entries(kitChinese)) expect(text.replace(/Google|GitHub|Apple|PNG|JPEG|WebP|Shell|Tab|Ctrl|Shift|Enter/g, "").replace(/\{\w+\}/g, ""), key).not.toMatch(/[A-Za-z]/);
	});

	it("is English for a language the kit has no table for, and the notifications label follows the language", async () => {
		const i18n = make();
		await i18n.setLocale("zh-CN");
		expect(bellLabel(3, 1)).toBe("通知，3 条未读，1 条需要处理");
		await i18n.setLocale("ja");
		expect(kitText("cancel")).toBe("Cancel");
		expect(bellLabel(3, 1)).toBe("Notifications, 3 unread, 1 need action");
	});

	/** What a person reads or hears on the page. */
	function words(): string[] {
		const found: string[] = [];
		for (const el of document.querySelectorAll("body *")) {
			if (["SCRIPT", "STYLE", "OPTION"].includes(el.tagName)) continue;
			for (const node of el.childNodes) if (node.nodeType === Node.TEXT_NODE && node.textContent?.trim()) found.push(node.textContent.trim());
			for (const name of ["aria-label", "title", "placeholder", "alt"]) if (el.getAttribute(name)) found.push(el.getAttribute(name)!);
		}
		return found;
	}
	const seen = new Set<string>();

	it.each(PARTS)("%s: English by default, and Chinese as soon as the language changes", async (part) => {
		// The filter bar has its sheet on phones only.
		forcePhone(part === "filters");
		const i18n = make();
		const theme = createTheme({ key: "t.theme" });
		app = mount(KitTextFixture, { target: document.body, props: { part, i18n, theme } });
		await settle();
		if (part === "account" || part === "filters") openSheet();
		if (part === "copy") document.querySelector("button")!.click();
		await settle();
		const english = words();
		expect(english.some((s) => /[A-Za-z]{2,}/.test(s))).toBe(true);
		await i18n.setLocale("zh-CN");
		await settle();
		const translated = words();
		// The return address is an address, Google, GitHub and Apple are names; svelte-sonner adds its shortcut to the toasts' name.
		expect(translated.filter((s) => /[A-Za-z]{2,}/.test(s.replace(/Google|GitHub|Apple/g, "")) && !/^http:/.test(s) && !/ alt\+T$/.test(s))).toEqual([]);
		expect(translated).toHaveLength(english.length);
		for (const s of [...english, ...translated]) seen.add(s);
	});

	it("covers every text: each shows in one of the components above, or needs a press", () => {
		const pressed = ["copied", "copy_failed", "error_general", "language_failed", "sorted_descending", "sort_by", "toast_close", "notifications_unread", "details", "hide_details", "refresh_failed", "users_no_match",
			// Shows only inside sentences: approval-impact.test.svelte.ts and approval-story.test.svelte.ts.
			"approval_claim_agent",
			// Shows once a long text is open: approval-texts.test.svelte.ts.
			"approval_text_hide",
			// Shows in the full view: approval-view.test.svelte.ts.
			"approval_show_less",
			// Shows once the list is open: approval-choices.test.svelte.ts.
			"approval_choices_hide"];
		// The refusals of a name, and the switch's options, which words() leaves out: orgs.test.svelte.ts.
		const orgs = /^org_(error_|account|unnamed)/;
		// The move's dialog and refusals: move-project.test.svelte.ts.
		const moves = /^move_(?!to$|project$)/;
		// The dialogs and refusals of a project's people and visibility: project-people.test.svelte.ts.
		const projects = /^convert_|^project_error_|^person_unnamed$|^people_(add_|all_added|ask|choose|email|end_|invite|joins|leave_|new|person|remove_(confirm|title)|role$)|^role_\w+_note$|^visibility_(confirm|\w+_(message|title))$/;
		// The account cards' refusals and later views: sign-in.test.svelte.ts walks through them.
		const afterSending = /^signin_(add|agreement|error|first|mail|link_dead|reset_done|unverified)_|^signin_(forgot_sent|get_link|new_password|password_for|password_hint|link_checking|reset_submit|reset_title|signup_sent(_owner)?|verify_sent|verify_submit|verify_title)$/;
		// What stands in the way of a deletion, and what comes after it: account-deletion.test.svelte.ts.
		const deletion = /^deletion_(check|checking|confirm|lead_day|leaving|mismatch|need_\w+|scheduled_lead|started|try_again)$|^signin_contact$/;
		// What a badge's tip says was proved: verified-badge.test.svelte.ts.
		const badges = /^verified_/;
		// The dialogs of the sign-in methods, and the lists' separator: sign-in-methods.test.svelte.ts.
		const methods = /^methods_(add_lead|again_\w+|comma|continue|email_(add|lead|remove_lead|sent)|help_\w+|remove_lead|remove_title|removed)$/;
		// A restore's question and refusals, older versions that did not load, and the options, which words() leaves out: version-history.test.svelte.ts.
		const versions = /^version_(conflict|empty|option|restore_(failed|message|title))$|^versions_older_failed$/;
		// What a press brings in the comments, closed threads and refusals: comments.test.svelte.ts.
		const comments = /^comment_(closed|closed_by|delete_message|delete_title|error\w*|reopen|your_answer)$|^comments_closed(_hide|_more|_none)?$/;
		// The check on a busy day: human-check.test.svelte.ts.
		const humans = /^human_check/;
		// A running reply and the refusals: chat.test.svelte.ts; a decision that failed and the follow-ups: chat-action.test.svelte.ts.
		const chats = /^chat_(action_cancel_lost|action_no_answer|action_passkey_failed|follow_\w+|answer_ready|keep\w*|back|busy|ended|limit\w*|responding|rested|stop|too_long)$/;
		// The question before a chat is deleted, and the refusals: help-page.test.svelte.ts.
		const past = /^chats_(delete_\w+|open_failed)$/;
		// The dialogs of the own picture, what comes after a press, and the refusals: profile.test.svelte.ts.
		const profile = /^profile_(error_\w+|name_saved|picture_(removed|save|saved)|place_\w+|remove_\w+|zoom)$/;
		// The microphone, its states and what went wrong: dictation.test.svelte.ts.
		const dictation = /^dictation_/;
		// Commands and log lines as they come, and a lost connection: live-output.test.svelte.ts.
		const outputs = /^output_/;
		// The page behind a section of the server settings: server-settings.test.svelte.ts.
		const server = /^server_setting_/;
		// A terminal, its keys and the question before a paste: terminal.test.svelte.ts.
		const terminals = /^terminal_/;
		const matches = (text: string) => {
			const pattern = new RegExp(`^${text.replace(/[.*+?^$()|[\]\\]/g, "\\$&").replace(/\{\w+\}/g, ".*")}`);
			return [...seen].some((s) => pattern.test(s));
		};
		expect(Object.entries(kitEnglish).filter(([key, text]) => !pressed.includes(key) && !afterSending.test(key) && !orgs.test(key) && !moves.test(key) && !projects.test(key) && !deletion.test(key) && !badges.test(key) && !methods.test(key) && !versions.test(key) && !comments.test(key) && !humans.test(key) && !chats.test(key) && !dictation.test(key) && !past.test(key) && !profile.test(key) && !outputs.test(key) && !server.test(key) && !terminals.test(key) && !matches(text)).map(([key]) => key)).toEqual([]);
	});
});
