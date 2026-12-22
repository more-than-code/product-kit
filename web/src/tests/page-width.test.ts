// @vitest-environment node
// The guard's page-width rule (DD 14ox): the kit sets how wide a page is.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, findOwnPageWidths } from "../lib/guard/index.js";

const matches = (source: string) => findOwnPageWidths(source).map((h) => h.match);

describe("findOwnPageWidths: reported", () => {
	it.each([
		['<div class="mx-auto max-w-lg px-4">x</div>', "<div> with max-w-lg"],
		['<main class="max-w-md mx-auto">x</main>', "<main> with max-w-md"],
		['<div class="w-full max-w-[40rem] mx-auto">x</div>', "<div> with max-w-[40rem]"],
		['<div class="mx-auto max-w-[1600px]">x</div>', "<div> with max-w-[1600px]"],
		['<div class="mx-auto max-w-160">x</div>', "<div> with max-w-160"],
		['<div class="mx-auto max-w-prose">x</div>', "<div> with max-w-prose"],
		['<div class="m-auto md:max-w-2xl">x</div>', "<div> with md:max-w-2xl"],
		["<div class=\"mx-auto w-full {wide ? 'max-w-6xl' : 'max-w-3xl'} px-4\">x</div>", "<div> with max-w-6xl"],
		["<div class={['max-w-lg mx-auto', editing && 'pb-28']}>x</div>", "<div> with max-w-lg"],
		["<div class={cn('mx-auto max-w-lg', className)}>x</div>", "<div> with max-w-lg"],
		["<div class={{ 'mx-auto max-w-lg': true }}>x</div>", "<div> with max-w-lg"],
		["<div class={`mx-auto max-w-lg ${extra}`}>x</div>", "<div> with max-w-lg"],
		['<div class="mx-auto !max-w-lg">x</div>', "<div> with !max-w-lg"],
		['<div class="mx-auto! md:max-w-lg!">x</div>', "<div> with md:max-w-lg!"],
		['<Page>{#if a}<section class="mx-auto max-w-xl">x</section>{/if}</Page>', "<section> with max-w-xl"],
		['<AppShell width="5xl">x</AppShell>', '<AppShell> with width="5xl"'],
		["<AppShell width={'5xl'}>x</AppShell>", '<AppShell> with width="5xl"'],
	])("%s", (source, match) => {
		expect(matches(source)).toEqual([match]);
	});

	it("names the outer column once, each column beside it, and the line", () => {
		const source = '<div class="mx-auto max-w-6xl">\n<main class="mx-auto max-w-xl">x</main>\n</div>\n<div class="mx-auto max-w-lg">y</div>';
		expect(findOwnPageWidths(source).map((h) => h.line)).toEqual([1, 4]);
	});

	it("a column in a snippet of the frame", () => {
		expect(matches('<AppShell width="full">{#snippet footer()}<div class="mx-auto max-w-5xl">x</div>{/snippet}</AppShell>')).toHaveLength(1);
	});
});

describe("findOwnPageWidths: left alone", () => {
	it.each([
		'<PageBody><div class="mx-auto max-w-xl">a drill between its panels</div></PageBody>',
		'<PageBody width="wide" class="py-3">x</PageBody>',
		'<div class="mx-auto max-w-sm">a sign-in card</div>',
		'<div class="mx-auto max-w-80">x</div>',
		'<div class="mx-auto max-w-[24rem]">x</div>',
		'<div class="mx-auto max-w-full">x</div>',
		'<div class="mx-auto max-w-[85%]">x</div>',
		'<form class="max-w-xl">fields kept short, not centred</form>',
		'<p class="mx-auto max-w-prose">x</p>',
		'<img class="mx-auto max-w-xl" src="/a.png" alt="" />',
		'<Dialog.Content class="mx-auto sm:max-w-xl"><div class="mx-auto max-w-lg">x</div></Dialog.Content>',
		'<AppShell width="wide">x</AppShell>',
		'<AppShell width="full">x</AppShell>',
		'<AppShell {width}>x</AppShell>',
		'<!-- <div class="mx-auto max-w-lg"></div> -->',
	])("%s", (source) => {
		expect(matches(source)).toEqual([]);
	});
});

describe("checkKitGuard: page-width", () => {
	const run = (files: Record<string, string>, allow?: Record<string, string>) => {
		const root = mkdtempSync(join(tmpdir(), "kit-guard-"));
		try {
			for (const [path, text] of Object.entries(files)) {
				mkdirSync(dirname(join(root, path)), { recursive: true });
				writeFileSync(join(root, path), text);
			}
			return checkKitGuard({ root, allow });
		} finally {
			rmSync(root, { recursive: true, force: true });
		}
	};
	const own = '<div class="mx-auto max-w-lg">x</div>';

	it("is on by default, for pages and components", () => {
		expect(run({ "src/routes/+page.svelte": `\n${own}`, "src/lib/components/Shell.svelte": own })).toMatchObject([
			{ rule: "page-width", file: "src/lib/components/Shell.svelte", line: 1 },
			{ rule: "page-width", file: "src/routes/+page.svelte", line: 2 },
		]);
	});

	it("takes an exception with a reason, and reports one that matches nothing", () => {
		const key = "page-width:src/routes/+page.svelte";
		expect(run({ "src/routes/+page.svelte": own }, { [key]: "the landing page" })).toEqual([]);
		expect(run({ "src/routes/+page.svelte": "<PageBody>x</PageBody>" }, { [key]: "the landing page" })).toMatchObject([{ rule: "unused-allow", file: key }]);
	});
});
