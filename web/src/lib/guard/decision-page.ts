/**
 * The guard's `decision-page` rule (README, "Approve pages"): a page where a person approves something
 * stands alone. This finds the route pages that show `ApprovalCard`, `ConsentCard`, `SaveCard` or `ApprovalWho`, in
 * the page itself or in a component it imports, so the guard can ask whether each is one of the
 * product's bare routes.
 *
 * And the `decision-impact` rule: a page that shows `ApprovalWho` by itself, for a form of its own,
 * shows `ApprovalLevel` and `ApprovalTouches` too. The cards draw both from their required `impact`.
 *
 * It follows imports of `.svelte` files by a relative path or `$lib`. It cannot see a card that comes
 * through an index file, an `import()`, another alias or a variable, a card in a layout, or a decision
 * page that uses none of the four.
 */
import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { parse, type AST } from "svelte/compiler";
import { within } from "./page-actions.js";

const ENTRY = /^@more-than-code\/product-kit-web\/(approval|consent)$/;
const CARDS = new Set(["ApprovalCard", "ApprovalWho", "ConsentCard", "SaveCard"]);
const IMPACT = ["ApprovalLevel", "ApprovalTouches"];
const PARTS = new Set([...CARDS, ...IMPACT]);
const PAGE = /^src\/routes\/(?:(.+)\/)?\+page(?:@[^/]*)?\.svelte$/;

/** The address of a route page, as its folders spell it without groups: `/catalog/[id]`. `null` for another file. */
export function routePath(file: string): string | null {
	const match = PAGE.exec(file);
	if (!match) return null;
	const parts = (match[1] ?? "").split("/").filter((part) => part && !/^\(.*\)$/.test(part));
	return `/${parts.join("/")}`;
}

/** What one component imports: the kit's parts of a decision page, in order, and the other components. */
function read(source: string): { parts: { name: string; line: number }[]; imports: { from: string; line: number }[] } {
	const root = parse(source, { modern: true });
	const line = (at: number) => source.slice(0, at).split("\n").length;
	const imports: { from: string; line: number }[] = [];
	const parts: { name: string; line: number }[] = [];
	for (const script of [root.module, root.instance] as (AST.Script | null)[]) {
		for (const node of script?.content.body ?? []) {
			if (node.type !== "ImportDeclaration" || (node as { importKind?: string }).importKind === "type") continue;
			const at = line((node as unknown as { start: number }).start);
			const from = String(node.source.value);
			if (from.endsWith(".svelte")) imports.push({ from, line: at });
			if (!ENTRY.test(from)) continue;
			for (const specifier of node.specifiers) {
				if ((specifier as { importKind?: string }).importKind === "type") continue;
				const names =
					specifier.type === "ImportSpecifier" && specifier.imported.type === "Identifier"
						? [specifier.imported.name]
						: specifier.type === "ImportNamespaceSpecifier"
							? [...within(root.fragment)]
									.map((n) => String(n.name ?? "").split("."))
									.filter(([space]) => space === specifier.local.name)
									.map(([, member]) => member)
							: [];
				for (const name of names) if (PARTS.has(name)) parts.push({ name, line: at });
			}
		}
	}
	return { parts, imports };
}

/** The file an import names by a relative path or `$lib`, or `null`. */
export function componentFile(root: string, from: string, spec: string): string | null {
	const path = spec.startsWith("$lib/") ? join(root, "src/lib", spec.slice(5)) : spec.startsWith(".") ? resolve(dirname(from), spec) : null;
	return path && existsSync(path) && statSync(path).isFile() ? path : null;
}

export type DecisionCard = {
	/** The import's line in the page. */
	line: number;
	card: string;
	/** The component that shows it, when it is not the page itself: an absolute path. */
	via?: string;
};

export type DecisionPages = {
	/** The decision card a page shows, or `null`. */
	card: (page: string) => DecisionCard | null;
	/** A page's `ApprovalWho` that stands without the level or the touches, and which of them it lacks. */
	bareWho: (page: string) => (DecisionCard & { missing: string[] }) | null;
};

/** Reads the decision pages, each component once however many pages use it. */
export function decisionPages(root: string): DecisionPages {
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
	/** Every part a page shows, in itself or in a component it imports. `line` is the import's in the page. */
	const walk = function* (path: string, seen: Set<string>): Generator<{ line: number; name: string; in: string }> {
		if (seen.has(path)) return;
		seen.add(path);
		const { parts, imports } = file(path);
		for (const part of parts) yield { ...part, in: path };
		for (const { from, line } of imports) {
			const next = componentFile(root, path, from);
			if (next) for (const hit of walk(next, seen)) yield { ...hit, line };
		}
	};
	const found = (page: string, hit: { line: number; name: string; in: string }): DecisionCard => ({
		line: hit.line,
		card: hit.name,
		...(hit.in !== page && { via: hit.in }),
	});
	return {
		card(page) {
			for (const hit of walk(page, new Set())) if (CARDS.has(hit.name)) return found(page, hit);
			return null;
		},
		bareWho(page) {
			const hits = [...walk(page, new Set())];
			const who = hits.find((hit) => hit.name === "ApprovalWho");
			const missing = IMPACT.filter((name) => !hits.some((hit) => hit.name === name));
			return who && missing.length ? { ...found(page, who), missing } : null;
		},
	};
}
