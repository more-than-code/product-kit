/**
 * The guard's `page-width` rule (README, "Page width"): the kit owns how wide a page is, so pages of
 * one product line up. This reads one `.svelte` source and reports
 *
 * - a centred column with a greatest width of its own (`mx-auto max-w-lg`), from 448 px up: the page
 *   goes in `PageBody`. What is inside a `PageBody` is the page's content and may be any width, and
 *   so may a dialog, a paragraph, a heading and a picture;
 * - `AppShell` with `width="5xl"`, the older frame width.
 *
 * It cannot see a page that sets no width at all, a width set in CSS or in another file, or one written
 * another way: `container`, a fixed `w-[640px]`, a variable (`max-w-(--w)`) or a formula (`min()`).
 */
import { parse } from "svelte/compiler";
import { attribute, isElement, OVERLAY, within, type Element, type Node } from "./page-actions.js";

export type OwnPageWidth = { line: number; match: string };

/** The narrowest page, `max-w-md`. A narrower column is a card on a page, such as the sign-in card. */
const MIN_PX = 448;
const NAMED = /^(?:md|lg|xl|[2-7]xl|prose|screen-\w+)$/;
const CENTRED = /^(?:[\w-]+:)*!?mx?-auto!?$/;
const MAX_WIDTH = /^(?:[\w-]+:)*!?max-w-(.+?)!?$/;
const PX = { px: 1, rem: 16, em: 16, ch: 8 } as const;
/** Text and pictures: a width there is a line length or a size, not the page's. */
const CONTENT = /^(p|h[1-6]|span|blockquote|figure|img|svg|video|canvas|iframe|input|button|a|ul|ol|dl)$/;
const OVERLAY_PART = /(Dialog|Sheet|Drawer|Popover|Menu|Tooltip)\.\w+$/;

const isPageWidth = (value: string): boolean => {
	if (NAMED.test(value)) return true;
	if (/^\d+$/.test(value)) return Number(value) * 4 >= MIN_PX;
	const length = /^\[(\d+(?:\.\d+)?)(px|rem|em|ch)\]$/.exec(value);
	return length !== null && Number(length[1]) * PX[length[2] as keyof typeof PX] >= MIN_PX;
};

/** Every class name written in the element's `class`, in any of its branches. */
function classNames(el: Element): string[] {
	const text: string[] = [];
	for (const n of within(attribute(el, "class")?.value)) {
		if (n.type === "Text") text.push(String(n.data));
		else if (n.type === "Literal") text.push(String(n.value));
		else if (n.type === "TemplateElement") text.push((n.value as { raw: string }).raw);
	}
	return text.join(" ").split(/\s+/);
}

/** The columns in one source that set a page width of their own. */
export function findOwnPageWidths(source: string): OwnPageWidth[] {
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const found: OwnPageWidth[] = [];

	const walk = (node: unknown): void => {
		if (Array.isArray(node)) return node.forEach(walk);
		if (!node || typeof node !== "object") return;
		const n = node as Node;
		if (isElement(n)) {
			if (n.name === "PageBody" || OVERLAY.test(n.name) || OVERLAY_PART.test(n.name)) return;
			const names = classNames(n);
			const width = names.find((name) => isPageWidth(MAX_WIDTH.exec(name)?.[1] ?? ""));
			if (width && names.some((name) => CENTRED.test(name)) && !CONTENT.test(n.name)) {
				found.push({ line: line(n.start), match: `<${n.name}> with ${width}` });
				return; // what is inside is laid out in this column
			}
			if (n.name === "AppShell" && [...within(attribute(n, "width"))].some((v) => v.data === "5xl" || v.value === "5xl")) {
				found.push({ line: line(n.start), match: '<AppShell> with width="5xl"' });
			}
		}
		for (const [key, value] of Object.entries(n)) if (key !== "metadata") walk(value);
	};

	walk(parse(source, { modern: true }).fragment);
	return found;
}
