// @vitest-environment node
// The kit guard: one check for local copies of kit components and colour literals.
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterEach, describe, expect, it } from "vitest";
import { checkKitGuard, findColourLiterals, formatViolations, kitComponents } from "../lib/guard/index.js";

let roots: string[] = [];
afterEach(() => {
	for (const r of roots) rmSync(r, { recursive: true, force: true });
	roots = [];
});

/** A product checkout: `files` maps a path under the root to its contents. */
function product(files: Record<string, string>): string {
	const root = mkdtempSync(join(tmpdir(), "kit-guard-"));
	roots.push(root);
	for (const [path, text] of Object.entries(files)) {
		mkdirSync(dirname(join(root, path)), { recursive: true });
		writeFileSync(join(root, path), text);
	}
	return root;
}

const page = '<script lang="ts">let n = $state(0);</script>\n<p class="text-muted-foreground">Hi</p>\n';

describe("kitComponents", () => {
	it("lists the kit's own component folders", () => {
		const names = kitComponents();
		expect(names).toContain("button");
		expect(names).toContain("data-table");
		expect(names).toContain("dialog");
		expect(names).not.toContain("guard");
		expect(names).toEqual([...names].sort());
	});
});

describe("findColourLiterals", () => {
	it("flags hex, colour functions and palette classes", () => {
		const src = [
			'<div style="color: #fff"></div>',
			'<rect fill="#a1b2c3d4" />',
			'<p class="bg-[rgb(0,0,0)]">',
			"<i style:color={'oklch(0.5 0.1 200)'}></i>",
			'<b class="hover:bg-red-500"></b>',
			'<b class="text-slate-50"></b>',
			"<style>.x { background: hsl(0 0% 0%); }</style>",
			'<i class="bg-[color-mix(in_oklch,var(--a),white)]"></i>',
			"<style>.y { color: color-mix(in oklch, var(--a) 40%, black); }</style>",
		].join("\n");
		expect(findColourLiterals(src).map((h) => h.line)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9]);
	});

	it("passes tokens, Svelte blocks, links, ids, entities and comments", () => {
		const src = [
			"{#each items as item}{/each}",
			"{#if ok}{/if}",
			'<a href="#add">Add</a>',
			'<section id="face"></section>',
			"<p>&#123; &#x27;</p>",
			"<!-- not #fff, rgb(0 0 0) or bg-red-500 -->",
			"// bg-red-500 in a script comment",
			"/* #abc */",
			'<p class="bg-primary text-destructive border-border ring-ring/50"></p>',
			'<a href="https://example.com/#beef">x</a>',
			'<p class="redirect-gray-100x">no</p>',
			'<i class="hover:bg-[color-mix(in_oklch,var(--secondary),var(--foreground)_5%)]"></i>',
			"<style>.y { color: color-mix(in srgb, 30% var(--a), transparent); }</style>",
		].join("\n");
		expect(findColourLiterals(src)).toEqual([]);
	});

	it("keeps line numbers after a multi-line comment", () => {
		expect(findColourLiterals("<!--\nnote\n-->\n<i class=\"text-blue-600\"></i>")).toEqual([
			{ line: 4, match: "text-blue-600" },
		]);
	});
});

describe("checkKitGuard", () => {
	const components = ["button", "dialog", "data-table"];

	it("passes a clean product", () => {
		const root = product({ "src/routes/+page.svelte": page, "src/lib/components/ui/command/command.svelte": page });
		expect(checkKitGuard({ root, components })).toEqual([]);
	});

	it("flags local copies of kit components, as folders or files", () => {
		const root = product({
			"src/routes/+page.svelte": page,
			"src/lib/components/ui/dialog/index.ts": "export {};",
			"src/lib/components/ui/button.svelte": page,
			"src/lib/components/ui/breadcrumb/index.ts": "export {};",
		});
		const v = checkKitGuard({ root, components });
		expect(v.map((x) => [x.rule, x.file])).toEqual([
			["local-copy", "src/lib/components/ui/button.svelte"],
			["local-copy", "src/lib/components/ui/dialog"],
		]);
		expect(v[1].detail).toContain("@more-than-code/product-kit-web/dialog");
	});

	it("flags colour literals outside ui/ only, with file and line", () => {
		const root = product({
			"src/routes/+page.svelte": page + '<p class="text-red-600">x</p>\n',
			"src/lib/components/Badge.svelte": '<span style="color: #f00"></span>',
			"src/lib/components/ui/command/command.svelte": '<div class="bg-zinc-900"></div>',
		});
		const v = checkKitGuard({ root, components });
		expect(v.map((x) => `${x.file}:${x.line}`)).toEqual(["src/lib/components/Badge.svelte:1", "src/routes/+page.svelte:3"]);
		expect(formatViolations(v)).toContain("src/routes/+page.svelte:3 colour: colour literal text-red-600");
	});

	it("takes the root as a URL, as a test file gives it", () => {
		const root = product({ "src/app.svelte": '<i class="fill-[#000]"></i>' });
		expect(checkKitGuard({ root: pathToFileURL(root + "/"), components })).toHaveLength(1);
	});

	it("allows listed exceptions and reports stale or unexplained ones", () => {
		const root = product({
			"src/lib/Brand.svelte": '<svg fill="#0f0"></svg>',
			"src/lib/components/ui/dialog/index.ts": "export {};",
		});
		expect(
			checkKitGuard({
				root,
				components,
				allow: { "ui/dialog": "moves with web/v0.10.0", "src/lib/Brand.svelte": "the logo's own colours" },
			}),
		).toEqual([]);
		const v = checkKitGuard({
			root,
			components,
			allow: { "ui/dialog": " ", "src/lib/Brand.svelte": "logo", "ui/sheet": "gone" },
		});
		expect(v.map((x) => [x.rule, x.file])).toEqual([
			["bad-allow", "ui/dialog"],
			["unused-allow", "ui/sheet"],
		]);
	});

	it("refuses a root with no src/ or no Svelte files, so a wrong path never passes", () => {
		expect(() => checkKitGuard({ root: product({ "README.md": "" }), components })).toThrow(/no src\//);
		expect(() => checkKitGuard({ root: product({ "src/app.ts": "" }), components })).toThrow(/no .svelte files/);
	});

	it("skips node_modules and dot folders", () => {
		const root = product({
			"src/routes/+page.svelte": page,
			"src/node_modules/x/x.svelte": '<i class="bg-red-500"></i>',
			"src/.svelte-kit/x.svelte": '<i class="bg-red-500"></i>',
		});
		expect(checkKitGuard({ root, components })).toEqual([]);
	});

	it("does not follow symlinked folders, so a link cycle cannot loop", () => {
		const root = product({ "src/routes/+page.svelte": page });
		symlinkSync(join(root, "src"), join(root, "src/routes/loop"), "dir");
		expect(checkKitGuard({ root, components })).toEqual([]);
	});

	it("passes the kit itself: its components use tokens only", () => {
		const root = new URL("../../", import.meta.url);
		const allow = {
			"src/lib/components/sign-in/google-button.svelte": "Google's branding rules fix its button's colours",
			"action-below-list:src/lib/components/report-panel/report-list.svelte":
				"Show older brings more of the list; its words are the product's, so the check can't read them",
			"action-below-list:src/lib/components/notice/notice-list.svelte":
				"Show details opens the lines under its own summary; it does nothing to the items above it",
			"action-below-list:src/lib/components/comments/comment-panel.svelte":
				"Show closed comments opens the closed ones under it; it does nothing to the threads above it",
			"action-below-list:src/lib/components/comments/comment-thread.svelte":
				"Answer opens the answer box under its thread, which the rule allows; the thread's Close is in its header",
			"action-below-list:src/lib/components/server-settings/server-settings.svelte":
				"A form's Save and Discard; the list above them is what they save, in the same bar",
			"action-below-list:src/lib/components/approval/save-card.svelte":
				"The form's Save; the list above it is what it saves, and on a phone the button stays in view",
		};
		expect(formatViolations(checkKitGuard({ root, allow }))).toBe("");
	});
});
