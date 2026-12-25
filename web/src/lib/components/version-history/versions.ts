import { readAnswer } from "../i18n/error-text.js";
import { kitText } from "../i18n/kit-text.svelte.js";
import { visibleParts } from "../text-diff/text-diff.js";

/** One version as `server/versions` answers it (`Item`), without its document. */
export type VersionItem = {
	number: number;
	hash: string;
	/** ISO 8601. */
	at: string;
	by: VersionBy;
	note?: string;
	restoredFrom?: number;
};
/** Who saved it: a person, or an agent for that person. */
export type VersionBy = { name: string; agent?: string };

/**
 * "Joe", or "Claude, for Joe". Names are what people and agents call themselves, so characters in them
 * that show nothing or turn the line around are their codes.
 */
export function byText(by: VersionBy): string {
	const [name, agent] = [by.name, by.agent ?? ""].map((text) => visibleParts(text).map((part) => part.text).join(""));
	return agent ? kitText("by_agent", { agent, name }) : name;
}

/** What to tell a person whose restore was refused. `error` is the API's answer, or an error with its fields. */
export function restoreErrorText(error: unknown): string {
	return kitText(readAnswer(error).code === "version_conflict" ? "version_conflict" : "version_restore_failed");
}

/** "31 Dec 2026, 10:00", in the page's language and the person's time zone. */
export function savedAt(iso: string): string {
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return iso;
	return new Intl.DateTimeFormat(document.documentElement.lang || undefined, { dateStyle: "medium", timeStyle: "short" }).format(date);
}
