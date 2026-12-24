/**
 * The guard's `decision-page` rule (README, "Approve pages"): a page where a person approves something
 * stands alone. This finds the route pages that show `ApprovalCard`, `ConsentCard` or `ApprovalWho`, in
 * the page itself or in a component it imports, so the guard can ask whether each is one of the
 * product's bare routes.
 *
 * It follows imports of `.svelte` files by a relative path or `$lib`. It cannot see a card that comes
 * through an index file, an `import()`, another alias or a variable, a card in a layout, or a decision
 * page that uses none of the three.
 */
import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { parse, type AST } from "svelte/compiler";
import { within } from "./page-actions.js";

const ENTRY = /^@more-than-code\/product-kit-web\/(approval|consent)$/;
const CARDS = new Set(["ApprovalCard", "ApprovalWho", "ConsentCard"]);
const PAGE = /^src\/routes\/(?:(.+)\/)?\+page(?:@[^/]*)?\.svelte$/;

/** The address of a route page, as its folders spell it without groups: `/catalog/[id]`. `null` for another file. */
export function routePath(file: string): string | null {
	const match = PAGE.exec(file);
	if (!match) return null;
	const parts = (match[1] ?? "").split("/").filter((part) => part && !/^\(.*\)$/.test(part));
	return `/${parts.join("/")}`;
}

/** What one component imports: a card of the kit, and the other components. */
function read(source: string): { card: { name: string; line: number } | null; imports: { from: string; line: number }[] } {
	const root = parse(source, { modern: true });
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const imports: { from: string; line: number }[] = [];
	let card: { name: string; line: number } | null = null;
	for (const script of [root.module, root.instance] as (AST.Script | null)[]) {
		for (const node of script?.content.body ?? []) {
			if (node.type !== "ImportDeclaration" || (node as { importKind?: string }).importKind === "type") continue;
			const at = line((node as unknown as { start: number }).start);
			const from = String(node.source.value);
			if (from.endsWith(".svelte")) imports.push({ from, line: at });
			if (card || !ENTRY.test(from)) continue;
			for (const specifier of node.specifiers) {
				if ((specifier as { importKind?: string }).importKind === "type") continue;
				const name =
					specifier.type === "ImportSpecifier" && specifier.imported.type === "Identifier"
						? specifier.imported.name
						: specifier.type === "ImportNamespaceSpecifier"
							? [...within(root.fragment)]
									.map((n) => String(n.name ?? "").split("."))
									.find(([space, member]) => space === specifier.local.name && CARDS.has(member))?.[1]
							: undefined;
				if (name && CARDS.has(name)) card = { name, line: at };
			}
		}
	}
	return { card, imports };
}

export type DecisionCard = {
	/** The import's line in the page. */
	line: number;
	card: string;
	/** The component that shows it, when it is not the page itself: an absolute path. */
	via?: string;
};

/** Finds the decision card a page shows, reading each component once however many pages use it. */
export function decisionCards(root: string): (page: string) => DecisionCard | null {
	const cache = new Map<string, ReturnType<typeof read>>();
	const file = (path: string) => {
		let found = cache.get(path);
		if (!found) {
			try {
				found = read(readFileSync(path, "utf8"));
			} catch (e) {
				throw new Error(`kit guard: cannot parse ${path}: ${e instanceof Error ? e.message : String(e)}`);
			}
			cache.set(path, found);
		}
		return found;
	};
	const target = (from: string, spec: string): string | null => {
		const path = spec.startsWith("$lib/") ? join(root, "src/lib", spec.slice(5)) : spec.startsWith(".") ? resolve(dirname(from), spec) : null;
		return path && existsSync(path) && statSync(path).isFile() ? path : null;
	};
	const find = (path: string, seen: Set<string>): { line: number; card: string; in: string } | null => {
		if (seen.has(path)) return null;
		seen.add(path);
		const { card, imports } = file(path);
		if (card) return { line: card.line, card: card.name, in: path };
		for (const { from, line } of imports) {
			const next = target(path, from);
			const hit = next && find(next, seen);
			if (hit) return { ...hit, line };
		}
		return null;
	};
	return (page) => {
		const hit = find(page, new Set());
		return hit && { line: hit.line, card: hit.card, ...(hit.in !== page && { via: hit.in }) };
	};
}
