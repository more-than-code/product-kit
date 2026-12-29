// @vitest-environment node
// The guard's long-page rule: a page with five or more sections lists them with SectionNav.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, type GuardOptions } from "../lib/guard/index.js";

const KIT = "@more-than-code/product-kit-web";
const PAGE = "src/routes/+page.svelte";
const h2 = (n: number) => "<section><h2>Part</h2></section>\n".repeat(n);
const imports = `<script lang="ts">
	import * as Card from "${KIT}/card";
	import { PageHeader } from "${KIT}/page-header";
	import { SectionNav } from "${KIT}/section-nav";
	import Part from "$lib/Part.svelte";
	import Group from "$lib/Group.svelte";
	import Tabs from "$lib/Tabs.svelte";
</script>
`;
const parts = {
	"src/lib/Part.svelte": "<section><h2>{title}</h2></section>",
	"src/lib/Group.svelte": `<script>import Part from "./Part.svelte";</script><Part /><Part />{@render children()}`,
	"src/lib/Tabs.svelte": "<nav></nav>",
};

const run = (markup: string, options: Omit<GuardOptions, "root"> = {}, file = PAGE) => {
	const root = mkdtempSync(join(tmpdir(), "kit-long-"));
	try {
		for (const [path, text] of Object.entries({ ...parts, [file]: imports + markup })) {
			mkdirSync(dirname(join(root, path)), { recursive: true });
			writeFileSync(join(root, path), text);
		}
		return checkKitGuard({ root, components: [], ...options });
	} finally {
		rmSync(root, { recursive: true, force: true });
	}
};
const sections = (markup: string) => Number(/^\d+/.exec(run(markup)[0]?.detail ?? "0")?.[0]);

describe("checkKitGuard: long-page", () => {
	it("is on by default, from five sections, and names the line of the fifth", () => {
		expect(run(h2(4))).toEqual([]);
		expect(run(h2(6))).toEqual([{ rule: "long-page", file: PAGE, line: 13, detail: "6 sections and no list of them: put SectionNav around them" }]);
	});

	it("counts a card's title, with a heading in it once, a section's PageHeader and a component each time it is shown", () => {
		expect(sections(`${h2(1)}<Card.Root><Card.Title>a</Card.Title></Card.Root><Card.Title><h2>b</h2></Card.Title><PageHeader title="c" level={2} /><Part title="d" /><Part title="e" />`)).toBe(6);
		expect(sections(`<PageHeader title="Page" />${h2(4)}`)).toBe(0);
		expect(sections(`<Group>${h2(3)}</Group>`)).toBe(5);
	});

	it("counts the longer of the branches a page chooses between", () => {
		expect(sections(`${h2(2)}{#if a}${h2(3)}{:else if b}${h2(4)}{:else}${h2(1)}{/if}`)).toBe(6);
		expect(sections(`{#if a}${h2(4)}{:else}${h2(4)}{/if}`)).toBe(0);
		expect(sections(`{#await a}${h2(2)}{:then b}${h2(3)}{/await}${h2(3)}`)).toBe(6);
	});

	it("counts a snippet where it is rendered or given to a component, not where it is written", () => {
		expect(sections(`{#snippet a()}${h2(5)}{/snippet}`)).toBe(0);
		expect(sections(`{#snippet a()}${h2(3)}{/snippet}{@render a()}${h2(2)}`)).toBe(5);
		expect(sections(`<Group>{#snippet more()}${h2(3)}{/snippet}</Group>`)).toBe(5);
		expect(sections(`{#snippet part()}${h2(3)}{/snippet}<Group more={part} />`)).toBe(5);
	});

	it.each([
		["a loop", `{#each a as b}<h2>{b}</h2>{/each}${h2(4)}`],
		["a dialog", `<Dialog.Root>${h2(1)}</Dialog.Root>${h2(4)}`],
		["a hidden title", `<h2 class="sr-only">x</h2>${h2(4)}`],
		["a hidden card title", `<Card.Title class="sr-only">x</Card.Title>${h2(4)}`],
		["a smaller heading", `${h2(4)}<h3>x</h3>`],
	])("does not count %s", (_, markup) => {
		expect(run(markup)).toEqual([]);
	});

	it.each([
		["with SectionNav around them", `<SectionNav sections={[]}>${h2(6)}</SectionNav>`],
		["with tabs of its own", `<Tabs items={[]} />{#if a}${h2(6)}{/if}`],
	])("leaves alone a page %s", (_, markup) => {
		expect(run(markup)).toEqual([]);
	});

	it("is not content with a SectionNav nothing renders", () => {
		expect(sections(`{#snippet a()}<SectionNav sections={[]} />{/snippet}${h2(5)}`)).toBe(5);
	});

	it("leaves a Settings page to its own rule", () => {
		expect(run(h2(6), { topPages: ["/settings"] }, "src/routes/settings/+page.svelte").map((v) => v.rule)).toEqual(["settings-page"]);
	});

	it("takes an exception with a reason, and reports one that matches nothing", () => {
		const allow = { [`long-page:${PAGE}`]: "tiles of a dashboard" };
		expect(run(h2(5), { allow })).toEqual([]);
		expect(run(h2(4), { allow })).toMatchObject([{ rule: "unused-allow", file: `long-page:${PAGE}` }]);
	});
});
