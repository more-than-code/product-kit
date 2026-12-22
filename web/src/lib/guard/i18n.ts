/**
 * The guard's `i18n` rule (README, "Translation"), for a product that has its text in `createI18n`
 * tables. It is off until the product passes its tables, and it reports
 *
 * - a text a language does not have yet, or has empty. A counted text (`hosts_one`, `hosts_other`)
 *   needs `_other` in every language, and `_one` only where the language has a singular, so Chinese
 *   needs one form;
 * - for a product that passes `kit`, the same for the kit's own text, so a kit release that adds one is
 *   noticed. A text the kit has in that language itself is not missing;
 * - a translation that names a value (`{name}`) the English text does not, which would show as written;
 * - English typed into a `.svelte` file in the folders the product has translated: text between tags,
 *   and attributes and component props a person reads (`title`, `placeholder`, `emptyText`).
 *
 * Text in `<code>`, `<pre>`, `<kbd>` and `<samp>`, in an element marked `translate="no"`, and web and
 * mail addresses are left alone, and so are the names the product lists in `words`. Text set in a
 * `<script>` (a toast, a table's columns) is not seen: a static check cannot tell it from an id, so
 * review holds that.
 */
import { parse, type AST } from "svelte/compiler";
import { en as kitEnglish, type KitMessages } from "../components/i18n/kit-en.js";
import { kitMessages } from "../components/i18n/kit-tables.js";
import { isPlural, type Messages } from "../components/i18n/messages.js";
import { attribute, isElement, some, type Element, type Node } from "./page-actions.js";

export type GuardI18n = {
	/** The English table, as passed to `createI18n`. */
	base: Messages;
	/** The other languages' tables by id (`zh-CN`), imported, not as loaders. */
	locales: Readonly<Record<string, Messages>>;
	/**
	 * The kit's own text by language, as passed to `createI18n`, imported, not as loaders. Turns on the check
	 * of the kit's texts, in every language of `locales`; `{}` lists what each one still shows in English.
	 */
	kit?: Readonly<Record<string, KitMessages>>;
	/** The folders (or single files) whose pages are translated, relative to `root`: `src/routes/login`. */
	folders: readonly string[];
	/** Names that stay as they are in every language: `Deploybot`, `GitHub`. */
	words?: readonly string[];
	/** Values the product fills in every text, so a translation may name them where the English does not. */
	values?: readonly string[];
};

export type TableProblem = { locale: string; key: string; detail: string };
export type UntranslatedText = { line: number; match: string };

const names = (text: string): string[] => [...text.matchAll(/\{([^{}]+)\}/g)].map((m) => m[1]);

/** What each language's table lacks, or has that the English one does not back. `values` may be named in any text. */
export function findTableProblems(base: Messages, locales: Readonly<Record<string, Messages>>, values: readonly string[] = []): TableProblem[] {
	const found: TableProblem[] = [];
	for (const [locale, table] of Object.entries(locales)) {
		const singular = new Intl.PluralRules(locale).resolvedOptions().pluralCategories.includes("one");
		for (const key of Object.keys(base)) {
			const counted = /^(.+)_(one|other)$/.exec(key);
			const plural = counted !== null && isPlural(base, counted[1]);
			const text = table[key];
			if (text === undefined) {
				if (!plural || counted[2] === "other" || singular) found.push({ locale, key, detail: `no text for ${key}` });
				continue;
			}
			if (text.trim() === "" && base[key].trim() !== "") {
				found.push({ locale, key, detail: `the text for ${key} is empty` });
				continue;
			}
			const english = plural ? `{count}${base[`${counted[1]}_one`]}${base[`${counted[1]}_other`]}` : base[key];
			const known = new Set([...values, ...names(english)]);
			for (const name of new Set(names(text))) {
				if (!known.has(name)) found.push({ locale, key, detail: `${key} names {${name}}, which the English text does not` });
			}
		}
	}
	return found;
}

/** The kit's own texts each language still shows in English, or that name a value the kit does not fill in. */
export function findKitTextProblems(locales: readonly string[], kit: Readonly<Record<string, KitMessages>>): TableProblem[] {
	const tables = Object.fromEntries(locales.map((locale) => [locale, kitMessages(locale, kit[locale])]));
	return findTableProblems(kitEnglish, tables as Record<string, Messages>).map((problem) => ({
		...problem,
		detail: `kit text: ${problem.detail} ("${kitEnglish[problem.key as keyof typeof kitEnglish]}")`,
	}));
}

const NOT_PROSE = new Set(["code", "pre", "kbd", "samp", "script", "style"]);
/** What a browser shows or reads out, on an element. */
const READ = new Set(["title", "aria-label", "aria-description", "aria-roledescription", "aria-valuetext", "placeholder", "alt", "label"]);
/** The same on a component, by the names the kit's and shadcn's props have. */
const READ_PROP = /^(title|label|description|heading|hint|text|message|placeholder|alt|aria-(label|description|roledescription|valuetext))$|(Title|Label|Description|Heading|Hint|Text|Message|Placeholder)$/;
const ADDRESS = /\bhttps?:\/\/\S+|\S+@\S+\.\S+/g;

const escaped = (word: string) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** English a person would read in one `.svelte` source, outside its script. */
export function findUntranslated(source: string, words: readonly string[] = []): UntranslatedText[] {
	const found: UntranslatedText[] = [];
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const kept = words.length > 0 ? new RegExp(`(?<![A-Za-z])(?:${words.map(escaped).join("|")})(?![A-Za-z])`, "g") : null;

	const text = (value: string, at: number) => {
		let rest = value.replace(ADDRESS, " ");
		if (kept) rest = rest.replace(kept, " ");
		if (!/[A-Za-z]{2,}/.test(rest)) return;
		const start = at + (value.length - value.trimStart().length);
		const shown = value.trim().replace(/\s+/g, " ");
		found.push({ line: line(start), match: shown.length > 60 ? `${shown.slice(0, 57)}...` : shown });
	};

	/** The strings an expression can show as they are: `busy ? "Saving" : "Save"`, `${n} hosts`. Not a call's arguments. */
	const shown = (node: unknown) => {
		const n = node as Node & Record<string, unknown>;
		if (n.type === "Literal" && typeof n.value === "string") text(n.value, n.start);
		else if (n.type === "TemplateLiteral") {
			for (const part of n.quasis as (Node & { value: { cooked?: string } })[]) text(part.value.cooked ?? "", part.start);
			for (const part of n.expressions as Node[]) shown(part);
		} else if (n.type === "ConditionalExpression") {
			shown(n.consequent);
			shown(n.alternate);
		} else if (n.type === "LogicalExpression" || (n.type === "BinaryExpression" && n.operator === "+")) {
			if (n.operator !== "&&") shown(n.left);
			shown(n.right);
		}
	};

	const isRead = (el: Element, name: string) => (/^[A-Z]|\./.test(el.name) ? READ_PROP.test(name) : READ.has(name));

	const element = (el: Element) => {
		if (NOT_PROSE.has(el.name) || some(attribute(el, "translate"), (n) => n.type === "Text" && n.data === "no")) return;
		for (const a of el.attributes) {
			if (a.type !== "Attribute" || a.value === true || !isRead(el, a.name)) continue;
			for (const part of Array.isArray(a.value) ? a.value : [a.value]) value(part);
		}
		walk(el.fragment);
	};

	const value = (part: AST.Text | AST.ExpressionTag) => {
		if (part.type === "Text") text(part.data, part.start);
		else shown(part.expression);
	};

	const walk = (fragment: AST.Fragment | null | undefined) => {
		for (const n of (fragment?.nodes ?? []) as unknown as Node[]) {
			if (n.type === "Text" || n.type === "ExpressionTag") value(n as unknown as AST.Text | AST.ExpressionTag);
			else if (isElement(n)) element(n);
			// A block ({#if}, {#each}, {#snippet}): its branches are the fragments right under it.
			else for (const child of Object.values(n)) if (isFragment(child)) walk(child);
		}
	};

	walk(parse(source, { modern: true }).fragment);
	return found.sort((a, b) => a.line - b.line);
}

const isFragment = (value: unknown): value is AST.Fragment => typeof value === "object" && value !== null && (value as Node).type === "Fragment";
