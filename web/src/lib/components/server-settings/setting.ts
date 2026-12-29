import { createFormats } from "../i18n/format.js";
import { kitText } from "../i18n/kit-text.svelte.js";

/** One setting as `server/settings` answers it (`View`). Every value is a text, as the server keeps it. */
export type ServerSetting = {
	key: string;
	section: string;
	kind: "usd" | "count" | "duration" | "choice" | "switch" | "text" | "secret";
	/** Absent when the value saved on the page wins. */
	order?: "server_wins" | "server_only";
	editable: boolean;
	/** The value that counts: "5", "40", "10m", "on", or "none" for no limit. */
	value: string;
	source?: "saved" | "server" | "default";
	/** There while something still uses another value. */
	inUse?: string;
	/** When a new value counts; absent for at once. */
	effect?: "restart" | "elsewhere";
	/** The environment variable's name, and its value when it is set. */
	env?: string;
	server?: string;
	default: string;
	/** The saved value, also when it does not count; `problem` then says why. */
	saved?: string;
	savedAt?: string;
	problem?: "server_wins" | "invalid";
	min?: string;
	max?: string;
	zero?: boolean;
	optional?: boolean;
	choices?: readonly string[];
	/** Of a secret: whether it is there. */
	set?: boolean;
};

/** What `server/settings` takes to save: `value` null removes the saved value, `was` is the one shown. */
export type ServerSettingChange = { key: string; value: string | null; was: string | null };

/** The product's words for one setting, in its own language. */
export type ServerSettingWords = {
	label: string;
	/** A line under the label. As a function it gets the value in the field, and is not asked while that one is wrong. */
	hint?: string | ((value: string) => string | undefined);
	/** The words for a choice's values; a value without one is shown as it is. */
	choices?: Readonly<Record<string, string>>;
	/** The product's own sentence for a field's code, such as `too_small`, or for a code of its own. */
	errors?: Readonly<Record<string, string>>;
	/** Whether a larger value lets more through, so that raising it is marked before the save. Amounts and counts do unless this is false. */
	limit?: boolean;
	/** When a new value counts, in place of the kit's sentence for `effect`. */
	effect?: string;
};

export type ServerSettingGroup = { title: string; description?: string; keys: readonly string[] };

export const NONE = "none";
/** Before an amount, in every language. */
export const DOLLARS = "US$";
export const UNITS = ["s", "m", "h", "d"] as const;
const SECONDS = { s: 1, m: 60, h: 3600, d: 86_400 };
const UNIT_NAMES = { s: "second", m: "minute", h: "hour", d: "day" };
type Unit = (typeof UNITS)[number];

const formats = createFormats(() => document.documentElement.lang || "en");

const isNumber = (setting: ServerSetting) => setting.kind === "usd" || setting.kind === "count" || setting.kind === "duration";

/** Micro-dollars, a count or seconds; null for a text that is none. */
function read(kind: ServerSetting["kind"], text: string): number | null {
	if (kind === "usd") {
		const [, whole, part = ""] = /^(\d{1,7})(?:\.(\d{1,6}))?$/.exec(text) ?? [];
		return whole === undefined ? null : Number(whole) * 1_000_000 + Number(part.padEnd(6, "0"));
	}
	if (kind === "duration" && text !== "0") {
		const [, digits, unit] = /^(\d{1,15})([smhd])$/.exec(text) ?? [];
		return digits === undefined ? null : Number(digits) * SECONDS[unit as Unit];
	}
	return /^\d{1,15}$/.test(text) ? Number(text) : null;
}

/** The server's one form of a number's text, so that "5.00" and "60m" are no change to "5" and "1h". */
function write(kind: ServerSetting["kind"], n: number): string {
	if (kind === "usd") return String(Number((n / 1_000_000).toFixed(6)));
	if (kind === "duration" && n > 0) {
		const unit = (["d", "h", "m", "s"] as const).find((u) => n % SECONDS[u] === 0)!;
		return `${n / SECONDS[unit]}${unit}`;
	}
	return String(n);
}

/** What was typed, as the server's text or as the code of what is wrong. The server checks it again. */
export function check(setting: ServerSetting, typed: string): { value: string; code?: undefined } | { value?: undefined; code: string } {
	const text = typed.trim();
	if (!isNumber(setting)) {
		if (text === "") return { code: "needs_some" };
		return { value: text };
	}
	if (setting.kind === "duration" ? /^[smhd]?$/.test(text) : text === "") return setting.optional ? { value: NONE } : { code: "needs_some" };
	const n = read(setting.kind, text);
	if (n === null) return { code: "invalid" };
	const least = setting.min ? read(setting.kind, setting.min) : null;
	const most = setting.max ? read(setting.kind, setting.max) : null;
	if (most !== null && n > most) return { code: "too_large" };
	if (n === 0 ? !setting.zero : least !== null && n < least) return { code: "too_small" };
	return { value: write(setting.kind, n) };
}

/** A value as the field shows it: "5.00", "" for no limit. */
export function fieldText(setting: ServerSetting, value: string): string {
	if (isNumber(setting) && value === NONE) return "";
	if (setting.kind === "usd" && read("usd", value) !== null) return value.replace(/^\d+$/, "$&.00").replace(/\.\d$/, "$&0");
	return value;
}

/** A length of time in its two fields. */
export function lengthParts(text: string): { amount: string; unit: Unit } {
	const unit = UNITS.find((u) => text.endsWith(u));
	return { amount: unit ? text.slice(0, -1) : text, unit: unit ?? "m" };
}

/**
 * A setting's value as a person reads it, in the page's language: "US$5.00", "10 minutes", "No limit", "On".
 * For the state line of the section's row on the main page too. `value` is another one than the setting's own.
 */
export function settingText(setting: ServerSetting, words?: Pick<ServerSettingWords, "choices">, value: string = setting.value): string {
	if (setting.kind === "secret") return kitText(setting.set ? "server_setting_set" : "server_setting_not_set");
	if (value === "") return kitText("server_setting_not_set");
	if (setting.kind === "switch") return value === "on" || value === "off" ? kitText(`server_setting_${value}`) : value;
	if (setting.kind === "choice") return words?.choices?.[value] ?? value;
	if (!isNumber(setting)) return value;
	if (value === NONE) return kitText("server_setting_no_limit");
	const n = read(setting.kind, value);
	if (n === null) return value;
	if (setting.kind === "usd") return `${DOLLARS}${formats.formatNumber(n / 1_000_000, { minimumFractionDigits: 2, maximumFractionDigits: 6 })}`;
	if (setting.kind === "count") return formats.formatNumber(n);
	const { amount, unit } = lengthParts(value);
	return formats.formatNumber(Number(amount), { style: "unit", unit: UNIT_NAMES[unit], unitDisplay: "long" });
}

export function savedDate(setting: ServerSetting): string {
	return formats.formatDate(setting.savedAt);
}

/** Whether `next` lets more through than `now`. */
export function raises(setting: ServerSetting, words: ServerSettingWords, now: string, next: string): boolean {
	if (!isNumber(setting) || !(words.limit ?? setting.kind !== "duration")) return false;
	const size = (value: string) => (value === NONE ? Infinity : (read(setting.kind, value) ?? Infinity));
	return size(next) > size(now);
}

/** The sentence for a field's code: the product's own, else the kit's. */
export function errorSentence(setting: ServerSetting, words: ServerSettingWords, code: string): string {
	const own = words.errors?.[code];
	if (own) return own;
	const show = (value?: string) => settingText(setting, words, value ?? "");
	if (code === "too_small" && setting.min) return kitText(setting.zero ? "server_setting_least_or_zero" : "server_setting_least", { value: show(setting.min) });
	if (code === "too_small") return kitText("server_setting_above_zero");
	if (code === "too_large" && setting.max) return kitText("server_setting_most", { value: show(setting.max) });
	if (code === "needs_some") return kitText("server_setting_needs_some");
	if (code === "locked") return kitText("server_setting_locked");
	if (code === "invalid" && (setting.kind === "usd" || setting.kind === "count" || setting.kind === "duration")) return kitText(`server_setting_invalid_${setting.kind}`);
	return kitText("server_setting_invalid");
}

/** The fields a refusal names (`invalid_settings`), and whether it is `settings_changed`. */
export function readRefusal(error: unknown): { fields: { key: string; code: string }[]; changed: boolean } {
	const record = (value: unknown) => (typeof value === "object" && value !== null ? (value as Record<string, unknown>) : {});
	const answer = record(error);
	const payload = record(answer.payload);
	const list = [answer.fields, payload.fields].find(Array.isArray) ?? [];
	const fields = list.map(record).flatMap(({ key, code }) => (typeof key === "string" && typeof code === "string" ? [{ key, code }] : []));
	return { fields, changed: [answer.error, answer.code].includes("settings_changed") };
}
