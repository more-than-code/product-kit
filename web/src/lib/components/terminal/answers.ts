import type { IDisposable, ITerminalOptions, Terminal } from "@xterm/xterm";

/**
 * What output may do beyond being drawn, which is nothing, and what the terminal answers when a program
 * asks it something: fixed texts and numbers only. An answer goes the way a typed key goes, so text that
 * the other side chose must never be in one.
 *
 * xterm.js handles each sequence itself. A handler here runs before its own: `true` ends it there,
 * `false` lets xterm.js go on. `terminal-answers.test.ts` asks everything there is to ask and lists each
 * answer, so a new version of xterm.js cannot add one unseen.
 */

/** The modes a program may ask about. The answer repeats the number, so any other number gets none. */
const ANSI_MODES = new Set([2, 4, 12, 20]);
const PRIVATE_MODES = new Set([
	1, 3, 6, 7, 8, 9, 12, 25, 45, 47, 66, 67, 1000, 1002, 1003, 1004, 1005, 1006, 1015, 1016, 1047, 1048, 1049, 2004, 2026,
]);
const FOCUS_REPORTS = 1004;
const REPORT_SIZE = 18;

/**
 * Sequences that xterm.js carries out one step at a time. A count above the lines or columns there are has
 * nothing more to do, and is ignored: insert, delete and scroll lines; repeat a character, and go by tab stops.
 */
const LINE_COUNTS = ["L", "M", "S", "T"];
const COLUMN_COUNTS = ["b", "I", "Z"];

/** Titles, the palette, links, the cursor's colour, and going back to the colours before. */
const IGNORED_OSC = [0, 1, 2, 4, 8, 12, 104, 110, 111, 112];

/** What xterm.js allows by itself has to be off here: links and reports about the window. */
export const SAFE_OPTIONS = {
	linkHandler: { activate: () => {} },
	windowOptions: { getWinSizeChars: true },
	// Its log would hold what is typed and shown.
	logLevel: "off",
} satisfies ITerminalOptions;

export type Answers = IDisposable & {
	/** Whether xterm.js sends this because old output switched focus reports on, not because the focus moved. */
	dropped(data: string): boolean;
};

/** `isOld` says whether what is drawn right now is old output, which gets no answers. */
export function guardAnswers(term: Terminal, isOld: () => boolean): Answers {
	const { parser } = term;
	let dropFocusReport = false;
	const first = (params: (number | number[])[]) => (typeof params[0] === "number" ? params[0] : 0);
	const mode = (known: Set<number>) => (params: (number | number[])[]) => isOld() || !known.has(first(params));

	const handlers = [
		...IGNORED_OSC.map((code) => parser.registerOscHandler(code, () => true)),
		// The text and the background colour: asked for, never set. `?;?` asks for both.
		parser.registerOscHandler(10, (data) => isOld() || !/^\?(;\?)?$/.test(data)),
		parser.registerOscHandler(11, (data) => isOld() || data !== "?"),
		// What it is, how it is, and where the cursor is.
		parser.registerCsiHandler({ final: "c" }, isOld),
		parser.registerCsiHandler({ prefix: ">", final: "c" }, isOld),
		parser.registerCsiHandler({ final: "n" }, isOld),
		parser.registerCsiHandler({ prefix: "?", final: "n" }, isOld),
		parser.registerCsiHandler({ final: "t" }, (params) => isOld() || first(params) !== REPORT_SIZE),
		// Its modes and settings.
		parser.registerCsiHandler({ intermediates: "$", final: "p" }, mode(ANSI_MODES)),
		parser.registerCsiHandler({ prefix: "?", intermediates: "$", final: "p" }, mode(PRIVATE_MODES)),
		parser.registerDcsHandler({ intermediates: "$", final: "q" }, isOld),
		...LINE_COUNTS.map((final) => parser.registerCsiHandler({ final }, (params) => first(params) > term.rows)),
		...COLUMN_COUNTS.map((final) => parser.registerCsiHandler({ final }, (params) => first(params) > term.cols)),
		// Switching focus reports on sends the first one at once.
		parser.registerCsiHandler({ prefix: "?", final: "h" }, (params) => {
			if (isOld() && params.includes(FOCUS_REPORTS)) {
				dropFocusReport = true;
				queueMicrotask(() => (dropFocusReport = false));
			}
			return false;
		}),
	];

	return {
		dropped: (data) => dropFocusReport && /^\x1b\[[IO]$/.test(data),
		dispose: () => handlers.forEach((handler) => handler.dispose()),
	};
}
