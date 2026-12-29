/**
 * The guard's `long-page` rule (README, "Long pages"): a page with five or more sections lists them with
 * `SectionNav`. This counts the section titles written out in a page and in the components it shows: an
 * `<h2>`, a card's title and `PageHeader` with `level={2}`.
 *
 * - Of `{#if}` and `{:else}` only one shows, so the longer one counts; an `{#if}` alone counts as shown.
 * - Not counted: what an `{#each}` draws, a hidden title (`sr-only`), a dialog or another overlay, and
 *   what is in a tab, since one tab shows at a time.
 * - A page with tabs of its own (`Tabs`, `Tabs.Root`, `ProjectTabs`) is left alone: which tab is long, a source check cannot tell.
 *
 * So it cannot see sections drawn in a loop, or titled some other way.
 */
import { SECTION_NAV_MIN } from "../components/section-nav/section-nav.js";
import type { AST } from "svelte/compiler";
import { attribute, isElement, isHidden, OVERLAY, some, within, type Element, type Node } from "./page-actions.js";
import { givenSnippets, type Component, type PageTree } from "./page-tree.js";

export type LongPage = {
	/** Where the section stands that makes it too long, in the page. */
	line: number;
	sections: number;
};

const TABS = /Tabs(\.Root)?$/;
const TAB_CONTENT = /Tabs(\.)?Content$/;

/** How many sections a page has when it has too many for a page without the list, or `null`. */
export function longPage(tree: PageTree, page: string): LongPage | null {
	const counts = new Map<string, number>();
	let fifth: number | null = null;

	/** The sections in one component's file. `0` for one that is being counted: a component may show itself. */
	const inFile = (path: string): number => {
		const known = counts.get(path);
		if (known !== undefined) return known;
		counts.set(path, 0);
		const total = inFragment(tree.component(path), path === page);
		counts.set(path, total);
		return total;
	};

	const inFragment = (component: Component, own: boolean): number => {
		const rendering = new Set<string>();

		const isTitle = (el: Element): boolean => {
			if (isHidden(el)) return false;
			if (el.name === "h2") return true;
			const entry = component.entry(el.name);
			const name = component.kitName(el.name);
			if (entry === "card") return name === "Title" || name === "CardTitle";
			return entry === "page-header" && name === "PageHeader" && some(attribute(el, "level"), (n) => n.type === "Literal" && n.value === 2);
		};

		/** A snippet where its name is used. */
		const snippet = (name: string, before: number): number => {
			const body = component.snippets.get(name);
			if (!body || rendering.has(name)) return before;
			rendering.add(name);
			const after = walk(body, before);
			rendering.delete(name);
			return after;
		};

		/** The count after `node`, from the count before it. */
		const walk = (node: unknown, before: number): number => {
			if (Array.isArray(node)) return node.reduce<number>((n, child) => walk(child, n), before);
			if (!node || typeof node !== "object") return before;
			const n = node as Node;
			const longest = (branches: unknown[]) => Math.max(before, ...branches.filter(Boolean).map((branch) => walk(branch, before)));
			switch (n.type) {
				case "Fragment":
					return walk(n.nodes, before);
				case "IfBlock":
					return longest([n.consequent, n.alternate]);
				case "AwaitBlock":
					return longest([n.pending, n.then, n.catch]);
				case "KeyBlock":
					return walk(n.fragment, before);
				case "RenderTag": {
					const call = (n as unknown as AST.RenderTag).expression;
					const callee = call.type === "CallExpression" ? call.callee : call.expression.callee;
					return callee.type === "Identifier" ? snippet(callee.name, before) : before;
				}
				default:
					return isElement(n) ? element(n, before) : before;
			}
		};

		const element = (el: Element, before: number): number => {
			if (OVERLAY.test(el.name) || TABS.test(el.name) || TAB_CONTENT.test(el.name)) return before;
			const file = component.file(el.name);
			const title = isTitle(el);
			let after = before + (title ? 1 : 0) + (file ? inFile(file) : 0);
			if (own && before < SECTION_NAV_MIN && after >= SECTION_NAV_MIN) fifth ??= el.start;
			// A card's title may hold the heading: `<Card.Title><h2>…`.
			if (title) return after;
			// A snippet given to a component, inside it or by name, is a part it shows.
			for (const n of within(el.attributes)) if (n.type === "Identifier") after = snippet(String(n.name), after);
			for (const given of givenSnippets(el)) after = walk(given.body, after);
			return walk(el.fragment, after);
		};

		return walk(component.fragment, 0);
	};

	if ([...within(tree.component(page).fragment)].some((n) => isElement(n) && TABS.test(n.name))) return null;
	const sections = inFile(page);
	if (sections < SECTION_NAV_MIN || tree.shows(page, "section-nav")) return null;
	return { line: tree.component(page).line(fifth ?? 0), sections };
}
