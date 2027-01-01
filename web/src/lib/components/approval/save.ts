import type { NoticeTone } from "../notice/index.js";

/** One value the person saves. */
export type SaveChange = {
	key: string;
	label: string;
	/** What is there now. `null`: it could not be read, and the card says so. Leave it out when nothing is there, and with several places, where each has its own. */
	now?: string | null;
	next: string;
};

/**
 * Where one place stands: `ready` to save; `same`, it already has the values; `refused`, this person may not save it
 * or it can't be saved; `changed`, its value is another one since the page opened; then `saving`, `saved` or `failed`.
 */
export type SaveState = "ready" | "same" | "refused" | "changed" | "saving" | "saved" | "failed";

/** One place that gets the change, such as a project. */
export type SaveTarget = {
	key: string;
	name: string;
	/** What is there now. `null`: it could not be read, and the card says so. */
	now?: string | null;
	state: SaveState;
	/** Why, in the product's words: for `refused`, `changed` and `failed`. */
	reason?: string;
};

/** The most places one card takes: more is a list nobody reads before saving. Fixed in the kit: it is the page's size, not a product's limit. */
export const SAVE_TARGETS_MAX = 16;

/** How it went, or why nothing can be saved. `null` while there is nothing to tell. */
export type SaveResult = { tone: NoticeTone; text: "done" | "partly" | "failed" | "same" | "changed" | "none" | "too_many" } | null;

export const inState = (targets: SaveTarget[], ...states: SaveState[]) => targets.filter((target) => states.includes(target.state));

export function saveResult(targets: SaveTarget[]): SaveResult {
	if (targets.length > SAVE_TARGETS_MAX) return { tone: "error", text: "too_many" };
	const saved = inState(targets, "saved").length;
	if (inState(targets, "failed").length) return { tone: "error", text: saved ? "partly" : "failed" };
	if (inState(targets, "changed").length) return { tone: "warning", text: "changed" };
	if (saved) return { tone: "success", text: saved === targets.length ? "done" : "partly" };
	if (inState(targets, "ready", "saving").length) return null;
	// A state the kit does not know is in none of these: it is not saved, and never reads as saved.
	if (targets.length && inState(targets, "same").length === targets.length) return { tone: "info", text: "same" };
	return { tone: "error", text: "none" };
}
