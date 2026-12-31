/** All control characters but tab and line feed. The C1 ones count: some programs read U+009B as Escape and `[`. */
const CONTROLS = /[\u0000-\u0008\u000B-\u001F\u007F-\u009F]/g;
/** Characters that turn the direction of text, so that it reads other than it runs. */
const TURNS_TEXT = /[\u202A-\u202E\u2066-\u2069]/g;

/**
 * Text from the clipboard as it may reach a program: tabs and line breaks stay, every other control
 * character goes. So a paste can't press a key, and can't end the marks a program puts around it.
 */
export function cleanPaste(text: string): string {
	return text.replace(/\r\n?/g, "\n").replace(CONTROLS, "").replace(TURNS_TEXT, "");
}

/** Whether any program could run a part of this before the person sees it: a line break is Enter. */
export const hasLineBreak = (text: string) => /[\r\n]/.test(text);

/** Cleaned text the way it is typed: Enter is a carriage return. `marked` puts it between a program's paste marks. */
export function pasteSequence(text: string, marked: boolean): string {
	const typed = cleanPaste(text).replace(/\n/g, "\r");
	return marked ? `\x1b[200~${typed}\x1b[201~` : typed;
}

/**
 * What starts with Escape and is no paste: Alt with one key, or whole sequences with nothing
 * between them, from a key, the mouse or an answer. None of them holds a line break
 * except Alt+Enter.
 */
const ESCAPED = /^(?:\x1b[^]|(?:\x1b{1,2}\[[<>?]?[\d;]*\$?[A-Za-z~]|\x1bO[A-Za-z]|\x1b[\]P][ -~]*\x1b\\)+)$/u;

/**
 * Text that came in as if typed, but no key types it: several characters with a control character or a
 * line break among them. A phone's keyboard puts its clipboard in like this.
 */
export function isHiddenPaste(data: string): boolean {
	return data.length > 1 && /[\u0000-\u001F\u007F-\u009F]/.test(data) && !ESCAPED.test(data);
}

/**
 * The same for text that the browser puts in the field itself. xterm.js reads its keys before that, so
 * here no key explains a control character, Escape included. Only Enter may come this way.
 */
export function isInsertedPaste(text: string): boolean {
	return /[\u0000-\u001F\u007F-\u009F]/.test(text) && text !== "\r" && text !== "\n";
}

/** What a key sends while Ctrl is held: `c` is Ctrl+C. A key that has no such form is sent as it is. */
export function withCtrl(data: string): string {
	const arrow = /^\x1b[[O]([A-D])$/.exec(data);
	if (arrow) return `\x1b[1;5${arrow[1]}`;
	if (data === " ") return "\x00";
	if (data === "?") return "\x7f";
	return /^[a-z@[\\\]^_]$/i.test(data) ? String.fromCharCode(data.toUpperCase().charCodeAt(0) & 0x1f) : data;
}

export type Arrow = "up" | "down" | "right" | "left";
const ARROWS: Record<Arrow, string> = { up: "A", down: "B", right: "C", left: "D" };

/** An arrow key. A full-screen program can ask for the other of the two forms. */
export const arrowKey = (arrow: Arrow, application: boolean) => `\x1b${application ? "O" : "["}${ARROWS[arrow]}`;
