// @vitest-environment node
// The guard's decision-page rule: a page with an approval or a consent card stands alone.
// And decision-impact: a page with a form of its own shows the level and the touches.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, type GuardOptions } from "../lib/guard/index.js";
import { routePath } from "../lib/guard/decision-page.js";

const KIT = "@more-than-code/product-kit-web";
const approval = `<script lang="ts">\n\timport { ApprovalCard } from "${KIT}/approval";\n</script>\n<ApprovalCard />`;
const uses = (spec: string) => `<script lang="ts">\n\timport Card from "${spec}";\n</script>\n<Card />`;

const run = (files: Record<string, string>, options: Omit<GuardOptions, "root"> = {}) => {
	const root = mkdtempSync(join(tmpdir(), "kit-guard-"));
	try {
		for (const [path, text] of Object.entries(files)) {
			mkdirSync(dirname(join(root, path)), { recursive: true });
			writeFileSync(join(root, path), text);
		}
		// Every page is a top page here: breadcrumbs have a test file of their own.
		return checkKitGuard({ root, topPages: Object.keys(files).flatMap((file) => routePath(file) ?? []), ...options });
	} finally {
		rmSync(root, { recursive: true, force: true });
	}
};

describe("routePath", () => {
	it.each([
		["src/routes/+page.svelte", "/"],
		["src/routes/approvals/[id]/+page.svelte", "/approvals/[id]"],
		["src/routes/(app)/catalog/(x)/[id]/+page@.svelte", "/catalog/[id]"],
		["src/routes/approvals/+layout.svelte", null],
		["src/lib/components/Page.svelte", null],
	])("%s", (file, path) => expect(routePath(file)).toBe(path));
});

describe("checkKitGuard: decision-page", () => {
	const page = "src/routes/approvals/[id]/+page.svelte";

	it("is on by default", () => {
		expect(run({ [page]: approval })).toEqual([
			{
				rule: "decision-page",
				file: page,
				line: 2,
				detail: "shows ApprovalCard with the app around it: /approvals/[id] must be a bare route, which the layout draws alone and bareRoutes knows",
			},
		]);
	});

	it("asks the product's function with the route's address", () => {
		const asked: string[] = [];
		const bareRoutes = (path: string) => (asked.push(path), /^\/approvals\/[^/]+$/.test(path));
		expect(run({ [page]: approval, "src/routes/(app)/list/+page.svelte": approval }, { bareRoutes })).toMatchObject([
			{ rule: "decision-page", file: "src/routes/(app)/list/+page.svelte" },
		]);
		expect(asked.sort()).toEqual(["/approvals/[id]", "/list"]);
	});

	it.each([
		["ConsentCard", `<script>import { ConsentCard } from "${KIT}/consent";</script><ConsentCard />`],
		["ApprovalWho", `<script>import { ApprovalWho as Lines, ApprovalLevel, ApprovalTouches } from "${KIT}/approval";</script><Lines />`],
		["ConsentCard", `<script>import * as Consent from "${KIT}/consent";</script><Consent.ConsentCard />`],
		["SaveCard", `<script>import { SaveCard } from "${KIT}/approval";</script><SaveCard />`],
		["ApprovalCard", `<script module>import { ApprovalCard } from "${KIT}/approval";</script><ApprovalCard />`],
	])("sees %s however it is imported", (card, source) => {
		expect(run({ [page]: source })).toMatchObject([{ rule: "decision-page", detail: expect.stringContaining(`shows ${card} with`) }]);
	});

	it("follows the page's components, through $lib and relative paths, past a cycle", () => {
		const found = run({
			"src/routes/setup/+page.svelte": uses("$lib/components/Outer.svelte"),
			"src/lib/components/Outer.svelte": `<script lang="ts">\n\timport Outer from "./Outer.svelte";\n\timport Inner from "../Inner.svelte";\n</script>`,
			"src/lib/Inner.svelte": approval,
		});
		expect(found).toMatchObject([{ rule: "decision-page", file: "src/routes/setup/+page.svelte", line: 2, detail: expect.stringContaining("(in src/lib/Inner.svelte)") }]);
	});

	it.each([
		["other pieces of the entries", `<script lang="ts">import { ApprovalSwitches, ApprovalFields } from "${KIT}/approval"; import { ConsentUnavailable } from "${KIT}/consent";</script>`],
		["a type", `<script lang="ts">import type { ApprovalCard } from "${KIT}/approval";</script>`],
		["a type beside a value", `<script lang="ts">import { type ApprovalCard, ApprovalFields } from "${KIT}/approval";</script>`],
		["a namespace without the card", `<script>import * as Consent from "${KIT}/consent";</script><Consent.ConsentUnavailable />`],
		["a component of a package, or one that is not there", `<script>import A from "pkg/A.svelte"; import B from "./B.svelte";</script>`],
		["no script", "<p>Hello</p>"],
	])("leaves alone %s", (_, source) => {
		expect(run({ "src/routes/+page.svelte": source })).toEqual([]);
	});

	it("leaves alone a component no page shows", () => {
		expect(run({ "src/routes/+page.svelte": "<p>Hi</p>", "src/lib/Card.svelte": approval })).toEqual([]);
	});

	it("takes an exception with a reason, and reports one that matches nothing", () => {
		const key = `decision-page:${page}`;
		expect(run({ [page]: approval }, { allow: { [key]: "moves in #12" } })).toEqual([]);
		expect(run({ [page]: approval }, { allow: { [key]: "moves in #12" }, bareRoutes: () => true })).toMatchObject([{ rule: "unused-allow", file: key }]);
	});
});

describe("checkKitGuard: decision-impact", () => {
	const page = "src/routes/setup/[id]/+page.svelte";
	const parts = (...names: string[]) => `<script lang="ts">\n\timport { ${names.join(", ")} } from "${KIT}/approval";\n</script>`;
	const check = (files: Record<string, string>, allow?: Record<string, string>) => run(files, { bareRoutes: () => true, allow });

	it.each([
		["both", ["ApprovalWho"], "ApprovalLevel and ApprovalTouches"],
		["the touches", ["ApprovalWho", "ApprovalLevel"], "ApprovalTouches"],
		["the level", ["ApprovalTouches", "ApprovalWho"], "ApprovalLevel"],
	])("is on by default, and names what is missing: %s", (_, names, missing) => {
		expect(check({ [page]: parts(...names) })).toEqual([
			{
				rule: "decision-impact",
				file: page,
				line: 2,
				detail: `shows ApprovalWho without ${missing}: a decision page says how serious it is and what it touches`,
			},
		]);
	});

	it.each([
		["all three", parts("ApprovalWho", "ApprovalLevel", "ApprovalTouches")],
		["a card, which draws them", parts("ApprovalCard")],
		["the three through a namespace", `<script>import * as A from "${KIT}/approval";</script><A.ApprovalWho /><A.ApprovalLevel /><A.ApprovalTouches />`],
		["the level without the lines", parts("ApprovalLevel")],
	])("passes %s", (_, source) => expect(check({ [page]: source })).toEqual([]));

	it("does not take the level or the touches for a decision card", () => {
		expect(run({ [page]: parts("ApprovalLevel", "ApprovalTouches") })).toEqual([]); // no bareRoutes: decision-page would report one
	});

	it("reports a namespace that draws only the lines", () => {
		const source = `<script>import * as A from "${KIT}/approval";</script><A.ApprovalLevel /><A.ApprovalWho />`;
		expect(check({ [page]: source })).toMatchObject([{ rule: "decision-impact", detail: expect.stringContaining("without ApprovalTouches:") }]);
	});

	it("reports a page whose card does not cover the lines beside it", () => {
		expect(check({ [page]: parts("ApprovalCard", "ApprovalWho") })).toMatchObject([{ rule: "decision-impact" }]);
	});

	it("follows the page's components: each part may come from another", () => {
		const files = { [page]: uses("$lib/Who.svelte"), "src/lib/Who.svelte": parts("ApprovalWho") };
		expect(check(files)).toMatchObject([{ rule: "decision-impact", file: page, line: 2, detail: expect.stringContaining("(in src/lib/Who.svelte)") }]);
		const both = `<script lang="ts">\n\timport Who from "$lib/Who.svelte";\n\timport Impact from "$lib/Impact.svelte";\n</script>`;
		expect(check({ ...files, [page]: both, "src/lib/Impact.svelte": parts("ApprovalLevel", "ApprovalTouches") })).toEqual([]);
	});

	it("holds beside decision-page, each with an exception of its own", () => {
		expect(run({ [page]: parts("ApprovalWho") }).map((v) => v.rule).sort()).toEqual(["decision-impact", "decision-page"]);
		const allow = { [`decision-impact:${page}`]: "comes with #12" };
		expect(check({ [page]: parts("ApprovalWho") }, allow)).toEqual([]);
		expect(run({ [page]: parts("ApprovalWho") }, { allow })).toMatchObject([{ rule: "decision-page" }]);
		expect(check({ [page]: parts("ApprovalCard") }, allow)).toMatchObject([{ rule: "unused-allow", file: `decision-impact:${page}` }]);
	});
});
