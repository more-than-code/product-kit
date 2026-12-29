// What a server or a program prints is only ever text here, and never a way to steer the page or to
// hide something from the reader.

// OSC and the other string sequences (a window title, a link) end at the line's end at the latest, so
// that one left open can't swallow what follows. Each kind also matches when it is cut at the text's end.
const ESCAPES =
	/(?:\u001B[\]PX^_]|[\u009D\u0090\u0098\u009E\u009F])[^\u0007\u001B\u009C\n]*(?:\u0007|\u001B\\|\u009C)?|(?:\u001B\[|\u009B)[0-?]*[ -/]*[@-~]?|\u001B[ -/]*[0-~]?/g;
/** What is left of a colour or cursor code when the text begins in the middle of one. */
const CUT_START = /^(\[?)([0-9;?]{0,64})[A-Za-z]/;
const CONTROLS = /[\u0000-\u0008\u000B-\u001F\u007F-\u009F]/g;
/** Invisible characters. The two joiners and the variation selectors are part of ordinary words and emoji. */
const HIDDEN = /(?![\u200C\u200D\uFE00-\uFE0F])[\p{Default_Ignorable_Code_Point}\u2028\u2029]/gu;
/** For a command nothing may be hidden, so also spaces that are not the space and the blank Braille cell. */
const NOT_PLAIN = /(?![ \n\t])[\p{Cc}\p{Cf}\p{Cs}\p{Co}\p{Z}\p{Default_Ignorable_Code_Point}\u2800]/gu;

const mark = (char: string) => `⟨U+${char.codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0")}⟩`;

/** A line that a program wrote over with carriage returns, such as a progress bar, as it stood last. */
function lastWritten(line: string): string {
	if (!line.includes("\r")) return line;
	return line.split("\r").filter(Boolean).at(-1) ?? "";
}

/**
 * Output as plain text: without terminal codes and control characters, each rewritten line as it
 * stood last, and with invisible characters shown as marks such as `⟨U+202E⟩`. `cut` says that the
 * text may begin in the middle of a terminal code.
 */
export function plainOutput(text: string, { cut = false }: { cut?: boolean } = {}): string {
	return (cut ? text.replace(CUT_START, (all, open, codes) => (open || /[;?]/.test(codes) ? "" : all)) : text)
		.replace(ESCAPES, "")
		.split("\n")
		.map(lastWritten)
		.join("\n")
		.replace(CONTROLS, "")
		.replace(HIDDEN, mark);
}

/** A command as it ran: nothing is removed, and every character that would not be seen shows as a mark. */
export function plainCommand(command: string): string {
	return command.replace(NOT_PLAIN, mark);
}
