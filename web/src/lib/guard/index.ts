/**
 * The kit guard: one check every product runs in its own tests, so the freeze rule holds the same
 * way everywhere. It fails when the product
 *
 * - keeps a local copy of a component the installed kit ships (`local-copy`: a folder or file
 *   `src/lib/components/ui/<name>` with a kit component's name), or
 * - writes a colour literal in a `.svelte` file outside `src/lib/components/ui/` (`colour`: hex,
 *   `rgb()`/`hsl()`/`oklch()`/`oklab()`/`lab()`/`lch()`, a `color-mix()` of anything but tokens, or a
 *   Tailwind palette class such as `bg-red-500`). Colours are tokens in the product's `app.css`, or
 * - puts a form, a button that starts something or a connection under a list (`action-below-list`,
 *   `page-actions.ts`; README, "Page layout"), or
 * - has a Settings page that is not a short, ordered list of named groups (`settings-page`,
 *   `settings-page.ts`; README, "Settings pages"), or
 * - sets a page's width itself instead of with `PageBody` or `AppShell` (`page-width`, `page-width.ts`;
 *   README, "Page width"), or
 * - shows an approval or a consent card on a page that has the app around it (`decision-page`,
 *   `decision-page.ts`; README, "Approve pages"), or
 * - shows `ApprovalWho` by itself without the level and the touches (`decision-impact`,
 *   `decision-page.ts`; README, "The level and the touches"), or
 * - has a page below a main page that does not show its place with `Breadcrumbs` (`page-trail`,
 *   `page-trail.ts`; README, "Breadcrumbs"), or
 * - has a page with five or more sections and no list of them (`long-page`, `long-page.ts`; README,
 *   "Long pages"), or
 * - lacks a translation, or has English typed into a page it has translated (`i18n`, `i18n.ts`;
 *   README, "Translation"). Only for a product that passes its tables as `i18n`.
 *
 * The list of kit components is read from the installed package, so a new kit release needs no
 * product edit. Exceptions are listed with a reason; one that no longer matches anything is
 * reported too, so it gets removed. Node only (it reads files): call it from a test, never a page;
 * under Vitest, in a file marked `// @vitest-environment node`.
 *
 * ```ts
 * import { checkKitGuard, formatViolations } from '@more-than-code/product-kit-web/guard';
 * const violations = checkKitGuard({ root: new URL('..', import.meta.url), bareRoutes: isBareRoute, topPages: ['/', '/projects'], allow: {
 *   'ui/command': 'not in the kit yet',
 *   'action-below-list:src/routes/members/+page.svelte': 'moves to the header (#12)',
 *   'settings-page:src/routes/settings/+page.svelte': 'groups come with #34',
 *   'page-width:src/lib/components/Landing.svelte': 'the public landing page has its own layout',
 *   'page-trail:src/routes/share/[id]/+page.svelte': 'opened from a link, outside the app',
 *   'long-page:src/routes/projects/[id]/+page.svelte': 'its list of sections comes with #56',
 * } });
 * assert.deepEqual(violations, [], formatViolations(violations));
 * ```
 */
import { existsSync, lstatSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { decisionPages, routePath, type DecisionCard } from "./decision-page.js";
import { findKitTextProblems, findTableProblems, findUntranslated, type GuardI18n } from "./i18n.js";
import { findActionsBelowLists, type ActionBelowList } from "./page-actions.js";
import { longPage } from "./long-page.js";
import { lacksTrail } from "./page-trail.js";
import { pageTree } from "./page-tree.js";
import { findOwnPageWidths } from "./page-width.js";
import { findSettingsPageProblems } from "./settings-page.js";

export { findKitTextProblems, findTableProblems, findUntranslated, type GuardI18n, type TableProblem, type UntranslatedText } from "./i18n.js";
export { findActionsBelowLists, type ActionBelowList } from "./page-actions.js";
export { findOwnPageWidths, type OwnPageWidth } from "./page-width.js";
export { findSettingsPageProblems, type SettingsPageProblem } from "./settings-page.js";

export type GuardRule = "local-copy" | "colour" | "action-below-list" | "settings-page" | "page-width" | "decision-page" | "decision-impact" | "page-trail" | "long-page" | "i18n" | "unused-allow" | "bad-allow";

export type GuardViolation = {
	rule: GuardRule;
	/** Relative to `root`, with `/` separators; for a text a language lacks, the language's id. */
	file: string;
	/** 1-based, for `colour`, `action-below-list`, `settings-page`, `page-width`, `decision-page`, `decision-impact`, `long-page` and typed-in English. */
	line?: number;
	detail: string;
};

export type GuardOptions = {
	/** The folder that holds `src/`: `console/` in a console, the repository root in a web app. */
	root: string | URL;
	/**
	 * Exceptions, each with its reason: `ui/<name>` allows that local copy, a file path relative to
	 * `root` (such as `src/routes/brand/+page.svelte`) allows colour literals in that file,
	 * and `action-below-list:`, `settings-page:`, `page-width:`, `decision-page:`, `decision-impact:`, `page-trail:`, `long-page:` or `i18n:` before a file path allows what that rule reports in that file.
	 */
	allow?: Record<string, string>;
	/**
	 * More primary Settings pages for the `settings-page` rule, relative to `root`, beside every
	 * `src/routes/**\/settings/+page.svelte`: an organization's settings page, for one.
	 */
	settingsPages?: readonly string[];
	/**
	 * Whether the product draws a page alone, with nothing of the app around it: the same function its
	 * layout asks (`AppShell`'s `bare`). It gets the address as the route's folders spell it, without
	 * groups: `/approvals/[id]`. A product with an approval or a consent page must pass it.
	 */
	bareRoutes?: (path: string) => boolean;
	/**
	 * The pages with nothing above them, for the `page-trail` rule: the main navigation's pages, and
	 * those outside the app that are not bare, such as sign-in. Each by its address as the
	 * route's folders spell it, without groups. `/` always is one. Every other page shows
	 * `Breadcrumbs`, but one that `bareRoutes` knows needs none.
	 */
	topPages?: readonly string[];
	/** The product's translations: turns the `i18n` rule on. */
	i18n?: GuardI18n;
	/** The kit's component names; defaults to those of the installed package (`kitComponents()`). */
	components?: readonly string[];
};

const UI_DIR = "src/lib/components/ui";
const SETTINGS_PAGE = /^src\/routes\/(?:.+\/)?settings\/\+page(?:@[^/]*)?\.svelte$/;

/** The component entry points of the installed kit, such as `button` and `data-table`. */
export function kitComponents(): string[] {
	const dir = join(dirname(fileURLToPath(import.meta.url)), "..", "components");
	return readdirSync(dir)
		.filter((name) => statSync(join(dir, name)).isDirectory())
		.sort();
}

const PALETTE =
	"red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone";
const UTILITY = "bg|text|border|ring|fill|stroke|outline|from|to|via|divide|placeholder|caret|accent|decoration|shadow";
const COLOUR = new RegExp(
	[
		// #fff, #ffffff, #ffffff80 (not an id or a Svelte block such as {#each})
		"(?<![\\w&{])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})(?![\\w-])",
		"\\b(?:rgba?|hsla?|hwb|oklch|oklab|lab|lch)\\(",
		`(?<![\\w-])(?:[a-z0-9-]+:)*(?:${UTILITY})-(?:${PALETTE})-\\d{2,3}\\b`,
	].join("|"),
);

/** Blanks comments and link targets, keeping line breaks, so documentation and `href="#top"` pass. */
function code(source: string): string {
	const blank = (s: string) => s.replace(/[^\n]/g, " ");
	return source
		.replace(/<!--[\s\S]*?-->/g, blank)
		.replace(/\/\*[\s\S]*?\*\//g, blank)
		.replace(/(^|[^:'"`\\])\/\/[^\n]*/g, (m, lead: string) => lead + blank(m.slice(lead.length)))
		.replace(/\b(href|id|for|aria-[a-z]+)=("[^"]*"|'[^']*')/g, (m) => blank(m));
}

/** A colour argument that is a token: `var(--x)`, `transparent` or `currentColor`, with an optional share. */
const TOKEN_ARG = /^(?:var\(--[\w-]+\)|transparent|currentcolor)(?:\s+\d+(?:\.\d+)?%)?$|^\d+(?:\.\d+)?%\s+(?:var\(--[\w-]+\)|transparent|currentcolor)$/i;

/** The first `color-mix(...)` on a line that mixes anything but tokens (Tailwind writes `_` for spaces). */
function literalColorMix(text: string): string | null {
	for (const m of text.matchAll(/\bcolor-mix\(/g)) {
		const start = m.index + m[0].length;
		let depth = 1;
		let end = start;
		while (end < text.length && depth > 0) {
			if (text[end] === "(") depth++;
			else if (text[end] === ")") depth--;
			end++;
		}
		const args = text.slice(start, end - 1).replace(/_/g, " ").split(",").slice(1);
		if (depth > 0 || args.length === 0 || !args.every((a) => TOKEN_ARG.test(a.trim()))) return m[0];
	}
	return null;
}

/** Colour literals in one source, with their 1-based line numbers. */
export function findColourLiterals(source: string): { line: number; match: string }[] {
	const found: { line: number; match: string }[] = [];
	code(source)
		.split("\n")
		.forEach((text, i) => {
			const match = COLOUR.exec(text)?.[0] ?? literalColorMix(text);
			if (match) found.push({ line: i + 1, match });
		});
	return found;
}

function svelteFiles(dir: string): string[] {
	const out: string[] = [];
	for (const name of readdirSync(dir)) {
		if (name === "node_modules" || name.startsWith(".")) continue;
		const p = join(dir, name);
		// lstat: a symlinked folder is not followed, so a link cycle cannot loop.
		const st = lstatSync(p);
		if (st.isDirectory()) out.push(...svelteFiles(p));
		else if (st.isFile() && name.endsWith(".svelte")) out.push(p);
	}
	return out;
}

/** Runs a rule that parses the source, naming the file when it cannot. */
function parsed<T>(rule: (source: string) => T[], source: string, file: string): T[] {
	try {
		return rule(source);
	} catch (e) {
		throw new Error(`kit guard: cannot parse ${file}: ${e instanceof Error ? e.message : String(e)}`);
	}
}

/** Runs every rule and returns every violation, sorted by file and line. Throws when `root` has no `src/`. */
export function checkKitGuard(options: GuardOptions): GuardViolation[] {
	const root = typeof options.root === "string" ? options.root : fileURLToPath(options.root);
	const src = join(root, "src");
	if (!existsSync(src) || !statSync(src).isDirectory()) {
		throw new Error(`kit guard: no src/ folder in ${root}`);
	}
	const kit = new Set(options.components ?? kitComponents());
	const allow = options.allow ?? {};
	const used = new Set<string>();
	const out: GuardViolation[] = [];
	const rel = (p: string) => relative(root, p).split(sep).join("/");

	for (const [key, reason] of Object.entries(allow)) {
		if (typeof reason !== "string" || reason.trim() === "") {
			out.push({ rule: "bad-allow", file: key, detail: "an exception needs a reason" });
			used.add(key);
		}
	}

	const ui = join(root, UI_DIR);
	if (existsSync(ui)) {
		for (const entry of readdirSync(ui)) {
			const name = entry.replace(/\.svelte$/, "");
			if (!kit.has(name)) continue;
			const key = `ui/${name}`;
			if (key in allow) {
				used.add(key);
				continue;
			}
			out.push({
				rule: "local-copy",
				file: `${UI_DIR}/${entry}`,
				detail: `the kit ships ${name}: import @more-than-code/product-kit-web/${name} and delete the local copy`,
			});
		}
	}

	const files = svelteFiles(src);
	if (files.length === 0) throw new Error(`kit guard: no .svelte files under ${src}`);
	const settingsPages = new Set(options.settingsPages ?? []);
	for (const page of settingsPages) {
		if (!existsSync(join(root, page))) throw new Error(`kit guard: no ${page}, listed in settingsPages`);
	}
	const routes = new Set(files.map((path) => routePath(rel(path))));
	for (const page of options.topPages ?? []) {
		if (!routes.has(page)) throw new Error(`kit guard: no page at ${page}, listed in topPages`);
	}
	const topPages = new Set(["/", ...(options.topPages ?? [])]);
	const { base, locales, kit: kitText, folders = [], words, values } = options.i18n ?? {};
	if (base && locales) {
		for (const { locale, detail } of findTableProblems(base, locales, values)) out.push({ rule: "i18n", file: locale, detail });
		if (kitText) {
			for (const { locale, detail } of findKitTextProblems(Object.keys(locales), kitText)) out.push({ rule: "i18n", file: locale, detail });
		}
	}
	for (const folder of folders) {
		if (!existsSync(join(root, folder))) throw new Error(`kit guard: no ${folder}, listed in i18n.folders`);
	}
	const translated = (file: string) => folders.some((folder) => file === folder || file.startsWith(`${folder.replace(/\/$/, "")}/`));
	const decision = decisionPages(root);
	const tree = pageTree(root);
	for (const path of files) {
		const file = rel(path);
		if (file.startsWith(`${UI_DIR}/`)) continue;
		const source = readFileSync(path, "utf8");
		const report = (key: string, hits: GuardViolation[]) => {
			if (hits.length === 0) return;
			if (key in allow) used.add(key);
			else out.push(...hits);
		};
		report(
			file,
			findColourLiterals(source).map((hit) => ({
				rule: "colour",
				file,
				line: hit.line,
				detail: `colour literal ${hit.match}: use a token from app.css`,
			})),
		);
		report(
			`action-below-list:${file}`,
			parsed<ActionBelowList>(findActionsBelowLists, source, file).map((hit) => ({
				rule: "action-below-list",
				file,
				line: hit.line,
				detail: `${hit.match} is under the list on line ${hit.listLine}: move it above, into the header's actions or a FormDialog there`,
			})),
		);
		report(
			`page-width:${file}`,
			parsed(findOwnPageWidths, source, file).map((hit) => ({
				rule: "page-width",
				file,
				line: hit.line,
				detail: `${hit.match} is a page width of its own: use PageBody, or AppShell's wide or full`,
			})),
		);
		const route = routePath(file);
		const card = route === null || options.bareRoutes?.(route) ? null : decision.card(path);
		const shown = (hit: DecisionCard) => `shows ${hit.card}${hit.via ? ` (in ${rel(hit.via)})` : ""}`;
		if (card) {
			report(`decision-page:${file}`, [
				{
					rule: "decision-page",
					file,
					line: card.line,
					detail: `${shown(card)} with the app around it: ${route} must be a bare route, which the layout draws alone and bareRoutes knows`,
				},
			]);
		}
		const who = route === null ? null : decision.bareWho(path);
		if (who) {
			report(`decision-impact:${file}`, [
				{
					rule: "decision-impact",
					file,
					line: who.line,
					detail: `${shown(who)} without ${who.missing.join(" and ")}: a decision page says how serious it is and what it touches`,
				},
			]);
		}
		if (route !== null && !topPages.has(route) && !options.bareRoutes?.(route) && lacksTrail(tree, root, path)) {
			report(`page-trail:${file}`, [
				{ rule: "page-trail", file, detail: `${route} does not show its place: put Breadcrumbs above its title, or list it in topPages if nothing is above it` },
			]);
		}
		const settings = SETTINGS_PAGE.test(file) || settingsPages.has(file);
		const long = route === null || settings ? null : longPage(tree, path);
		if (long) {
			report(`long-page:${file}`, [{ rule: "long-page", file, line: long.line, detail: `${long.sections} sections and no list of them: put SectionNav around them` }]);
		}
		if (settings) {
			report(
				`settings-page:${file}`,
				parsed(findSettingsPageProblems, source, file).map((hit) => ({ rule: "settings-page", file, ...hit })),
			);
		}
		if (translated(file)) {
			report(
				`i18n:${file}`,
				parsed((s) => findUntranslated(s, words), source, file).map((hit) => ({
					rule: "i18n",
					file,
					line: hit.line,
					detail: `"${hit.match}" is typed in: give it a key and show it with t()`,
				})),
			);
		}
	}

	for (const key of Object.keys(allow)) {
		if (!used.has(key)) out.push({ rule: "unused-allow", file: key, detail: "this exception matches nothing: remove it" });
	}
	return out.sort((a, b) => a.file.localeCompare(b.file) || (a.line ?? 0) - (b.line ?? 0));
}

/** One line per violation, for a test's failure message. */
export function formatViolations(violations: readonly GuardViolation[]): string {
	return violations
		.map((v) => `${v.file}${v.line ? `:${v.line}` : ""} ${v.rule}: ${v.detail}`)
		.join("\n");
}
