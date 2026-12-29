/**
 * What a route page is made of, for the rules that look past one file (`page-trail`, `long-page`): each
 * component's markup, and what the names in it stand for. It follows imports of `.svelte` files by a
 * relative path or `$lib`, and only those the markup uses. It cannot follow an index file, an
 * `import()`, another alias or a component in a variable.
 */
import { readFileSync } from "node:fs";
import { parse, type AST } from "svelte/compiler";
import { componentFile } from "./decision-page.js";
import { isElement, within } from "./page-actions.js";

const KIT = /^@more-than-code\/product-kit-web\/([\w-]+)$/;

export type Component = {
	fragment: AST.Fragment;
	line: (at: number) => number;
	/** The product's own component a name in the markup stands for: an absolute path. */
	file: (name: string) => string | undefined;
	/** The kit entry a name in the markup comes from: `breadcrumb` for `Breadcrumbs`, and for `Trail.Root`. */
	entry: (name: string) => string | undefined;
	/** The kit's own name for it, when it is imported under another: `PageHeader`. */
	kitName: (name: string) => string | undefined;
};

export type PageTree = {
	component: (path: string) => Component;
	/** Whether the page, or a component it shows, shows something of a kit entry. */
	shows: (path: string, entry: string) => boolean;
};

export function pageTree(root: string): PageTree {
	const cache = new Map<string, Component>();

	const component = (path: string): Component => {
		const known = cache.get(path);
		if (known) return known;
		const source = readFileSync(path, "utf8");
		let ast: AST.Root;
		try {
			ast = parse(source, { modern: true });
		} catch (e) {
			throw new Error(`kit guard: cannot parse ${path}: ${e instanceof Error ? e.message : String(e)}`);
		}
		const files = new Map<string, string>();
		const kit = new Map<string, { entry: string; name: string }>();
		for (const node of [ast.module, ast.instance].flatMap((script) => script?.content.body ?? [])) {
			if (node.type !== "ImportDeclaration") continue;
			const from = String(node.source.value);
			const entry = KIT.exec(from)?.[1];
			const file = from.endsWith(".svelte") ? componentFile(root, path, from) : null;
			for (const specifier of node.specifiers) {
				const local = specifier.local.name;
				if (file) files.set(local, file);
				if (entry) kit.set(local, { entry, name: specifier.type === "ImportSpecifier" && specifier.imported.type === "Identifier" ? specifier.imported.name : "" });
			}
		}
		const found: Component = {
			fragment: ast.fragment,
			line: (at) => source.slice(0, at).split("\n").length,
			file: (name) => files.get(name),
			entry: (name) => kit.get(name.split(".")[0])?.entry,
			// Through a namespace (`import * as Card`) the member is the name.
			kitName: (name) => (name.includes(".") ? name.split(".")[1] : kit.get(name)?.name),
		};
		cache.set(path, found);
		return found;
	};

	const shows = (path: string, entry: string, seen = new Set<string>()): boolean => {
		if (seen.has(path)) return false;
		seen.add(path);
		const { fragment, file, entry: entryOf } = component(path);
		for (const node of within(fragment)) {
			if (!isElement(node)) continue;
			if (entryOf(node.name) === entry) return true;
			const next = file(node.name);
			if (next && shows(next, entry, seen)) return true;
		}
		return false;
	};

	return { component, shows: (path, entry) => shows(path, entry) };
}
