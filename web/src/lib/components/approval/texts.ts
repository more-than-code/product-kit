import { diffChanged, diffHunks, lineDiff } from "../text-diff/text-diff.js";

/** A text of more than one line that a decision sets, such as a note or a prompt. */
export type ApprovalText = {
	key: string;
	label: string;
	/** What the record holds now; leave it out for a new record. */
	before?: string | null;
	after: string;
};

/** How many lines of about `LINE` characters a comparison may take before the card starts with it closed. */
const SHORT = 12;
const LINE = 80;

/** What the card needs to know of a text: whether it starts closed, and how much changed. */
export function textChange({ before, after }: Pick<ApprovalText, "before" | "after">) {
	const lines = lineDiff(before ?? "", after);
	let rows = 0;
	for (const item of diffHunks(lines)) rows += item.op === "fold" ? 1 : Math.max(1, Math.ceil(item.text.length / LINE));
	return {
		// Texts that differ in their line endings only are one sentence, which is never hidden.
		long: diffChanged(lines) && rows > SHORT,
		added: lines.filter((line) => line.op === "add").length,
		removed: lines.filter((line) => line.op === "remove").length,
	};
}
