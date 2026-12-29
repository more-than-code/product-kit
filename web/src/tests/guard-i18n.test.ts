// @vitest-environment node
// The kit guard's i18n rule: a text a language lacks, and English typed into a translated page.
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it } from "vitest";
import { kitEnglish } from "../lib/components/i18n/index.js";
import { checkKitGuard, findKitTextProblems, findTableProblems, findUntranslated, type GuardI18n } from "../lib/guard/index.js";
import { routePath } from "../lib/guard/decision-page.js";

const found = (source: string, words?: string[]) => findUntranslated(source, words).map((h) => h.match);

describe("findTableProblems", () => {
	it("reports a missing and an empty text, by language", () => {
		expect(findTableProblems({ a: "A", b: "B", c: "" }, { "zh-CN": { a: " ", c: "" }, ja: { a: "あ", b: "い", c: "" } })).toEqual([
			{ locale: "zh-CN", key: "a", detail: "the text for a is empty" },
			{ locale: "zh-CN", key: "b", detail: "no text for b" },
		]);
	});

	it("asks for the singular only where the language has one", () => {
		const base = { hosts_one: "{count} host", hosts_other: "{count} hosts" };
		const other = { hosts_other: "{count}" };
		expect(findTableProblems(base, { "zh-CN": other, fr: other }).map((p) => [p.locale, p.key])).toEqual([["fr", "hosts_one"]]);
		expect(findTableProblems(base, { "zh-CN": { hosts_one: "{count}" } }).map((p) => p.key)).toEqual(["hosts_other"]);
		// No plural without both forms: `one` is just the end of a name.
		expect(findTableProblems({ pick_one: "Pick one" }, { "zh-CN": {} }).map((p) => p.key)).toEqual(["pick_one"]);
	});

	it("reports a value the English text does not name, not one the translation leaves out", () => {
		const base = { a: "{name} on {host}", n_one: "One host", n_other: "{count} hosts" };
		expect(findTableProblems(base, { fr: { a: "{nom} : {host}", n_one: "{count} hôte", n_other: "{count} hôtes" } }).map((p) => p.detail)).toEqual([
			"a names {nom}, which the English text does not",
		]);
		expect(findTableProblems({ a: "A" }, { fr: { a: "{pip}" } }, ["pip"])).toEqual([]);
	});
});

describe("findKitTextProblems", () => {
	it("reports each kit text a language lacks, with its English, but not one the kit has itself", () => {
		const { cancel: _, ...rest } = kitEnglish;
		expect(findKitTextProblems(["zh-CN", "zh-TW"], { "zh-TW": rest })).toEqual([
			{ locale: "zh-TW", key: "cancel", detail: 'kit text: no text for cancel ("Cancel")' },
		]);
		expect(findKitTextProblems(["ja"], {})).toHaveLength(Object.keys(kitEnglish).length);
	});

	it("reports an empty text and a value the kit does not fill in", () => {
		const kit = { "zh-CN": { cancel: "", selected_count: "已选 {n} 项" } };
		expect(findKitTextProblems(["zh-CN"], kit).map((p) => p.key)).toEqual(["cancel", "selected_count"]);
	});
});

describe("findUntranslated", () => {
	it("reports text between tags, in blocks too, with its line", () => {
		const source = "<script>const x = 'Not seen';</script>\n<p>\n\tHello there\n</p>\n{#if a}<b>Yes</b>{:else}<b>{t('no')}</b>{/if}\n{#each l as i}Row{/each}{#snippet s()}Part{/snippet}\n<style>p { color: red }</style>";
		expect(findUntranslated(source)).toEqual([
			{ line: 3, match: "Hello there" },
			{ line: 5, match: "Yes" },
			{ line: 6, match: "Row" },
			{ line: 6, match: "Part" },
		]);
	});

	it("reports the attributes and component props a person reads, and no others", () => {
		expect(found('<input placeholder="Your name" class="big one" name="first" type="text" aria-label="Name" />')).toEqual(["Your name", "Name"]);
		expect(found('<Confirm title="Remove it?" confirmLabel="Remove" variant="destructive" id="rm" /><Card.Title class="wide" />')).toEqual(["Remove it?", "Remove"]);
	});

	it("reports strings an expression shows, not the ones it passes on", () => {
		expect(found("{busy ? 'Saving' : t('save')}{name ?? 'Nobody'}{`${n} hosts`}<X label={on ? 'Turn off' : 'Turn on'} />")).toEqual([
			"Saving", "Nobody", "hosts", "Turn off", "Turn on",
		]);
		expect(found("{t('hello')}{format(at, 'short')}{kind === 'host' ? a : b}{kind === 'x' && t('y')}{map['key']}")).toEqual([]);
	});

	it("leaves code, addresses, marked text, listed names and what is not a word alone", () => {
		expect(found('<code>example login</code><pre>npm run</pre><kbd>Esc</kbd><b translate="no">Acme Ltd</b><a href="/">https://example.com/docs</a> x 12 · 简体')).toEqual([]);
		expect(found("Example 登录 GitHub", ["Example", "GitHub"])).toEqual([]);
		expect(found("GitHub login", ["GitHub"])).toEqual(["GitHub login"]);
	});

	it("finds none in the kit's own components", () => {
		const lib = fileURLToPath(new URL("../lib/", import.meta.url));
		const files = (readdirSync(lib, { recursive: true }) as string[]).filter((f) => f.endsWith(".svelte"));
		expect(files.length).toBeGreaterThan(100);
		expect(files.flatMap((f) => found(readFileSync(join(lib, f), "utf8")).map((match) => `${f}: ${match}`))).toEqual([]);
	});
});

describe("checkKitGuard with i18n", () => {
	let root = "";
	afterEach(() => rmSync(root, { recursive: true, force: true }));
	function check(files: Record<string, string>, i18n?: Partial<GuardI18n>, allow?: Record<string, string>) {
		root = mkdtempSync(join(tmpdir(), "kit-guard-i18n-"));
		for (const [path, text] of Object.entries(files)) {
			mkdirSync(dirname(join(root, path)), { recursive: true });
			writeFileSync(join(root, path), text);
		}
		// Every page is a top page here: breadcrumbs have a test file of their own.
		return checkKitGuard({ root, topPages: Object.keys(files).flatMap((file) => routePath(file) ?? []), allow, i18n: i18n && { base: { a: "A" }, locales: { "zh-CN": { a: "甲" } }, folders: ["src/routes/login"], ...i18n } });
	}
	const files = { "src/routes/login/+page.svelte": "<p>Sign in</p>", "src/routes/login-old/+page.svelte": "<p>Old</p>" };

	it("is off until the product passes its translations", () => {
		expect(check(files)).toEqual([]);
	});

	it("checks the tables, and the listed folders only", () => {
		expect(check(files, { locales: { "zh-CN": {} } })).toEqual([
			{ rule: "i18n", file: "src/routes/login/+page.svelte", line: 1, detail: '"Sign in" is typed in: give it a key and show it with t()' },
			{ rule: "i18n", file: "zh-CN", detail: "no text for a" },
		]);
	});

	it("checks the kit's texts only for a product that passes them, in every language it has", () => {
		const locales = { "zh-CN": { a: "甲" }, "zh-TW": { a: "甲" } };
		expect(check(files, { locales, folders: [] })).toEqual([]);
		rmSync(root, { recursive: true, force: true });
		expect(check(files, { locales, folders: [], kit: {} })).toHaveLength(Object.keys(kitEnglish).length);
		rmSync(root, { recursive: true, force: true });
		expect(check(files, { locales, folders: [], kit: { "zh-TW": kitEnglish } })).toEqual([]);
	});

	it("takes an exception with its reason, and reports one that matches nothing", () => {
		const key = "i18n:src/routes/login/+page.svelte";
		expect(check(files, {}, { [key]: "moves with #12" })).toEqual([]);
		rmSync(root, { recursive: true, force: true });
		expect(check(files, { folders: [] }, { [key]: "done" }).map((v) => v.rule)).toEqual(["unused-allow"]);
	});

	it("fails on a folder that is not there", () => {
		expect(() => check(files, { folders: ["src/routes/logn"] })).toThrow("no src/routes/logn, listed in i18n.folders");
	});
});
