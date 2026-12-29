/**
 * The guard's `page-trail` rule (README, "Breadcrumbs"): a page below a main page shows its fixed place
 * with `Breadcrumbs`, in itself, in a component it shows or in a layout around it. Which layouts are
 * around it goes as SvelteKit has it, `+page@.svelte` and `+layout@(app).svelte` too.
 *
 * A page that draws nothing (a redirect) needs none. The rule cannot tell whether the path shown is the
 * right one, or whether a page shows it in every state.
 */
import { readdirSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import type { PageTree } from "./page-tree.js";

/** Elements that draw nothing. */
const UNSEEN = /^svelte:(window|document|body|options)$/;
const LAYOUT = /^\+layout(?:@(.*))?\.svelte$/;

/** The folder a name after `@` stands for, from `dir` up: the nearest of that name, or the routes' own for none. */
function resetTo(routes: string, dir: string, name: string): string {
	while (dir !== routes && basename(dir) !== name) dir = dirname(dir);
	return dir;
}

/** The layouts around a page, the nearest first. */
function layouts(routes: string, page: string): string[] {
	const found: string[] = [];
	const reset = /^\+page@(.*)\.svelte$/.exec(basename(page))?.[1];
	let dir = reset === undefined ? dirname(page) : resetTo(routes, dirname(page), reset);
	for (;;) {
		const name = readdirSync(dir).find((file) => LAYOUT.test(file));
		if (name) found.push(join(dir, name));
		if (dir === routes) return found;
		const up = name && LAYOUT.exec(name)?.[1];
		dir = up === undefined ? dirname(dir) : resetTo(routes, dirname(dir), up);
	}
}

/** Whether a route page has to show breadcrumbs and does not. `page` is its absolute path. */
export function lacksTrail(tree: PageTree, root: string, page: string): boolean {
	if (tree.component(page).elements.every((el) => UNSEEN.test(el.name))) return false;
	return ![page, ...layouts(join(root, "src/routes"), page)].some((file) => tree.shows(file, "breadcrumb"));
}
