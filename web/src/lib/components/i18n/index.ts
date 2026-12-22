import Root from "./language-switch.svelte";
import LanguageLinks from "./language-links.svelte";

export { Root, Root as LanguageSwitch, LanguageLinks };
export type { LanguageLink } from "./language-links.js";
export { createI18n, type I18n, type KitSource, type LanguageChoice, type LocaleChoice, type MessageSource } from "./i18n.svelte.js";
export { matchLocale } from "./match-locale.js";
export { en as kitEnglish, type KitMessages, type KitTextKey } from "./kit-en.js";
export type { DateInput, Formats } from "./format.js";
export type { MessageKey, Messages, MessageValues } from "./messages.js";
