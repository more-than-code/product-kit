/**
 * Open/close rules for `HelpTip` (the ⓘ beside a title that holds a page's or
 * section's help text). Hover and keyboard focus open it for a look; a click
 * or tap pins it open until a second click, Esc or a click outside. Pure so it
 * is tested without a browser.
 */
export type HelpTipState = { open: boolean; pinned: boolean };

export type HelpTipEvent =
	/** The mouse entered the icon or the open panel. */
	| "hover"
	/** The mouse left them (the component waits a moment first). */
	| "leave"
	/** The icon got keyboard focus. */
	| "focus"
	/** The icon lost focus. */
	| "blur"
	/** A click, tap, Enter or Space on the icon. */
	| "press"
	/** Esc or a click outside. */
	| "dismiss";

export const HELP_TIP_CLOSED: HelpTipState = { open: false, pinned: false };

export function helpTipNext(s: HelpTipState, e: HelpTipEvent): HelpTipState {
	switch (e) {
		case "hover":
		case "focus":
			return { open: true, pinned: s.pinned };
		case "leave":
		case "blur":
			return s.pinned ? s : HELP_TIP_CLOSED;
		case "press":
			// A press on a tip opened by hover or focus pins it; on a pinned one it closes.
			return s.open && s.pinned ? HELP_TIP_CLOSED : { open: true, pinned: true };
		case "dismiss":
			return HELP_TIP_CLOSED;
	}
}

/** One column's heading and what it means, for `ColumnTips`. */
export type ColumnTip = { label: string; text: string };
