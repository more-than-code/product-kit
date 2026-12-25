/** One line of a diff. `words` is there only when `lineDiff` was asked for it and part of the line stayed. */
export type DiffLine = { op: "same" | "add" | "remove"; text: string; words?: DiffWord[] };
/** A piece of a changed line. The pieces of a line put together are its text. */
export type DiffWord = { text: string; changed: boolean };
/** A diff to show: a line, or a run of unchanged lines away from any change. */
export type DiffItem = DiffLine | { op: "fold"; lines: DiffLine[] };

/** Past this many changed lines the search stops, and what is left shows as removed, then added. */
const MAX_LINE_EDITS = 2000;
/** The most table cells the word marks of one diff may take. Changed runs past it show without marks. */
const MAX_WORD_CELLS = 4_000_000;

const unixLines = (text: string) => text.replace(/\r\n/g, "\n");
const splitLines = (text: string) => (text === "" ? [] : text.split("\n"));

/**
 * The lines of `before` and `after`: unchanged, removed or added. Windows and Unix line endings count
 * as the same (`lineEndingsDiffer` tells them apart). `words` also marks what changed inside a line.
 */
export function lineDiff(before: string, after: string, { words = false }: { words?: boolean } = {}): DiffLine[] {
	const a = splitLines(unixLines(before));
	const b = splitLines(unixLines(after));
	let head = 0;
	while (head < a.length && head < b.length && a[head] === b[head]) head++;
	let tail = 0;
	while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;

	const out: DiffLine[] = a.slice(0, head).map((text) => ({ op: "same", text }));
	const budget = { cells: words ? MAX_WORD_CELLS : 0 };
	let removed: string[] = [];
	let added: string[] = [];
	const flush = () => {
		for (const line of changedRun(removed, added, budget)) out.push(line);
		removed = [];
		added = [];
	};
	const midA = a.slice(head, a.length - tail);
	const midB = b.slice(head, b.length - tail);
	let i = 0;
	let j = 0;
	for (const op of lineEdits(midA, midB)) {
		if (op === "remove") removed.push(midA[i++]);
		else if (op === "add") added.push(midB[j++]);
		else {
			flush();
			out.push({ op, text: midA[i++] });
			j++;
		}
	}
	flush();
	for (const text of a.slice(a.length - tail)) out.push({ op: "same", text });
	return out;
}

/**
 * Whether the texts end their lines differently, which `lineDiff` leaves out. When the text changed too,
 * it is whether one text uses an ending that the other does not.
 */
export function lineEndingsDiffer(before: string, after: string): boolean {
	if (unixLines(before) === unixLines(after)) return before !== after;
	const [a, b] = [before, after].map((text) => ({ windows: text.includes("\r\n"), unix: /(?<!\r)\n/.test(text) }));
	const known = (a.windows || a.unix) && (b.windows || b.unix);
	return known && (a.windows !== b.windows || a.unix !== b.unix);
}

/**
 * Characters that show nothing or reorder the line around them: controls but the tab and the line
 * break, zero-width and direction marks, tag characters, variation selectors. Those an emoji is made
 * of are left out.
 */
const HIDDEN =
	/(?:(?![\t\n]|(?<=\p{Extended_Pictographic}|[0-9#*](?=\uFE0F\u20E3))\uFE0F|(?<=[\p{Extended_Pictographic}\p{Emoji_Modifier}\uFE0F])\u200D(?=\p{Extended_Pictographic}))[\p{Cc}\p{Cf}\p{Default_Ignorable_Code_Point}\u2028\u2029])+/gu;

/** The text in pieces, with each run of hidden characters as its codes, such as `U+202E`. */
export function visibleParts(text: string): { text: string; codes: boolean }[] {
	const out: { text: string; codes: boolean }[] = [];
	let end = 0;
	for (const run of text.matchAll(HIDDEN)) {
		if (run.index > end) out.push({ text: text.slice(end, run.index), codes: false });
		const codes = Array.from(run[0], (c) => `U+${c.codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0")}`);
		out.push({ text: codes.join(" "), codes: true });
		end = run.index + run[0].length;
	}
	if (end < text.length) out.push({ text: text.slice(end), codes: false });
	return out;
}

export function diffChanged(lines: readonly DiffLine[]): boolean {
	return lines.some((line) => line.op !== "same");
}

/** Keeps `context` unchanged lines around each change and folds the longer runs between them. */
export function diffHunks(lines: readonly DiffLine[], context = 3): DiffItem[] {
	const keep = new Uint8Array(lines.length);
	let last = -Infinity;
	for (let i = 0; i < lines.length; i++) {
		if (lines[i].op !== "same") last = i;
		if (i - last <= context) keep[i] = 1;
	}
	last = Infinity;
	for (let i = lines.length - 1; i >= 0; i--) {
		if (lines[i].op !== "same") last = i;
		if (last - i <= context) keep[i] = 1;
	}
	const out: DiffItem[] = [];
	for (let i = 0; i < lines.length; ) {
		let end = i;
		while (end < lines.length && !keep[end]) end++;
		// A single line takes the room its fold would.
		if (end - i > 1) out.push({ op: "fold", lines: lines.slice(i, end) });
		else if (end > i) out.push(lines[i]);
		if (end < lines.length) out.push(lines[end++]);
		i = end;
	}
	return out;
}

/**
 * Myers' shortest edit script, one entry per line. It keeps only the diagonals each step reached, so
 * the memory follows the size of the change and not the length of the texts.
 */
function lineEdits(a: string[], b: string[]): DiffLine["op"][] {
	const n = a.length;
	const m = b.length;
	const offset = n + m + 1;
	const v = new Int32Array(2 * offset + 1);
	const trace: Int32Array[] = [];
	let found = -1;
	for (let d = 0; d <= Math.min(n + m, MAX_LINE_EDITS) && found < 0; d++) {
		for (let k = -d; k <= d; k += 2) {
			let x = k === -d || (k !== d && v[offset + k - 1] < v[offset + k + 1]) ? v[offset + k + 1] : v[offset + k - 1] + 1;
			while (x < n && x - k < m && a[x] === b[x - k]) x++;
			v[offset + k] = x;
			if (x >= n && x - k >= m) found = d;
		}
		trace.push(v.slice(offset - d, offset + d + 1));
	}
	if (found < 0) return [...a.map(() => "remove" as const), ...b.map(() => "add" as const)];

	// Walk back from the end along the furthest point each step had reached.
	const edits: DiffLine["op"][] = [];
	let x = n;
	let y = m;
	for (let d = found; d > 0; d--) {
		const at = (k: number) => trace[d - 1][k + d - 1];
		const k = x - y;
		const down = k === -d || (k !== d && at(k - 1) < at(k + 1));
		const fromX = at(down ? k + 1 : k - 1);
		const fromY = fromX - (down ? k + 1 : k - 1);
		for (const start = down ? fromX : fromX + 1; x > start; x--) edits.push("same");
		edits.push(down ? "add" : "remove");
		x = fromX;
		y = fromY;
	}
	for (; x > 0; x--) edits.push("same");
	return edits.reverse();
}

/** The removed lines of one change, then its added ones. */
function changedRun(removed: string[], added: string[], budget: { cells: number }): DiffLine[] {
	const lines = (op: "add" | "remove", texts: string[], words?: DiffWord[]): DiffLine[] => {
		const pieces = words && splitWords(words);
		return texts.map((text, i) => {
			const own = pieces?.[i];
			// A line that changed as a whole says so already.
			return own?.some((word) => !word.changed && word.text.trim() !== "") ? { op, text, words: own } : { op, text };
		});
	};
	if (budget.cells === 0 || removed.length === 0 || added.length === 0) return [...lines("remove", removed), ...lines("add", added)];

	const a = tokens(removed);
	const b = tokens(added);
	const width = b.length + 1;
	const cells = (a.length + 1) * width;
	if (cells > budget.cells) return [...lines("remove", removed), ...lines("add", added)];
	budget.cells -= cells;

	// common[i * width + j]: the most words a[i..] and b[j..] share in order.
	const common = new Uint32Array(cells);
	for (let i = a.length - 1; i >= 0; i--) {
		for (let j = b.length - 1; j >= 0; j--) {
			common[i * width + j] =
				a[i] === b[j] ? common[(i + 1) * width + j + 1] + 1 : Math.max(common[(i + 1) * width + j], common[i * width + j + 1]);
		}
	}
	const old: DiffWord[] = [];
	const now: DiffWord[] = [];
	let i = 0;
	let j = 0;
	while (i < a.length || j < b.length) {
		if (i < a.length && j < b.length && a[i] === b[j]) {
			old.push({ text: a[i++], changed: false });
			now.push({ text: b[j++], changed: false });
		} else if (j === b.length || (i < a.length && common[(i + 1) * width + j] >= common[i * width + j + 1])) {
			old.push({ text: a[i++], changed: true });
		} else {
			now.push({ text: b[j++], changed: true });
		}
	}
	return [...lines("remove", removed, old), ...lines("add", added, now)];
}

/** Words, each with the space after it, and the space a line starts with. Put together they are the text. */
function tokens(lines: string[]): string[] {
	return lines.join("\n").match(/^\s+|\S+\s*/g) ?? [];
}

/** The pieces of each line, with neighbours of one kind joined. */
function splitWords(words: DiffWord[]): DiffWord[][] {
	const lines: DiffWord[][] = [[]];
	for (const { text, changed } of words) {
		text.split("\n").forEach((part, i) => {
			if (i > 0) lines.push([]);
			if (part === "") return;
			const line = lines[lines.length - 1];
			const last = line[line.length - 1];
			if (last?.changed === changed) {
				last.text += part;
				return;
			}
			// The space between a changed word and an unchanged one is not part of the mark.
			const space = last?.changed ? last.text.slice(last.text.trimEnd().length) : "";
			if (space !== "" && space !== last.text) {
				last.text = last.text.slice(0, -space.length);
				line.push({ text: space + part, changed });
			} else line.push({ text: part, changed });
		});
	}
	return lines;
}
