import Root from "./phone-sheet.svelte";

/** A row of a bottom sheet: a link or a button, at least 48 px high, whose text wraps. */
export const SHEET_ROW =
	"hover:bg-muted focus-visible:outline-ring flex min-h-12 w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-base focus-visible:outline-2";
/** A group heading inside a bottom sheet. */
export const SHEET_HEADING = "text-muted-foreground px-3 pt-1 pb-1 text-xs font-medium";
/** A rule between the groups of a bottom sheet. */
export const SHEET_RULE = "bg-border my-2 h-px shrink-0";

export { Root, Root as PhoneSheet };
