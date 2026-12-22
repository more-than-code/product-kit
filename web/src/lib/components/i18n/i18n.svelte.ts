import { readAnswer } from "./error-text.js";
import { createFormats, type Formats } from "./format.js";
import { en as kitEnglish, type KitTable } from "./kit-en.js";
import { kitText, setKitTable } from "./kit-text.svelte.js";
import { zhCN } from "./kit-zh-cn.js";
import { matchLocale } from "./match-locale.js";
import { translate, type MessageKey, type Messages, type MessageValues } from "./messages.js";

/** A language's table, or a loader that fetches it when the language is first chosen: `() => import("./i18n/zh-CN.js")`. */
export type MessageSource = Messages | (() => Promise<Messages | { default: Messages }>);

export type LocaleChoice = { id: string; label: string };

/** What `LanguageSwitch` and `AccountMenu` need; every `createI18n` object is one. */
export type LanguageChoice = {
	readonly locale: string;
	readonly locales: readonly LocaleChoice[];
	setLocale(locale: string): Promise<void>;
};

export type I18n<Base extends Messages = Messages, Id extends string = string> = Formats & {
	/** The current language; reactive. */
	readonly locale: Id;
	/** English first, then the product's languages in its order, each under its own name. */
	readonly locales: readonly { id: Id; label: string }[];
	isLocale(value: unknown): value is Id;
	/**
	 * Applies the saved choice, else (with `detect`) the browser's language. Call it in the root
	 * layout's `load` and wait for it, so the first render is in that language; on a prerendered page
	 * call it after mount instead, since the page must hydrate in the English it was built with.
	 * Never rejects: a language that can't be loaded leaves English, and stays saved for the next visit.
	 */
	start(): Promise<void>;
	/** Shows and saves a language; at once unless it has to load first. Rejects when it can't be loaded, changing nothing. */
	setLocale(locale: Id): Promise<void>;
	/** The text of a key in the current language, else in English. */
	t(key: MessageKey<Base>, values?: MessageValues): string;
	/** The same in a named language; English until that language has loaded. */
	tIn(locale: string, key: MessageKey<Base>, values?: MessageValues): string;
	/** Whether the English table has a key made at run time (`problem_${kind}`). */
	has(key: string): key is keyof Base & string;
	/** The sentence for an API refusal, from the keys `error_<code>_<reason>` and `error_<code>` (README, "Translation"). */
	errorText(error: unknown): string;
};

/** Each language under its own name, where the browser's own word is not the usual one in a menu. */
const NAMES: Record<string, string> = { en: "English", fr: "Français", "zh-CN": "简体中文", "zh-TW": "繁體中文" };

/** The kit's own text by language. Any other language shows it in English. */
const KIT_TABLES: Record<string, KitTable> = { "zh-CN": zhCN };

function ownName(id: string): string {
	return NAMES[id] ?? new Intl.DisplayNames([id], { type: "language" }).of(id) ?? id;
}

function readSaved(key: string): string | null {
	try {
		return typeof localStorage === "undefined" ? null : localStorage.getItem(key);
	} catch {
		return null; // Storage turned off: the choice lasts for this page only.
	}
}

function save(key: string, locale: string): void {
	try {
		if (typeof localStorage !== "undefined") localStorage.setItem(key, locale);
	} catch {
		// Full or refused: the choice still applies to this page.
	}
}

/**
 * A product's translations. Call it once, in one module, and export `t` from it. English is the
 * base table and the default: it types the keys, and any text another language lacks shows in it.
 * Lifted from Tutored's `src/lib/i18n.svelte.ts` (Product Kit 134z).
 */
export function createI18n<const Base extends Messages, Id extends string>({
	key,
	base,
	locales: sources,
	detect = false,
	regions = {},
}: {
	/** The `localStorage` key that keeps the choice. */
	key: string;
	/** The English table. */
	base: Base;
	/** The other languages by id (`zh-CN`), in the order the switcher shows them. */
	locales: Readonly<Record<Id, MessageSource>>;
	/** With no saved choice, start in the browser's language when there is one here. Default: English. */
	detect?: boolean;
	/** The region whose dates and numbers a language uses: `{ en: "en-NZ" }`. */
	regions?: Partial<Record<NoInfer<Id> | "en", string>>;
}): I18n<Base, Id | "en"> {
	type Locale = Id | "en";
	const ids: Locale[] = ["en", ...(Object.keys(sources) as Id[]).filter((id) => (id as string) !== "en")];
	const locales = ids.map((id) => ({ id, label: ownName(id) }));
	const tables = new Map<string, Messages>([["en", base]]);
	for (const id of ids) {
		const source = id === "en" ? base : sources[id as Id];
		if (typeof source !== "function") tables.set(id, source);
	}
	let locale = $state<Locale>("en");
	/** Counts the choices, so a slow load does not undo a later one. */
	let choices = 0;

	const isLocale = (value: unknown): value is Locale => typeof value === "string" && (ids as string[]).includes(value);

	function show(next: Locale): void {
		locale = next;
		const kit = matchLocale(next, Object.keys(KIT_TABLES));
		setKitTable(kit ? KIT_TABLES[kit] : kitEnglish);
		if (typeof document !== "undefined") document.documentElement.lang = next;
	}

	/** Runs `then` once the language's table is here: now, when it is. */
	function withTable(next: Locale, then: () => void): Promise<void> {
		const choice = ++choices;
		if (tables.has(next)) {
			then();
			return Promise.resolve();
		}
		const load = sources[next as Id] as () => Promise<Messages | { default: Messages }>;
		return load().then((loaded) => {
			tables.set(next, typeof loaded.default === "object" ? loaded.default : (loaded as Messages));
			if (choice === choices) then();
		});
	}

	function setLocale(next: Locale): Promise<void> {
		if (!isLocale(next)) return Promise.reject(new Error(`i18n: no language ${String(next)}`));
		return withTable(next, () => {
			show(next);
			save(key, next);
		});
	}

	function start(): Promise<void> {
		const saved = readSaved(key);
		const found = isLocale(saved)
			? saved
			: detect && typeof navigator !== "undefined"
				? matchLocale(navigator.languages?.[0] ?? navigator.language, ids)
				: undefined;
		const first = found ?? "en";
		return withTable(first, () => show(first)).catch((error: unknown) => {
			console.warn(`i18n: could not load ${first}`, error);
		});
	}

	const has = (name: string): name is keyof Base & string => Object.hasOwn(base, name);

	function tIn(id: string, name: MessageKey<Base>, values?: MessageValues): string {
		return translate(base, tables.get(id) ?? base, id, name, values);
	}

	const t = (name: MessageKey<Base>, values?: MessageValues): string => tIn(locale, name, values);

	function errorText(error: unknown): string {
		const { code, reason, message, values } = readAnswer(error);
		if (code) {
			if (reason && has(`error_${code}_${reason}`)) return t(`error_${code}_${reason}` as MessageKey<Base>, values);
			if (has(`error_${code}`)) return t(`error_${code}` as MessageKey<Base>, values);
		}
		if (message) return message;
		return has("error_general") ? t("error_general") : kitText("error_general");
	}

	return {
		get locale() {
			return locale;
		},
		locales,
		isLocale,
		start,
		setLocale,
		t,
		tIn,
		has,
		errorText,
		...createFormats(() => regions[locale] ?? locale),
	};
}
