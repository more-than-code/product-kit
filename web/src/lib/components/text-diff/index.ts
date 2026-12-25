import TextDiff from "./text-diff.svelte";

export { TextDiff, TextDiff as Root };
export { diffChanged, diffHunks, lineDiff, lineEndingsDiffer, type DiffItem, type DiffLine, type DiffWord } from "./text-diff.js";
