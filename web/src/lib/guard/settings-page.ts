/**
 * The guard's `settings-page` rule (README, "Settings pages"): the primary Settings page is a short
 * list of named groups. This reads one page's source and reports
 *
 * - anything but a header, `Notice`, `NoticeList`, a loading, error or empty state, `SettingsGroup` and
 *   `SettingsRow`: another component, a heading, loose text, a hand-made row. Plain `<div>`s and
 *   `<main>`, a component that wraps the groups (the page's shell), and a dialog are left alone;
 * - an `{#each}` that draws groups or rows, or records in a row: a list has its own page. The choices
 *   of one control (`<option>`, `ToggleGroup.Item`) are not a list;
 * - a table, a form with a field, or a component named `…Form`, in a dialog too. A `Confirm` may ask;
 * - more than 7 groups, more than 6 rows in a group, and groups out of order by `kind`.
 *
 * Of `{#if}` and `{:else}` only one shows, so the longer one counts; an `{#if}` alone counts as shown.
 */
import { parse, type AST } from "svelte/compiler";
import type { SettingsKind } from "../components/settings/index.js";
import { attribute, FORM, hasField, isElement, isHidden, isList, OVERLAY, some, TABLES, within, type Element, type Node } from "./page-actions.js";

export type SettingsPageProblem = { line: number; detail: string };

const ORDER = ["account", "plan", "product", "connections", "appearance", "tester", "about", "danger"] as const satisfies readonly SettingsKind[];
const MAX_GROUPS = 7;
const MAX_ROWS = 6;

const GROUP = new Set(["SettingsGroup", "Settings.Group"]);
const ROW = new Set(["SettingsRow", "Settings.Row"]);
/** What may stand beside groups and rows. A product's own header counts by its name (`CanvasHeader`). */
const BESIDE = /^(\w*Header|header|h1|Breadcrumbs|Notice|NoticeList|LoadingState|ErrorState|EmptyState|script|style|svelte:(head|window|document|body|options))$/;
const WRAPPER = new Set(["div", "main", "svelte:boundary"]);
/** A question before an action: it may ask for a name to type. */
const CONFIRM = /(Confirm\w*|AlertDialog(\.\w+)?)$/;
const CHOICE = /^(option|optgroup)$|Item$/;

/** Where the walk stands: the groups and rows so far, and the last group's place in the order. */
type State = { groups: number; rows: number; last: number };

/** What breaks the rule in a primary Settings page. A page that draws nothing (a redirect) breaks nothing. */
export function findSettingsPageProblems(source: string): SettingsPageProblem[] {
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const found = new Map<string, SettingsPageProblem>();
	const report = (at: number, detail: string) => found.set(`${at} ${detail}`, { line: line(at), detail });
	const root = parse(source, { modern: true });

	const isGroup = (n: Node): n is Element => isElement(n) && GROUP.has(n.name);
	const groups = [...within(root.fragment)].filter(isGroup);
	if (groups.length === 0) {
		const first = [...within(root.fragment)].find((n) => isElement(n) && !n.name.startsWith("svelte:") && n.name !== "title");
		if (first) report(first.start, "no SettingsGroup: a Settings page is a list of named groups");
		return [...found.values()];
	}

	const snippets = new Map<string, AST.SnippetBlock>();
	for (const n of within(root.fragment)) {
		if (n.type === "SnippetBlock") {
			const block = n as unknown as AST.SnippetBlock;
			snippets.set(block.expression.name, block);
		}
	}
	const rendering = new Set<string>();

	/** Tables, forms and lists of records, anywhere below `node` but in a confirm. */
	const contents = (node: unknown): void => {
		if (Array.isArray(node)) return node.forEach(contents);
		if (!node || typeof node !== "object") return;
		const n = node as Node;
		if (isElement(n)) {
			if (CONFIRM.test(n.name)) return;
			if (TABLES.has(n.name) || isList(n)) return void report(n.start, `<${n.name}> is a list: give it its own page and link to it from one row`);
			if (n.name === "form" ? hasField(n) : FORM.test(n.name)) return void report(n.start, `<${n.name}> is a form: give it its own page and link to it from one row`);
		}
		if (n.type === "EachBlock" && !some(n.body, (c) => isElement(c) && CHOICE.test(c.name))) {
			return void report(n.start, "{#each} draws a list: give it its own page and link to it from one row");
		}
		for (const [key, value] of Object.entries(n)) if (key !== "metadata") contents(value);
	};

	/** Of the branches a block chooses between, one shows: the longest counts. */
	const branches = (nodes: unknown[], state: State, inGroup: boolean): State =>
		nodes
			.filter(Boolean)
			.map((n) => walk(n, state, inGroup))
			.reduce((a, b) => ({ groups: Math.max(a.groups, b.groups), rows: Math.max(a.rows, b.rows), last: Math.max(a.last, b.last) }), state);

	const group = (el: Element, state: State): State => {
		const groups = state.groups + 1;
		if (groups === MAX_GROUPS + 1) report(el.start, `more than ${MAX_GROUPS} groups: give some their own page`);
		const { rows } = walk(el.fragment, { groups: 0, rows: 0, last: -1 }, true);
		if (rows > MAX_ROWS) report(el.start, `${rows} rows in one group, at most ${MAX_ROWS}: give the group its own page`);
		const value = attribute(el, "kind")?.value;
		const parts = Array.isArray(value) ? value : [];
		const kind = parts.length === 1 && parts[0].type === "Text" ? parts[0].data : null;
		const place = (ORDER as readonly string[]).indexOf(kind ?? "");
		if (place < 0) {
			report(el.start, `SettingsGroup needs a plain kind, one of ${ORDER.join(", ")}`);
			return { ...state, groups };
		}
		if (place < state.last) report(el.start, `the ${kind} group is after ${ORDER[state.last]}: the order is ${ORDER.join(", ")}`);
		return { ...state, groups, last: Math.max(place, state.last) };
	};

	const element = (el: Element, state: State, inGroup: boolean): State => {
		if (GROUP.has(el.name) && !inGroup) return group(el, state);
		if (ROW.has(el.name) && inGroup) {
			contents(el.fragment);
			return { ...state, rows: state.rows + 1 };
		}
		if (BESIDE.test(el.name) || OVERLAY.test(el.name) || CONFIRM.test(el.name) || isHidden(el)) {
			contents(el);
			return state;
		}
		if (!inGroup && WRAPPER.has(el.name)) return walk(el.fragment, state, inGroup);
		// The page's shell: its children are the page, in a snippet or not.
		if (!inGroup && /^[A-Z]/.test(el.name) && some(el.fragment, isGroup)) {
			return el.fragment.nodes.reduce<State>((s, n) => {
				if (n.type !== "SnippetBlock") return walk(n, s, inGroup);
				if (some(n.body, isGroup)) return walk(n.body, s, inGroup);
				contents(n.body);
				return s;
			}, state);
		}
		report(el.start, inGroup ? `<${el.name}> in a group: a group holds SettingsRows` : `<${el.name}> outside a group: put it in a SettingsRow, or on its own page`);
		return state;
	};

	const walk = (node: unknown, state: State, inGroup: boolean): State => {
		if (Array.isArray(node)) return node.reduce<State>((s, n) => walk(n, s, inGroup), state);
		const n = node as Node;
		switch (n.type) {
			case "Fragment":
				return walk(n.nodes, state, inGroup);
			case "IfBlock":
				return branches([n.consequent, n.alternate], state, inGroup);
			case "AwaitBlock":
				return branches([n.pending, n.then, n.catch], state, inGroup);
			case "KeyBlock":
				return walk(n.fragment, state, inGroup);
			case "EachBlock":
				report(n.start, "{#each} draws a list: give it its own page and link to it from one row");
				return state;
			case "RenderTag": {
				const call = (n as unknown as AST.RenderTag).expression;
				const callee = call.type === "CallExpression" ? call.callee : call.expression.callee;
				const block = callee.type === "Identifier" ? snippets.get(callee.name) : undefined;
				if (!block || rendering.has(block.expression.name)) return state;
				rendering.add(block.expression.name);
				const after = walk(block.body, state, inGroup);
				rendering.delete(block.expression.name);
				return after;
			}
			case "Text":
				if (String(n.data).trim()) report(n.start + String(n.data).search(/\S/), `loose text ${inGroup ? "in" : "outside"} a group: put it in a row's or a group's description`);
				return state;
			case "ExpressionTag":
			case "HtmlTag":
				report(n.start, `loose text ${inGroup ? "in" : "outside"} a group: put it in a row's or a group's description`);
				return state;
			default:
				return isElement(n) ? element(n, state, inGroup) : state;
		}
	};

	walk(root.fragment, { groups: 0, rows: 0, last: -1 }, false);
	return [...found.values()].sort((a, b) => a.line - b.line);
}
