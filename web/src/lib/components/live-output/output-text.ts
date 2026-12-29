import { plainOutput } from "./plain-text.js";
import type { OutputText } from "./output-reader.svelte.js";

/** An output ready to show: its lines, and where a part of it is missing. */
export type ShownOutput = {
	lines: string[];
	/** The line that the missing part stands before, and its size in bytes if it is known. */
	gap?: { at: number; bytes?: number };
};

function toLines(text: string): string[] {
	// Counted from the end: a pattern would look at every run of blank lines, again and again.
	let end = text.length;
	while (text[end - 1] === "\n") end -= 1;
	return end === 0 ? [] : text.slice(0, end).split("\n");
}

export function shownOutput(text: OutputText | null | undefined): ShownOutput {
	if (text === undefined || text === null) return { lines: [] };
	if (typeof text === "string") return { lines: toLines(plainOutput(text)) };
	if (text.leftOut === 0) return { lines: toLines(plainOutput(text.head + text.tail)) };
	const head = toLines(plainOutput(text.head));
	return { lines: [...head, ...toLines(plainOutput(text.tail, { cut: true }))], gap: { at: head.length, bytes: text.leftOut } };
}

/** The last `count` lines; the gap goes when it lies before them. */
export function lastLines(shown: ShownOutput, count: number): ShownOutput {
	const skip = shown.lines.length - count;
	if (skip <= 0) return shown;
	const { gap } = shown;
	return { lines: shown.lines.slice(skip), gap: gap && gap.at > skip ? { ...gap, at: gap.at - skip } : undefined };
}
