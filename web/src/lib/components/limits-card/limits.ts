import { createFormats } from "../i18n/format.js";

/** One limit as `server/limits` answers it (`Use`): from the product's limits route or `limits.Answer`. */
export type LimitUse = {
	limit: string;
	used: number;
	/** `null` when the account has no such limit. */
	max: number | null;
	percent: number;
	/** `near` from 80 %. */
	level: "fine" | "near" | "full";
	/** What it counts, in the server's words: "projects", "records a day". */
	what: string;
	/** What makes room, in the server's words: "delete one first". */
	help: string;
	/** A daily limit only: when it starts again. */
	resetsAt?: string;
};

const formats = createFormats(() => document.documentElement.lang || "en");

/** A size for a limit whose code ends in `_bytes`, and a number for any other, in the page's language. */
export function limitAmount(value: number, use: LimitUse): string {
	return use.limit.endsWith("_bytes") ? formats.formatBytes(value) : formats.formatNumber(value);
}

/** "2:05 pm", in the page's language and the person's time zone. */
export function limitTime(iso: string): string {
	return formats.formatTime(iso);
}

/** The server's words are parts of a sentence; here they start a line. */
export function capital(text: string): string {
	return text.charAt(0).toLocaleUpperCase() + text.slice(1);
}
