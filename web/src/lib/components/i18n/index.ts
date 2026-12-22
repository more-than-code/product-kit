import Root from "./language-switch.svelte";

export { Root, Root as LanguageSwitch };
export { createI18n, type I18n, type LanguageChoice, type LocaleChoice, type MessageSource } from "./i18n.svelte.js";
export { matchLocale } from "./match-locale.js";
export type { DateInput, Formats } from "./format.js";
export type { MessageKey, Messages, MessageValues } from "./messages.js";
