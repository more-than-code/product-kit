/**
 * The guard's `action-below-list` rule (README, "Page layout"): an action that starts something sits
 * above the list it acts on, never under it. This reads one `.svelte` source and reports each form,
 * button or connection that comes after a list
 *
 * - in the same section (a card, a `<section>`, or what follows a heading), or
 * - in the page itself: a list in no titled section is the page's own list, and a form after it is
 *   under it, in a card of its own too, unless that card or section has a list the form is above. A
 *   wrapper named `…Page`, `…Shell` or `…Layout` is the page, not a section, whatever its title, or
 * - anywhere after an `ActivityList`, which goes last on its page.
 *
 * A list is a `<table>`, `Table.Root` or `DataTable`, or a `<ul>` or `<ol>` with an `{#each}`, but not one
 * that is a value in a `<dl>`. Forms
 * in a list (row actions), in an `{#each}`, and in a dialog, sheet, popover or menu are left alone,
 * and so are a form that holds the list and anything in a header (`PageHeader`, `Card.Header`).
 * A comment, note or chat box under its thread is left alone too: a form whose one field is a
 * textarea, under a `<ul>` or `<ol>`. Under a table, or with another field, it is a form like any other.
 *
 * A plain button (`<button>` or `Button`, also in a form with nothing to fill in) is reported by its
 * words. Left alone: one that ends or answers what is above it ("Save", "Approve", "Try again") or
 * brings more of it ("Load more", "Show all"), by the text or the translation key in it; one with no
 * text, such as an icon in a composer; a link, unless it leaves the app (`data-sveltekit-reload`), as
 * Connect does; and one in a form with a field or in a dialog's footer. A button whose words
 * come from a variable is reported: the check cannot read them.
 */
import { parse, type AST } from "svelte/compiler";

export type Node = { type: string; start: number; [key: string]: unknown };
export type Element = Node & { name: string; attributes: AST.BaseElement["attributes"]; fragment: AST.Fragment };

/** Where the walk stands: the line of the list a form here would be under, if any. */
type State = {
	/** An activity list, which nothing goes under. */
	last: number | null;
	/** The page's own list. */
	page: number | null;
	/** This section's list. */
	section: number | null;
	/** The section has a title a person sees, so its list is the section's, not the page's. */
	titled: boolean;
	/** Forms in this titled section that are only under the page's list: its own list, if one follows, clears them. */
	waiting: number[];
};

/** Matches any of the words in a text or a translation key: "Load more", `load_more`, `list.loadMore`. */
function words(alternatives: string): RegExp {
	return new RegExp(`(?:^|[^a-z])(?:${alternatives.replaceAll(" ", "[\\s_.-]*")})(?![a-z])`, "i");
}

export type ActionBelowList = { line: number; match: string; listLine: number };

/** The kit's list that goes last on a page: nothing after it, in any section, is above it. */
const LAST = "ActivityList";
/** The kit's connections: each is an action, Connect, with its words around it. */
const CONNECTIONS = new Set(["ConnectionRow", "ConnectionPanel"]);
const BUTTONS = new Set(["button", "Button"]);
/** A wrapper a product draws its whole page in, such as Briefed's `PageShell`. */
const PAGE = /(Page|Shell|Layout)$/;
const OVERLAY_FOOTER = /(Dialog|Sheet|Drawer|Popover)\.Footer$/;
/** Words that finish what is above. Not start, send, reset or copy: "Send invite" begins something. */
const FINISHES = words(
	"save|saving|cancel|discard|approve|decline|allow|deny|submit|done|close|confirm|continue|finish|complete|back|next|previous|retry|try again|undo|dismiss",
);
/** The same words on the whole list are a bulk action. */
const BULK = words("(?:approve|decline|allow|deny|dismiss|retry) all");
const BRINGS_MORE = words("(?:load|show|view|see) (?:more|less|fewer|all|older|newer)|older|newer");
export const TABLES = new Set(["table", "Table.Root", "DataTable"]);
const SECTIONS = new Set(["section", "article", "aside", "Card.Root"]);
const HEADINGS = new Set(["h2", "h3", "h4", "Card.Title"]);
/** Content a person opens: a form in there is not in the page. */
export const OVERLAY = /(Dialog|Sheet|Drawer|Popover|Confirm|Modal|Menu|Tooltip)(\.Root)?$/;
const HEADERS = new Set(["PageHeader", "RecordHeader", "Card.Header", "Card.Action"]);
const FIELD = /^(input|textarea|select)$|(Input|Textarea|Select|Checkbox|Switch|RadioGroup|Picker|Field|Label)(\.Root)?$/;
/** Components that are a form, or a button that opens one: the kit's `FormDialog`, a local `InviteForm`. */
export const FORM = /Form(Dialog)?(\.Root)?$/;

export const isElement = (n: Node): n is Element => "attributes" in n && "fragment" in n && typeof n.name === "string";

/** Every node under `node`, in source order. */
export function* within(node: unknown): Generator<Node> {
	if (Array.isArray(node)) for (const n of node) yield* within(n);
	else if (node && typeof node === "object") {
		if (typeof (node as Node).type === "string") yield node as Node;
		for (const [key, value] of Object.entries(node)) if (key !== "metadata") yield* within(value);
	}
}

export const some = (node: unknown, test: (n: Node) => boolean): boolean => {
	for (const n of within(node)) if (test(n)) return true;
	return false;
};

export const attribute = (el: Element, name: string) =>
	el.attributes.find((a): a is AST.Attribute => a.type === "Attribute" && a.name === name);

export const isHidden = (el: Element): boolean =>
	some(attribute(el, "class"), (n) => (n.type === "Text" && /(^|\s)sr-only(\s|$)/.test(String(n.data))));

export const isList = (el: Element): boolean =>
	TABLES.has(el.name) || ((el.name === "ul" || el.name === "ol") && some(el.fragment, (n) => n.type === "EachBlock"));

const isLevel2 = (el: Element): boolean => some(attribute(el, "level"), (n) => n.type === "Literal" && n.value === 2);

const hasType = (el: Element, type: string): boolean => some(attribute(el, "type"), (n) => n.type === "Text" && n.data === type);

/** A form with nothing to fill in is a plain button. */
export const hasField = (form: Element): boolean => some(form.fragment, (n) => isElement(n) && FIELD.test(n.name) && !hasType(n, "hidden"));

/** A comment, note or chat box: one textarea to write in, and at most a file to attach. */
const isComposer = (el: Element): boolean => {
	if (el.name !== "form") return false;
	const fields = [...within(el.fragment)].filter(
		(n): n is Element => isElement(n) && FIELD.test(n.name) && !/label$/i.test(n.name) && !hasType(n, "hidden") && !hasType(n, "file"),
	);
	return fields.length === 1 && /textarea$/i.test(fields[0].name);
};

/** A dialog with its own button, holding a form: the button is an action in the page. */
const opensForm = (el: Element): boolean =>
	some(el.fragment, (n) => isElement(n) && n.name.endsWith(".Trigger")) &&
	some(el.fragment, (n) => isElement(n) && (n.name === "form" || FORM.test(n.name)));

/** The words a button shows, as far as the source says: its text, and the strings in its expressions. */
function shownText(node: unknown): string {
	if (Array.isArray(node)) return node.map(shownText).join(" ");
	if (!node || typeof node !== "object") return "";
	const n = node as Node;
	if (n.type === "Text") return String(n.data);
	if (n.type === "ExpressionTag") {
		const strings = [...within(n.expression)].flatMap((e) =>
			e.type === "Literal" ? [String(e.value)] : e.type === "TemplateElement" ? [(e.value as { raw: string }).raw] : [],
		);
		return strings.join(" ").trim() || "?";
	}
	if (n.type === "IfBlock") return shownText([n.consequent, n.alternate]);
	if (n.type === "Fragment") return shownText(n.nodes);
	return isElement(n) ? shownText(n.fragment) : "";
}

/** A button that starts something, going by its words. */
const startsSomething = (el: Element): boolean => {
	if (attribute(el, "form") || (attribute(el, "href") && !attribute(el, "data-sveltekit-reload"))) return false;
	const text = shownText(el.fragment).replace(/([a-z])([A-Z])/g, "$1 $2").trim();
	return text !== "" && (BULK.test(text) || (!FINISHES.test(text) && !BRINGS_MORE.test(text)));
};

/** The forms, buttons and connections that sit under a list. */
export function findActionsBelowLists(source: string): ActionBelowList[] {
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const found = new Map<number, ActionBelowList>();
	const root = parse(source, { modern: true });
	const snippets = new Map<string, AST.SnippetBlock>();
	for (const n of within(root.fragment)) {
		if (n.type === "SnippetBlock") {
			const block = n as unknown as AST.SnippetBlock;
			snippets.set(block.expression.name, block);
		}
	}
	const rendering = new Set<string>();
	/** Where the tables start: a composer has a thread above it, not a table. */
	const tables = new Set<number>();

	/** In a form with a field, or an overlay's footer: its buttons end what is above them. */
	let ending = false;

	const report = (el: Element, state: State) => {
		const list = state.section ?? state.last ?? state.page;
		if (list === null || (isComposer(el) && !tables.has(list))) return;
		found.set(el.start, { line: line(el.start), match: `<${el.name}>`, listLine: line(list) });
		if (state.section === null && state.last === null) state.waiting.push(el.start);
	};

	/** Walks the branches a block chooses between: none is under another, and what follows is under all. */
	const branches = (nodes: unknown[], state: State): State => {
		const ends = nodes.filter(Boolean).map((n) => walk(n, state));
		return {
			last: ends.find((s) => s.last !== null)?.last ?? state.last,
			page: ends.find((s) => s.page !== null)?.page ?? state.page,
			section: ends.find((s) => s.section !== null)?.section ?? state.section,
			titled: state.titled || ends.some((s) => s.titled),
			waiting: ends.find((s) => s.waiting !== state.waiting)?.waiting ?? state.waiting,
		};
	};

	/** A titled section starts here. */
	const title = (state: State): State => ({ last: state.last, page: state.page, section: null, titled: true, waiting: [] });

	/** Walks the element's content, where a button ends something. */
	const walkEnding = (el: Element, state: State): State => {
		const outer = ending;
		ending = true;
		const after = walk(el.fragment, state);
		ending = outer;
		return after;
	};

	const element = (el: Element, state: State): State => {
		if (el.name === LAST) return { ...state, last: el.start };
		if (isList(el)) {
			if (TABLES.has(el.name)) tables.add(el.start);
			if (!state.titled) return { ...state, page: el.start, section: el.start };
			for (const form of state.waiting.splice(0)) found.delete(form);
			return { ...state, section: el.start };
		}
		if (HEADERS.has(el.name)) {
			const inner = walk(el.fragment, { last: null, page: null, section: null, titled: false, waiting: [] });
			return inner.titled || (el.name === "PageHeader" && isLevel2(el)) ? title(state) : state;
		}
		if (el.name === "form" || FORM.test(el.name)) {
			if (el.name === "form" && !hasField(el)) return walk(el.fragment, state);
			report(el, state);
			return walkEnding(el, state);
		}
		if (BUTTONS.has(el.name)) {
			if (!ending && startsSomething(el)) report(el, state);
			return state;
		}
		if (CONNECTIONS.has(el.name)) {
			report(el, state);
			return state;
		}
		if (OVERLAY_FOOTER.test(el.name)) return walkEnding(el, state);
		if (OVERLAY.test(el.name)) {
			if (opensForm(el)) report(el, state);
			return state;
		}
		if (el.name === "dl") {
			walk(el.fragment, state);
			return state;
		}
		if (el.name === "nav" || el.name === "svelte:head") return state;
		if (HEADINGS.has(el.name)) return isHidden(el) ? state : title(state);
		// One tab is not under another.
		if (el.name === "Tabs.Content") {
			walk(el.fragment, state);
			return state;
		}
		const named = /^[A-Z]/.test(el.name) && !PAGE.test(el.name) && attribute(el, "title") !== undefined;
		if (named || SECTIONS.has(el.name)) {
			const inner = walk(el.fragment, named ? title(state) : state);
			// A card with no title of its own is part of the section around it.
			return inner.waiting === state.waiting ? inner : { ...state, last: inner.last, page: inner.page };
		}
		return walk(el.fragment, state);
	};

	const walk = (node: unknown, state: State): State => {
		if (Array.isArray(node)) return node.reduce<State>((s, n) => walk(n, s), state);
		const n = node as Node;
		switch (n.type) {
			case "Fragment":
				return walk(n.nodes, state);
			case "IfBlock":
				return branches([n.consequent, n.alternate], state);
			case "AwaitBlock":
				return branches([n.pending, n.then, n.catch], state);
			case "KeyBlock":
				return walk(n.fragment, state);
			case "RenderTag": {
				const call = (n as unknown as AST.RenderTag).expression;
				const callee = call.type === "CallExpression" ? call.callee : call.expression.callee;
				const block = callee.type === "Identifier" ? snippets.get(callee.name) : undefined;
				if (!block || rendering.has(block.expression.name)) return state;
				rendering.add(block.expression.name);
				const after = walk(block.body, state);
				rendering.delete(block.expression.name);
				return after;
			}
			default:
				return isElement(n) ? element(n, state) : state;
		}
	};

	walk(root.fragment, { last: null, page: null, section: null, titled: false, waiting: [] });
	return [...found.values()].sort((a, b) => a.line - b.line);
}
