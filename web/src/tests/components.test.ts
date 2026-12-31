import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { createRawSnippet, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { cn } from "../lib/index.js";
import { Button, buttonVariants } from "../lib/components/button/index.js";
import { Input } from "../lib/components/input/index.js";
import { Badge, badgeToneClass, badgeVariants } from "../lib/components/badge/index.js";

const text = (s: string) => createRawSnippet(() => ({ render: () => `<span>${s}</span>` }));

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

describe("cn", () => {
	it("joins classes and lets the later Tailwind class win", () => {
		expect(cn("px-2 py-1", false && "hidden", "px-4")).toBe("py-1 px-4");
	});
});

describe("Button", () => {
	it("renders a button with the variant's classes", () => {
		app = mount(Button, { target: document.body, props: { variant: "destructive", children: text("Delete") } });
		const button = document.querySelector("button")!;
		expect(button.dataset.slot).toBe("button");
		expect(button.className).toContain("dark:bg-destructive/20");
		expect(button.className).toContain("dark:hover:bg-destructive/30");
		expect(button.textContent).toBe("Delete");
	});

	it("gives the destructive label a colour that passes 4.5:1 on its tint", () => {
		const classes = buttonVariants({ variant: "destructive" }).split(" ");
		expect(classes).toContain(
			"text-[color:var(--destructive-tint-foreground,color-mix(in_oklch,var(--destructive),var(--foreground)_30%))]",
		);
		expect(classes).not.toContain("text-destructive");
	});

	it("gives the destructive and error-fill badges and a focused destructive menu item the same tint label", () => {
		const tint =
			"text-[color:var(--destructive-tint-foreground,color-mix(in_oklch,var(--destructive),var(--foreground)_30%))]";
		expect(badgeVariants({ variant: "destructive" }).split(" ")).toContain(tint);
		expect(badgeToneClass.error.fill.split(" ")).toContain(tint);
		expect(badgeToneClass.error.outline.split(" ")).toContain("text-destructive");
		const item = readFileSync(join(process.cwd(), "src/lib/components/dropdown-menu/dropdown-menu-item.svelte"), "utf8");
		expect(item).toContain(`data-[variant=destructive]:focus:${tint}`);
		expect(item).not.toContain("data-[variant=destructive]:focus:text-destructive");
	});

	it("renders a link when given href", () => {
		app = mount(Button, { target: document.body, props: { href: "/x", children: text("Go") } });
		expect(document.querySelector("a")?.getAttribute("href")).toBe("/x");
	});

	it("uses only shadcn token colours, never literal ones", () => {
		const classes = buttonVariants({ variant: "default" });
		expect(classes).toContain("bg-primary");
		expect(classes).not.toMatch(/#[0-9a-f]{3,8}\b|rgb\(|oklch\(/i);
	});
});

describe("Input", () => {
	it("accepts files = null for a file input", () => {
		app = mount(Input, { target: document.body, props: { type: "file", files: null } });
		expect(document.querySelector("input")?.type).toBe("file");
	});
});

describe("Badge", () => {
	it("renders its children", () => {
		app = mount(Badge, { target: document.body, props: { children: text("new") } });
		expect(document.body.textContent).toContain("new");
	});
});

describe("package layout", () => {
	const dir = join(process.cwd(), "src/lib/components");
	const names = readdirSync(dir);

	it("ships the agreed primitives", () => {
		expect(names.sort()).toEqual(
			[
				"account-deletion",
				"account-menu",
				"activity-list",
				"agent-progress",
				"alert",
				"app-footer",
				"approval",
				"app-shell",
				"alert-dialog",
				"badge",
				"bar-list",
				"bottom-sheet",
				"breadcrumb",
				"button",
				"card",
				"chat",
				"checkbox",
				"clamp-text",
				"collapsible",
				"command",
				"copy-button",
				"empty",
				"notice",
				"page-body",
				"page-header",
				"handle-field",
				"move-project",
				"org-switch",
				"verified-badge",
				"pager",
				"record-header",
				"row-action",
				"row-menu",
				"server-settings",
				"settings",
				"sheet-resize",
				"secret-once",
				"state",
				"comments",
				"confirm",
				"consent",
				"connection",
				"markdown",
				"meter",
				"dialog",
				"dictation",
				"input-group",
				"radio-group",
				"refresh-button",
				"release-notes",
				"report-card",
				"report-panel",
				"text-diff",
				"textarea",
				"data-table",
				"dropdown-menu",
				"filter-bar",
				"form-dialog",
				"help-page",
				"host-card",
				"help-tip",
				"human-check",
				"i18n",
				"input",
				"label",
				"limits-card",
				"live",
				"live-output",
				"live-supabase",
				"native-select",
				"notifications-bell",
				"popover",
				"profile",
				"project-people",
				"section-nav",
				"select",
				"separator",
				"sheet",
				"sidebar",
				"sign-in",
				"sign-in-methods",
				"skeleton",
				"sonner",
				"star-toggle",
				"stat",
				"switch",
				"table",
				"terminal",
				"theme",
				"tabs",
				"tip-card",
				"toggle",
				"toggle-group",
				"tooltip",
				"url-filters",
				"users",
				"version-history",
			].sort()
		);
	});

	it("has an index.ts for every primitive and no $lib import (it would not resolve in a product)", () => {
		for (const name of names) {
			const files = readdirSync(join(dir, name));
			expect(files).toContain("index.ts");
			for (const f of files) {
				const src = readFileSync(join(dir, name, f), "utf8");
				expect(src, `${name}/${f}`).not.toContain("$lib");
			}
		}
	});

	it("lets no exported component import a type of its own name (its built types would then name that type, not the component)", () => {
		const clashes: string[] = [];
		let exported = 0;
		for (const name of names) {
			const index = readFileSync(join(dir, name, "index.ts"), "utf8");
			for (const [, file] of index.matchAll(/from "\.\/([\w-]+)\.svelte"/g)) {
				exported++;
				const own = file.replace(/(?:^|-)(\w)/g, (_, first: string) => first.toUpperCase());
				const imports = readFileSync(join(dir, name, `${file}.svelte`), "utf8").matchAll(/import (type )?\{([^}]*)\}/g);
				for (const [, all, list] of imports)
					for (const part of list.split(",").map((item) => item.trim()))
						if ((all || part.startsWith("type ")) && part.split(/\s+/).at(-1) === own) clashes.push(`${name}/${file}.svelte`);
			}
		}
		expect(exported).toBeGreaterThan(100);
		expect(clashes).toEqual([]);
	});

	it("has no colour literal in any component", () => {
		for (const name of names) {
			for (const f of readdirSync(join(dir, name))) {
				if (`${name}/${f}` === "sign-in/google-button.svelte") continue; // Google fixes its button's colours.
				const src = readFileSync(join(dir, name, f), "utf8");
				// `oklch(from_currentColor …)` is worked out from a token, not written.
				expect(src, `${name}/${f}`).not.toMatch(/#[0-9a-f]{6}\b|rgb\(|oklch\((?!from_currentColor_)|hsl\(/i);
			}
		}
	});
});
