import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import SiteHeader from "../lib/SiteHeader.svelte";

let app: Record<string, unknown>;
const onlanguage = vi.fn();
const find = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const menu = () => find<HTMLDetailsElement>("details.menu");
const switcher = () => find<HTMLDetailsElement>("details.languages");

beforeEach(() => {
	onlanguage.mockClear();
	app = mount(SiteHeader, {
		target: document.body,
		props: {
			name: "Example",
			logo: createRawSnippet(() => ({ render: () => "<i></i>" })),
			links: [{ href: "#how", label: "How it works" }],
			languages: [
				{ id: "en", label: "English" },
				{ id: "ja", label: "日本語" },
			],
			language: "en",
			onlanguage,
		},
	});
	flushSync();
});
afterEach(() => unmount(app));

test("a chosen link closes Menu, so it does not cover the section", () => {
	menu().open = true;
	find("[data-site-menu-link]").click();
	expect(menu().open).toBe(false);
});

test("a chosen language is handed to the site and closes the list", () => {
	switcher().open = true;
	find('button[lang="ja"]').click();
	expect(onlanguage).toHaveBeenCalledExactlyOnceWith("ja");
	expect(switcher().open).toBe(false);
});

test("Escape closes the open list and gives the focus back to its button", () => {
	switcher().open = true;
	find('button[lang="ja"]').focus();
	document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
	expect(switcher().open).toBe(false);
	expect(document.activeElement).toBe(switcher().querySelector("summary"));
});

test("a press outside closes it, a press inside does not", () => {
	menu().open = true;
	find("details.menu .panel").click();
	expect(menu().open).toBe(true);
	document.body.click();
	expect(menu().open).toBe(false);
});
