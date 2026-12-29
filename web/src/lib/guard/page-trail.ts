/**
 * The guard's `page-trail` rule (README, "Breadcrumbs"): a page below a main page shows its fixed place
 * with `Breadcrumbs`, in itself, in a component it shows or in a layout around it.
 *
 * A page that draws nothing (a redirect) needs none. The rule cannot tell whether the path shown is the
 * right one, or whether a page shows it in every state.
 */
import { existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { isElement, within } from "./page-actions.js";
import type { PageTree } from "./page-tree.js";

/** Whether a route page has to show breadcrumbs and does not. `page` is its absolute path. */
export function lacksTrail(tree: PageTree, root: string, page: string): boolean {
	const drawn = [...within(tree.component(page).fragment)].some((n) => isElement(n) && !n.name.startsWith("svelte:") && n.name !== "title");
	if (!drawn || tree.shows(page, "breadcrumb")) return false;
	const routes = join(root, "src/routes");
	for (let dir = dirname(page); ; dir = dirname(dir)) {
		for (const name of ["+layout.svelte", "+layout@.svelte"]) {
			const layout = join(dir, name);
			if (existsSync(layout) && tree.shows(layout, "breadcrumb")) return false;
		}
		if (dir === routes || dir === dirname(dir)) return true;
	}
}
