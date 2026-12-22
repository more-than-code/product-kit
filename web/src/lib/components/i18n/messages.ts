/** A language's text: one flat table of keys. `{name}` in a text is a value the caller passes. */
export type Messages = Readonly<Record<string, string>>;

/** The values a text names; `count` also picks the plural form. */
export type MessageValues = Readonly<Record<string, string | number>>;

type PluralBase<Key extends string, All extends string = Key> = Key extends `${infer Name}_other`
	? `${Name}_one` extends All
		? Name
		: never
	: never;

/** The keys `t` takes: the English table's, and `hosts_count` where it has `hosts_count_one` and `hosts_count_other`. */
export type MessageKey<Base> = (keyof Base & string) | PluralBase<keyof Base & string>;

/** Writes the values into a text. A name with no value stays as written; a value is never read for names. */
export function fill(text: string, values?: MessageValues): string {
	if (!values) return text;
	return text.replace(/\{([^{}]+)\}/g, (written, name: string) => (Object.hasOwn(values, name) ? String(values[name]) : written));
}

/** Whether the English table has `key` in a singular and a plural form. */
export function isPlural(base: Messages, key: string): boolean {
	return Object.hasOwn(base, `${key}_one`) && Object.hasOwn(base, `${key}_other`);
}

const rules = new Map<string, Intl.PluralRules>();

function category(locale: string, count: number): Intl.LDMLPluralRule {
	let found = rules.get(locale);
	if (!found) rules.set(locale, (found = new Intl.PluralRules(locale)));
	return found.select(count);
}

/**
 * The text of `key` in `table`, else in English, else the key itself. With a `count` value and a key
 * that English has as `_one` and `_other`, the form is the one the language uses for that number.
 */
export function translate(base: Messages, table: Messages, locale: string, key: string, values?: MessageValues): string {
	const count = values?.count === undefined || values.count === "" ? NaN : Number(values.count);
	if (Number.isFinite(count) && isPlural(base, key)) {
		const text = table[`${key}_${category(locale, count)}`] ?? table[`${key}_other`] ?? base[`${key}_${category("en", count)}`];
		return fill(text, values);
	}
	return fill(table[key] ?? base[key] ?? key, values);
}
