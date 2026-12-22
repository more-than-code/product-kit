// @vitest-environment node
// The guard's action-below-list rule (DD lhzh): forms sit above the list they act on.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { checkKitGuard, findActionsBelowLists } from "../lib/guard/index.js";

const lines = (source: string) => findActionsBelowLists(source).map((h) => h.line);
const form = '<form onsubmit={add}><Input bind:value={name} /><Button type="submit">Add</Button></form>';
const table = "<Table.Root><Table.Body>{#each rows as r}<Table.Row><Table.Cell>{r}</Table.Cell></Table.Row>{/each}</Table.Body></Table.Root>";
const list = "<ul>{#each rows as r}<li>{r}</li>{/each}</ul>";
const card = (title: string, ...body: string[]) =>
	["<Card.Root>", title && `<Card.Header><Card.Title>${title}</Card.Title></Card.Header>`, "<Card.Content>", ...body, "</Card.Content></Card.Root>"].join("\n");

describe("findActionsBelowLists: under the list", () => {
	it.each([
		["a table", table],
		["a raw table", "<table><tbody></tbody></table>"],
		["a DataTable", "<DataTable {rows} />"],
		["a list", list],
		["an ordered list", "<ol>{#each rows as r}<li>{r}</li>{/each}</ol>"],
	])("reports a form after %s", (_, l) => {
		expect(findActionsBelowLists(`${l}\n${form}`)).toEqual([{ line: 2, match: "<form>", listLine: 1 }]);
	});

	it("reports a form after the list in the same card", () => {
		expect(lines(card("Repositories", list, form))).toEqual([5]);
	});

	it("reports a titled card with a form under the page's own list", () => {
		expect(lines(`<PageHeader title="Members" />\n${card("", table)}\n${card("Invite someone", form)}`)).toEqual([10]);
	});

	it("takes a list under a hidden heading as the page's own", () => {
		expect(lines(`<h2 class="sr-only">Members</h2>\n${table}\n${card("Invite", form)}`)).toEqual([6]);
	});

	it("reports a form after a list that a branch shows", () => {
		expect(lines(`{#if rows.length}\n${list}\n{:else}<EmptyState title="None" />{/if}\n${form}`)).toEqual([4]);
		expect(lines(`{#await load then rows}${list}{/await}\n{#key n}${form}{/key}`)).toEqual([2]);
	});

	it("reports a FormDialog, a component named as a form, and a dialog with its own button and a form", () => {
		expect(lines(`${table}\n<FormDialog label="Add member" title="Add member">{#snippet children()}${form}{/snippet}</FormDialog>`)).toEqual([2]);
		expect(lines(`${table}\n<NewProjectForm />`)).toEqual([2]);
		expect(lines(`${table}\n<Dialog.Root><Dialog.Trigger>Invite</Dialog.Trigger><Dialog.Content>${form}</Dialog.Content></Dialog.Root>`)).toEqual([2]);
	});

	it("follows a snippet to where it is rendered", () => {
		expect(lines(`{#snippet add()}\n${form}\n{/snippet}\n${list}\n{@render add()}`)).toEqual([2]);
		expect(lines(`{#snippet add()}\n${form}\n{/snippet}\n{@render add()}\n${list}`)).toEqual([]);
		expect(lines(`{#snippet tree()}${list}{@render tree()}{/snippet}\n{@render tree()}`)).toEqual([]);
	});

	it("takes an untitled card in a titled section as part of it", () => {
		expect(lines(`<h2>People</h2>\n<Card.Root>${list}</Card.Root>\n${form}`)).toEqual([3]);
		expect(lines(`<h2>People</h2>\n<Card.Root>${list}</Card.Root>\n<h2>Name</h2>\n${form}`)).toEqual([]);
	});
});

describe("findActionsBelowLists: left alone", () => {
	it.each([
		["a form above the list", `${form}\n${table}`],
		["another section's form", `${card("Repositories", list)}\n${card("Rename", form)}`],
		["another flat section's form", `<h2>Members</h2>${table}<h2>Name</h2>${form}`],
		["a section named by its title prop", `<SettingsSection title="Repos">${list}</SettingsSection><SettingsSection title="Name">${form}</SettingsSection>`],
		["the other branch", `{#if editing}${list}{:else}${form}{/if}`],
		["a row's form", `<ul>{#each rows as r}<li>${form}</li>{/each}</ul>`],
		["a DataTable cell's form", `<DataTable {rows}>{#snippet cell(r)}${form}{/snippet}</DataTable>`],
		["a form in an each", `${table}{#each rows as r}${form}{/each}`],
		["a form that holds the list", `<form onsubmit={save}><Input />${list}<Button type="submit">Save</Button></form>`],
		["a dialog opened from elsewhere", `${table}<Dialog.Root bind:open><Dialog.Content>${form}</Dialog.Content></Dialog.Root>`],
		["a confirm's details", `${table}<Confirm title="Delete?">{#snippet details()}<Input />${form}{/snippet}</Confirm>`],
		["a list that is not data", `<ul><li>One</li></ul>${form}`],
		["a nav's list", `<nav>${list}</nav>${form}`],
		["another tab's form", `<Tabs.Root><Tabs.Content value="a">${table}</Tabs.Content><Tabs.Content value="b">${form}</Tabs.Content></Tabs.Root>`],
		[
			"a later section's action in its header",
			`${table}<PageHeader level={2} title="Invites">{#snippet actions()}<FormDialog label="Invite" />{/snippet}</PageHeader><DataTable rows={invites} />`,
		],
		["a later section's form above that section's list", `${table}${card("Invites", form, list)}`],
		["a card's action", `${table}<Card.Root><Card.Header><Card.Title>Files</Card.Title><Card.Action><FormDialog label="Add file" /></Card.Action></Card.Header></Card.Root>`],
	])("%s", (_, source) => {
		expect(findActionsBelowLists(source)).toEqual([]);
	});

	it.each([
		["a textarea", "<textarea bind:value={text}></textarea>"],
		["a kit Textarea with a label", '<Label for="note">Add a note</Label><Textarea id="note" bind:value={text} />'],
		["an input group", "<InputGroup.Root><InputGroup.Textarea bind:value={text} /></InputGroup.Root>"],
		["a file to attach and a hidden field", '<input type="hidden" name="id" /><input type="file" /><Textarea bind:value={text} />'],
	])("leaves a composer under its thread alone: %s", (_, fields) => {
		const composer = `<form onsubmit={send}>${fields}<Button type="submit">Send</Button></form>`;
		expect(lines(`${list}\n${composer}`)).toEqual([]);
		expect(lines(card("Notes", list, composer))).toEqual([]);
	});

	it("reports a textarea form under a table, or with another field", () => {
		expect(lines(`${table}\n<form><Textarea bind:value={text} /></form>`)).toEqual([2]);
		expect(lines(`${list}\n<form><Input bind:value={name} /><Textarea bind:value={text} /></form>`)).toEqual([2]);
		expect(lines(`${list}\n<form><Textarea bind:value={a} /><Textarea bind:value={b} /></form>`)).toEqual([2]);
	});

	it("reads TypeScript components", () => {
		expect(lines(`<script lang="ts">\n\tlet n: number = $state(0);\n</script>\n${list}\n${form}`)).toEqual([5]);
	});
});

describe("findActionsBelowLists: plain buttons", () => {
	it.each([
		["a button", "<Button onclick={go}>Sign out other devices</Button>"],
		["a raw button", "<button onclick={go}>Add</button>"],
		["a translated button", "<Button>{t('backlog_delete_all')}</Button>"],
		["a button whose words the check cannot read", "<Button>{label}</Button>"],
		["either of a button's words", "<Button>{busy ? 'Checking…' : 'Check'}</Button>"],
		["a link that leaves the app", '<Button href={START} data-sveltekit-reload>Connect Gmail</Button>'],
		...["Start deployment", "Send invite", "Reset all API keys", "Copy all to new project", "Approve all", "Dismiss all 3"].map((text) => [text, `<Button onclick={go}>${text}</Button>`]),
		["a translated Send invite", "<Button>{t('members.send_invite')}</Button>"],
		["a form with nothing to fill in", '<form method="POST"><Input type="hidden" name="id" value="1" /><Button type="submit">Check</Button></form>'],
		["a connection row", '<ConnectionRow title="Gmail" />'],
		["a connection panel", '<ConnectionPanel title="Gmail" />'],
	])("reports %s", (_, button) => {
		expect(lines(`${table}\n${button}`)).toEqual([2]);
		expect(lines(card("Devices", list, button))).toEqual([5]);
		expect(lines(`${button}\n${table}`)).toEqual([]);
	});

	it.each([
		...["Load more", "Show all", "Older responses", "Save 1 change", "Approve", "Try again", "Cancel"].map((text) => [text, `<Button onclick={go}>${text}</Button>`]),
		["a translated Load more", "<Button>{t('list.load_more')}</Button>"],
		["a translated Load more in camel case", "<Button>{t('list.loadMore')}</Button>"],
		["Show all with a count", "<Button>{`Show all ${n}`}</Button>"],
		["an icon", '<Button aria-label="Attach"><Paperclip /></Button>'],
		["a link in the app", '<Button href="/new">New chat</Button>'],
		["a button of a form elsewhere", '<Button type="submit" form="deploy">Deploy</Button>'],
		["a button in a dialog's footer", "<Sheet.Footer><Button>Deploy</Button></Sheet.Footer>"],
		["a composer's button", '<form><Textarea bind:value={text} /><Button>Attach</Button></form>'],
	])("leaves alone: %s", (_, button) => {
		expect(lines(`${list}\n${button}`)).toEqual([]);
	});

	it("reports each button of a form it reports once, by the form", () => {
		expect(lines(`${table}\n${form}`)).toEqual([2]);
	});

	it("leaves a row's buttons alone, and those in a definition list's own list", () => {
		expect(lines(`<ul>{#each rows as r}<li><Button>Revoke</Button></li>{/each}</ul>`)).toEqual([]);
		expect(lines(`<dl><dt>Networks</dt><dd>${list}</dd></dl>\n<Button>Snapshot</Button>`)).toEqual([]);
	});

	it("takes a titled page wrapper as the page: a section under its own list is under it", () => {
		const gmail = '<section>\n<h2>Gmail</h2>\n<Button href={START} data-sveltekit-reload>Connect Gmail</Button></section>';
		expect(lines(`<PageShell title="Connected apps">${list}\n${gmail}</PageShell>`)).toEqual([4]);
		expect(lines(`<PageShell title="Connected apps">${gmail}\n${list}</PageShell>`)).toEqual([]);
	});

	it("reports anything under an activity list, in a section of its own too", () => {
		const activity = '<SettingsGroup title="Recent activity"><ActivityList {entries} /></SettingsGroup>';
		const gmail = '<SettingsGroup title="Mail"><ConnectionRow title="Gmail" /></SettingsGroup>';
		expect(findActionsBelowLists(`${activity}\n${gmail}`)).toEqual([{ line: 2, match: "<ConnectionRow>", listLine: 1 }]);
		expect(lines(`${activity}\n${card("Rename", form)}`)).toHaveLength(1);
		expect(lines(`${activity}\n${card("Invites", form, list)}`)).toHaveLength(1);
		expect(lines(`${gmail}\n${activity}`)).toEqual([]);
	});
});

describe("checkKitGuard: action-below-list", () => {
	const check = (page: string, allow?: Record<string, string>) => {
		const root = mkdtempSync(join(tmpdir(), "kit-actions-"));
		try {
			mkdirSync(join(root, "src/routes"), { recursive: true });
			writeFileSync(join(root, "src/routes/+page.svelte"), page);
			return checkKitGuard({ root, components: [], allow });
		} finally {
			rmSync(root, { recursive: true, force: true });
		}
	};
	const KEY = "action-below-list:src/routes/+page.svelte";

	it("runs by default, with file and line", () => {
		const [v, ...rest] = check(`${table}\n${form}`);
		expect(rest).toEqual([]);
		expect(v).toMatchObject({ rule: "action-below-list", file: "src/routes/+page.svelte", line: 2 });
		expect(v.detail).toContain("under the list on line 1");
	});

	it("allows a listed file, and only for this rule", () => {
		expect(check(`${table}\n${form}`, { [KEY]: "moves up (DD 12ab)" })).toEqual([]);
		expect(check(`${table}\n${form}`, { "src/routes/+page.svelte": "brand" }).map((v) => v.rule).sort()).toEqual(["action-below-list", "unused-allow"]);
		expect(check(`${table}\n<i class="bg-red-500"></i>${form}`, { [KEY]: "moves up" }).map((v) => v.rule)).toEqual(["colour"]);
		expect(check(`${form}\n${table}`, { [KEY]: "moves up" }).map((v) => v.rule)).toEqual(["unused-allow"]);
	});

	it("names a file it cannot parse", () => {
		expect(() => check("{#if}")).toThrow(/cannot parse src\/routes\/\+page\.svelte/);
	});
});
