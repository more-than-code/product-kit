import type { Terminal } from "@xterm/xterm";

export type TerminalSize = { cols: number; rows: number };

// Below two columns a wide character does not fit. Above the upper bound a line is no longer read; it also
// keeps a wrong measure from asking a server for a terminal of any size.
const MIN = 2;
const MAX = 500;
/** What xterm.js keeps free for its scrollbar, on the right. */
const SCROLLBAR_PX = 14;
/** A keyboard covers more than this; the bars of a phone's browser, which come and go, cover less. */
const KEYBOARD_MIN_PX = 120;
/** The terminal is never pressed flatter than this: some lines and the row of keys. */
const LEAST_PX = 160;

const clamp = (value: number) => Math.min(MAX, Math.max(MIN, Math.floor(value)));

/** The size that fills `box`, or undefined while either can't be measured, such as in a hidden tab. */
export function fittingSize(term: Terminal, box: HTMLElement): TerminalSize | undefined {
	const screen = term.element?.querySelector(".xterm-screen")?.getBoundingClientRect();
	const { width, height } = box.getBoundingClientRect();
	if (!screen?.width || !screen.height || !width || !height) return undefined;
	return {
		cols: clamp((width - SCROLLBAR_PX) / (screen.width / term.cols)),
		rows: clamp(height / (screen.height / term.rows)),
	};
}

/**
 * How high `element` may be so that it ends above the on-screen keyboard, or undefined with no keyboard.
 * A phone lays the keyboard over the page: the page does not get smaller by itself.
 */
export function heightAboveKeyboard(element: HTMLElement): number | undefined {
	const view = window.visualViewport;
	// Zoomed in, the visible part is small for another reason.
	if (!view || Math.abs(view.scale - 1) > 0.01) return undefined;
	if (document.documentElement.clientHeight - view.height < KEYBOARD_MIN_PX) return undefined;
	const { top, height } = element.getBoundingClientRect();
	const room = Math.floor(view.offsetTop + view.height - top);
	return room >= LEAST_PX && (room < height || element.style.maxHeight) ? room : undefined;
}
