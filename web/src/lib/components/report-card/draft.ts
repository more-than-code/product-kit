/** The kinds `server/feedback` files, in Defect Drainer's words: a problem or an idea. */
export type ReportKind = "defect" | "requirement";
export type ReportDraft = { kind: ReportKind; title: string; details: string };

/**
 * A picture that goes with the report. `src` is what the browser shows (the product's own route or a
 * blob address), `label` its alternative text, such as "Picture 1".
 */
export type ReportPicture = {
	id: string;
	src: string;
	label: string;
	/** Set until the picture is on the server. Send waits for it. */
	upload?: ReportPictureUpload;
};
/** On its way, with how much has gone (0 to 100) when that is known, or failed, with a button to try again. */
export type ReportPictureUpload =
	| { text: string; percent?: number; onretry?: undefined }
	| { text: string; retryLabel: string; onretry: () => void };
/** How many `server/feedback` sends. */
export const REPORT_PICTURES_MAX = 4;

/** `server/feedback`'s limits, counted as JavaScript counts a string's length. */
export const REPORT_TITLE_MAX = 120;
export const REPORT_DETAILS_MAX = 4000;
/** The note added to a sent report. */
export const REPORT_NOTE_MAX = 4000;

/** Trimmed and at most `max` long, without half an emoji at the end. */
function cut(text: string, max: number): string {
	return text
		.trim()
		.slice(0, max)
		.replace(/[\ud800-\udbff]$/, "")
		.trim();
}

/** A draft as the server takes it: the title on one line, both texts trimmed and within the limits. */
export function cleanReport({ kind, title, details }: ReportDraft): ReportDraft {
	return {
		kind: kind === "requirement" ? "requirement" : "defect",
		title: cut(title.replace(/\s*[\r\n]+\s*/g, " "), REPORT_TITLE_MAX),
		details: cut(details, REPORT_DETAILS_MAX),
	};
}

/** A note as the server takes it: trimmed and within the limit. */
export function cleanNote(note: string): string {
	return cut(note, REPORT_NOTE_MAX);
}
