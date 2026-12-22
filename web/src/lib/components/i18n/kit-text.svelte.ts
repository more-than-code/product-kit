import { en, type KitTable, type KitTextKey } from "./kit-en.js";
import { fill, type MessageValues } from "./messages.js";

// English until a product's `createI18n` sets another language. The other tables come in with
// `createI18n`, so a product that does not translate does not download them.
let table = $state.raw<KitTable>(en);

/**
 * The kit's own text in the current language, for its components. Read it where it is shown, or in a
 * `$derived`, never as a prop's default: Svelte keeps a default's first value when the language changes.
 */
export function kitText(key: KitTextKey, values?: MessageValues): string {
	return fill(table[key], values);
}

export function setKitTable(next: KitTable): void {
	table = next;
}
