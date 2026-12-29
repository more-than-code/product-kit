// @vitest-environment node
// The guard's settings-page rule: a Settings page is a short, ordered list of named groups.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, findSettingsPageProblems } from "../lib/guard/index.js";
import { routePath } from "../lib/guard/decision-page.js";

const row = '<SettingsRow title="Email" href="/settings/email" />';
const group = (kind: string, ...body: string[]) => `<SettingsGroup title="G" kind="${kind}">${body.join("") || row}</SettingsGroup>`;
const inRow = (control: string) => group("product", `<SettingsRow title="Voice">{#snippet control(p)}${control}{/snippet}</SettingsRow>`);
const details = (source: string) => findSettingsPageProblems(source).map((p) => p.detail);

const page = `<script lang="ts">
	let { data }: { data: { user: string | null } } = $props();
</script>
<svelte:head><title>Settings</title></svelte:head>
<PageHeader title="Settings" />
<!-- groups -->
<div class="flex flex-col gap-6">
	{#if error}<Notice tone="error" text={error} />{/if}
	<NoticeList items={problems} />
	{#if data.user}
		<SettingsGroup title="Account" kind="account">
			<SettingsRow title={data.user}>{#snippet control()}<Button onclick={signOut}>Sign out</Button>{/snippet}</SettingsRow>
			${row}
		</SettingsGroup>
		<SettingsGroup title="Plan and usage" kind="plan">${row}</SettingsGroup>
	{:else}
		<SettingsGroup title="Account" kind="account">${row}</SettingsGroup>
	{/if}
	<SettingsGroup title="Learning" kind="product">
		<SettingsRow title="Voice">{#snippet control(p)}<Switch {...p} bind:checked={voice} />{/snippet}</SettingsRow>
	</SettingsGroup>
	<SettingsGroup title="Study" kind="product">${row}</SettingsGroup>
	<SettingsGroup title="About" kind="about">${row}</SettingsGroup>
</div>
<Confirm bind:open title="Sign out?" onconfirm={signOut}>{#snippet details()}<form><Input /></form>{/snippet}</Confirm>`;

describe("findSettingsPageProblems: left alone", () => {
	it.each([
		["a page of groups and rows", page],
		["a page in its own shell", `<PageShell title="Settings">${group("account")}</PageShell>`],
		["a shell with snippets", `<PageShell>{#snippet actions()}<Button>Help</Button>{/snippet}{#snippet children()}${group("account")}{/snippet}</PageShell>`],
		["the namespace names", `<Settings.Group title="A" kind="account"><Settings.Row title="Email" /></Settings.Group>`],
		["a page that draws nothing", "<script>goto('/account');</script>"],
		["a select's choices", inRow("<select>{#each xs as x}<option>{x}</option>{/each}</select>")],
		["a toggle group's choices", inRow("<ToggleGroup.Root>{#each xs as x}<ToggleGroup.Item value={x}>{x}</ToggleGroup.Item>{/each}</ToggleGroup.Root>")],
		["a form with nothing to fill in", inRow('<form method="POST"><input type="hidden" name="id" /><Button type="submit">Sign out</Button></form>')],
		["a line for screen readers", `<p class="sr-only" aria-live="polite">{said}</p>${group("account")}`],
		["states while loading", `{#if !data}<LoadingState />{:else}${group("account")}{/if}`],
		["exactly 7 groups and 6 rows", ["account", "plan", "product", "product", "product", "appearance", "about"].map((k) => group(k, row.repeat(6))).join("")],
		["7 groups counting one branch", `{#if a}${group("account").repeat(4)}{:else}${group("account").repeat(3)}{/if}${group("about").repeat(3)}`],
	])("%s", (_, source) => {
		expect(findSettingsPageProblems(source)).toEqual([]);
	});
});

describe("findSettingsPageProblems: reported", () => {
	it("asks once for groups when the page has none", () => {
		expect(findSettingsPageProblems(`<script>\n</script>\n<PageShell>\n<form><Input /></form>{#each a as b}{b}{/each}</PageShell>`)).toEqual([
			{ line: 3, detail: "no SettingsGroup: a Settings page is a list of named groups" },
		]);
	});

	it.each([
		["a hand-made section", "<section><h2>Account</h2></section>", /^<section> outside a group/],
		["another component", "<DeviceList {devices} />", /^<DeviceList> outside a group/],
		["a bare control", "<Switch />", /^<Switch> outside a group/],
		["a paragraph", "<p>Hello</p>", /^<p> outside a group/],
		["loose text", "<div>Version 3</div>", /^loose text outside a group/],
		["an expression", "<div>{version}</div>", /^loose text outside a group/],
		["generated groups", `{#each gs as g}${group("product")}{/each}`, /^\{#each\} draws a list/],
		["a table", "<DataTable {rows} />", /^<DataTable> outside a group/],
		["a form in a dialog", "<Dialog.Root><Dialog.Content><form><Input /></form></Dialog.Content></Dialog.Root>", /^<form> is a form/],
		["a form button in the header", '<PageHeader title="S">{#snippet actions()}<FormDialog label="Add" />{/snippet}</PageHeader>', /^<FormDialog> is a form/],
	])("%s outside a group", (_, extra, message) => {
		const found = details(`${group("account")}${extra}`);
		expect(found).toHaveLength(1);
		expect(found[0]).toMatch(message);
	});

	it.each([
		["records", "{#each devices as d}<SettingsRow title={d.name} />{/each}", /^\{#each\} draws a list/],
		["a list", "<ul>{#each devices as d}<li>{d.name}</li>{/each}</ul>", /^<ul> in a group/],
		["another component", "<IngestTokens />", /^<IngestTokens> in a group/],
		["a hand-made row", "<div>{row}</div>", /^<div> in a group/],
		["loose text", "Seen by you", /^loose text in a group/],
		["a nested group", group("product"), /^<SettingsGroup> in a group/],
	])("%s in a group", (_, extra, message) => {
		const found = details(group("account", row, extra));
		expect(found).toHaveLength(1);
		expect(found[0]).toMatch(message);
	});

	it.each([
		["a form with a field", "<form onsubmit={save}><Input /></form>", /^<form> is a form/],
		["a list", "<ul>{#each devices as d}<li>{d}</li>{/each}</ul>", /^<ul> is a list/],
		["records with no list around them", "{#each devices as d}<Button>{d}</Button>{/each}", /^\{#each\} draws a list/],
		["a table", "<Table.Root></Table.Root>", /^<Table.Root> is a list/],
	])("%s in a row", (_, control, message) => {
		const found = details(inRow(control));
		expect(found).toHaveLength(1);
		expect(found[0]).toMatch(message);
	});

	it("counts groups and rows, with an if alone as shown", () => {
		expect(details(`{#if user}${group("account")}{/if}${group("product").repeat(7)}`)).toEqual(["more than 7 groups: give some their own page"]);
		expect(details(group("account", `{#if a}${row.repeat(2)}{:else}${row}{/if}`, row.repeat(5)))).toEqual(["7 rows in one group, at most 6: give the group its own page"]);
	});

	it("checks the order of the kinds", () => {
		const [problem, ...rest] = findSettingsPageProblems(`${group("account")}\n${group("appearance")}\n${group("product")}\n${group("about")}`);
		expect(rest).toEqual([]);
		expect(problem.line).toBe(3);
		expect(problem.detail).toMatch(/^the product group is after appearance/);
		expect(details(`{#if a}${group("danger")}{:else}${group("account")}{/if}${group("about")}`)).toHaveLength(1);
	});

	it("needs a plain kind it knows", () => {
		for (const kind of ["", 'kind="billing"', "kind={k}"]) {
			expect(details(`<SettingsGroup title="A" ${kind}>${row}</SettingsGroup>`)[0]).toMatch(/needs a plain kind/);
		}
	});

	it("follows a snippet to where it is rendered", () => {
		expect(details(`{#snippet more()}<p>x</p>{/snippet}${group("account")}`)).toEqual([]);
		expect(details(`{#snippet more()}<p>x</p>{/snippet}${group("account")}{@render more()}`)).toHaveLength(1);
	});
});

describe("checkKitGuard: settings-page", () => {
	const check = (files: Record<string, string>, options: { allow?: Record<string, string>; settingsPages?: string[] } = {}) => {
		const root = mkdtempSync(join(tmpdir(), "kit-settings-"));
		try {
			for (const [file, text] of Object.entries(files)) {
				mkdirSync(dirname(join(root, file)), { recursive: true });
				writeFileSync(join(root, file), text);
			}
			// Every page is a top page here: breadcrumbs have a test file of their own.
			return checkKitGuard({ root, components: [], topPages: Object.keys(files).flatMap((file) => routePath(file) ?? []), ...options });
		} finally {
			rmSync(root, { recursive: true, force: true });
		}
	};
	const bad = "\n<p>Settings</p>";
	const PAGE = "src/routes/settings/+page.svelte";

	it("runs by default on every primary Settings page, and on no other", () => {
		const found = check({
			[PAGE]: bad,
			"src/routes/(app)/settings/+page.svelte": bad,
			"src/routes/orgs/[id]/settings/+page@.svelte": bad,
			"src/routes/settings/devices/+page.svelte": bad,
			"src/routes/+page.svelte": bad,
			"src/routes/settings/+layout.svelte": bad,
			"src/lib/settings/+page.svelte": bad,
		});
		expect(found.map((v) => v.file).sort()).toEqual(["src/routes/(app)/settings/+page.svelte", "src/routes/orgs/[id]/settings/+page@.svelte", PAGE].sort());
		expect(found[0]).toMatchObject({ rule: "settings-page", line: 2 });
	});

	it("checks more pages when told, and names one that is not there", () => {
		const files = { "src/routes/account/+page.svelte": bad };
		expect(check(files)).toEqual([]);
		expect(check(files, { settingsPages: ["src/routes/account/+page.svelte"] })).toHaveLength(1);
		expect(() => check(files, { settingsPages: ["src/routes/me/+page.svelte"] })).toThrow(/no src\/routes\/me\/\+page\.svelte/);
	});

	it("allows a listed page, for this rule only, until it is fixed", () => {
		const allow = { [`settings-page:${PAGE}`]: "groups come with #34" };
		expect(check({ [PAGE]: bad }, { allow })).toEqual([]);
		expect(check({ [PAGE]: `${bad}<i class="bg-red-500"></i>` }, { allow }).map((v) => v.rule)).toEqual(["colour"]);
		expect(check({ [PAGE]: page }, { allow }).map((v) => v.rule)).toEqual(["unused-allow"]);
	});

	it("names a page it cannot parse", () => {
		expect(() => check({ [PAGE]: "{#if}" })).toThrow(/cannot parse src\/routes\/settings\/\+page\.svelte/);
	});
});
