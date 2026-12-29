/** Scripts written without spaces between words, and marks that take none before them. */
const NO_SPACE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\u3000-\u303f\uff00-\uffef]/u;

/**
 * `text` with `said` in place of what was selected, and a space on either side where it would run into
 * a word. What does not fit in `max` is cut from `said`, never from the person's own text.
 */
export function insertSaid(text: string, start: number, end: number, said: string, max = Infinity): { text: string; caret: number } {
	const before = text.slice(0, start);
	const after = text.slice(end);
	const spaced = said !== "" && !NO_SPACE.test(said[0]!) && !NO_SPACE.test(said.at(-1)!);
	const lead = spaced && /\S$/.test(before) && !NO_SPACE.test(before.at(-1)!) ? " " : "";
	const trail = spaced && /^[^\s.,;:!?)]/.test(after) && !NO_SPACE.test(after[0]!) ? " " : "";
	const room = Math.max(0, max - before.length - after.length - lead.length - trail.length);
	const fits = said.slice(0, room).replace(/[\ud800-\udbff]$/, "");
	if (!fits) return { text, caret: end };
	return { text: before + lead + fits + trail + after, caret: before.length + lead.length + fits.length };
}
