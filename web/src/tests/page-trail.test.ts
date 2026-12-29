// @vitest-environment node
// The guard's page-trail rule: a page below a main page shows its place with Breadcrumbs.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, type GuardOptions } from "../lib/guard/index.js";

const KIT = "@more-than-code/product-kit-web";
const PAGE = "src/routes/projects/[id]/+page.svelte";
const trail = `<script lang="ts">\n\timport { Breadcrumbs } from "${KIT}/breadcrumb";\n</script>\n<Breadcrumbs items={[]} />`;
const plain = "<h1>Shop</h1>";
const uses = (spec: string, markup = "<Part />") => `<script lang="ts">\n\timport Part from "${spec}";\n</script>\n${markup}`;

const run = (files: Record<string, string>, options: Omit<GuardOptions, "root"> = {}) => {
	const root = mkdtempSync(join(tmpdir(), "kit-trail-"));
	try {
		for (const [path, text] of Object.entries(files)) {
			mkdirSync(dirname(join(root, path)), { recursive: true });
			writeFileSync(join(root, path), text);
		}
		return checkKitGuard({ root, components: [], ...options });
	} finally {
		rmSync(root, { recursive: true, force: true });
	}
};

describe("checkKitGuard: page-trail", () => {
	it("is on by default and names the page's address", () => {
		expect(run({ [PAGE]: plain })).toEqual([
			{
				rule: "page-trail",
				file: PAGE,
				detail: "/projects/[id] does not show its place: put Breadcrumbs above its title, or list it in topPages if nothing is above it",
			},
		]);
	});

	it.each<[string, Record<string, string>]>([
		["in the page", { [PAGE]: trail }],
		["in a snippet of a kit component", { [PAGE]: `<script>import { PageHeader } from "${KIT}/page-header"; import { Breadcrumbs } from "${KIT}/breadcrumb";</script><PageHeader title="a">{#snippet before()}<Breadcrumbs items={[]} />{/snippet}</PageHeader>` }],
		["under another name", { [PAGE]: `<script>import { Breadcrumbs as Trail } from "${KIT}/breadcrumb";</script><Trail items={[]} />` }],
		["made of the entry's parts", { [PAGE]: `<script>import * as Trail from "${KIT}/breadcrumb";</script><Trail.Root />` }],
		["in a component of a component, past a cycle", { [PAGE]: uses("$lib/Outer.svelte"), "src/lib/Outer.svelte": uses("./parts/Inner.svelte"), "src/lib/parts/Inner.svelte": `<script>import Outer from "../Outer.svelte"; import { Breadcrumbs } from "${KIT}/breadcrumb";</script><Outer /><Breadcrumbs items={[]} />` }],
		["in a layout around it", { [PAGE]: plain, "src/routes/projects/+layout.svelte": trail }],
		["in a layout with a reset of its own", { "src/routes/(app)/p/+page.svelte": plain, "src/routes/(app)/p/+layout@(app).svelte": trail }],
		["in the layout a page resets to", { "src/routes/(app)/p/[id]/+page@(app).svelte": plain, "src/routes/(app)/+layout.svelte": trail }],
		["in the root layout after a reset", { "src/routes/p/+page@.svelte": plain, "src/routes/+layout.svelte": trail }],
		["in a snippet passed on by name", { [PAGE]: `<script>import Part from "$lib/Part.svelte"; import { Breadcrumbs } from "${KIT}/breadcrumb";</script>{#snippet top()}<Breadcrumbs items={[]} />{/snippet}<Part before={top} />` }],
	])("is content with breadcrumbs %s", (_, files) => {
		expect(run(files)).toEqual([]);
	});

	it.each<[string, Record<string, string>]>([
		["imported and not shown", { [PAGE]: trail.replace("<Breadcrumbs items={[]} />", plain) }],
		["in a component the page imports and does not show", { [PAGE]: uses("$lib/Trail.svelte", plain), "src/lib/Trail.svelte": trail }],
		["of another package", { [PAGE]: trail.replace(KIT, "other-kit") }],
		["in a snippet nothing renders", { [PAGE]: trail.replace("<Breadcrumbs items={[]} />", `${plain}{#snippet a()}<Breadcrumbs items={[]} />{/snippet}{#snippet b()}{@render a()}{/snippet}`) }],
		["in the layout of another page", { [PAGE]: plain, "src/routes/hosts/+layout.svelte": trail }],
	])("reports breadcrumbs %s", (_, files) => {
		expect(run(files)).toMatchObject([{ rule: "page-trail", file: PAGE }]);
	});

	it.each<[string, string, Record<string, string>]>([
		["+page@", "src/routes/p/[id]/+page@.svelte", { "src/routes/p/+layout.svelte": trail }],
		["+page@ to a folder above it", "src/routes/(app)/p/[id]/+page@(app).svelte", { "src/routes/(app)/p/+layout.svelte": trail }],
		["+layout@ between them", "src/routes/p/[id]/+page.svelte", { "src/routes/p/+layout.svelte": trail, "src/routes/p/[id]/+layout@.svelte": "<main></main>" }],
	])("reports a page that leaves the layout with them: %s", (_, file, files) => {
		expect(run({ [file]: plain, ...files })).toMatchObject([{ rule: "page-trail", file }]);
	});

	it("reports a page that draws a component from a variable", () => {
		expect(run({ [PAGE]: "<svelte:component this={View} />" })).toMatchObject([{ rule: "page-trail" }]);
	});

	it("needs none on the start page, a listed top page, a bare page, a redirect or another file", () => {
		const files = {
			"src/routes/+page.svelte": plain,
			"src/routes/(app)/projects/+page.svelte": plain,
			"src/routes/approvals/[id]/+page.svelte": plain,
			"src/routes/old/+page.svelte": "<script>go();</script>\n<svelte:head><title>Old</title><meta name='robots' content='noindex' /></svelte:head>",
			"src/lib/Part.svelte": plain,
		};
		expect(run(files, { topPages: ["/projects"], bareRoutes: (path) => path.startsWith("/approvals/") })).toEqual([]);
	});

	it("refuses a top page that is not there, so the list stays right", () => {
		expect(() => run({ [PAGE]: trail }, { topPages: ["/project"] })).toThrow("no page at /project, listed in topPages");
	});

	it("takes an exception with a reason, and reports one that matches nothing", () => {
		const allow = { [`page-trail:${PAGE}`]: "comes with #12" };
		expect(run({ [PAGE]: plain }, { allow })).toEqual([]);
		expect(run({ [PAGE]: trail }, { allow })).toMatchObject([{ rule: "unused-allow", file: `page-trail:${PAGE}` }]);
	});
});
