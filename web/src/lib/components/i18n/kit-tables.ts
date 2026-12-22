import { en, type KitMessages, type KitTable } from "./kit-en.js";
import { zhCN } from "./kit-zh-cn.js";
import { matchLocale } from "./match-locale.js";

/** The languages the kit has its own text in, beside English. A product gives the others (`createI18n`'s `kit`). */
const KIT_TABLES: Record<string, KitTable> = { "zh-CN": zhCN };

/** What a language has of the kit's text: the product's `own`, and the kit's table for the rest where it has one. */
export function kitMessages(locale: string, own: KitMessages = {}): KitMessages {
	const builtIn = matchLocale(locale, Object.keys(KIT_TABLES));
	// A key set to undefined is a text left out: it must not cover the one under it.
	const given = Object.fromEntries(Object.entries(own).filter(([, text]) => text !== undefined));
	return { ...(builtIn && KIT_TABLES[builtIn]), ...given };
}

/** The whole table for a language: English where nothing else has the text. */
export function kitTable(locale: string, own?: KitMessages): KitTable {
	return { ...en, ...kitMessages(locale, own) };
}
