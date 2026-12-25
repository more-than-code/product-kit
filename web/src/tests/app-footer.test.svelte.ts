// The contact email in an app's footer (Product Kit mxg9). Wrapping and the 44 px were checked in a browser (the PR has the pictures).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import AppFooterFixture from "./AppFooterFixture.svelte";

let app: Record<string, unknown> | undefined;

afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const show = (props: Record<string, unknown> = {}) => {
	app = mount(AppFooterFixture, { target: document.body, props } as never);
	flushSync();
	return [...document.querySelectorAll<HTMLAnchorElement>("footer a")].map((a) => [a.getAttribute("href"), a.textContent]);
};

describe("AppFooter", () => {
	it("shows the contact address in the page's footer, as a mail link", () => {
		expect(show()).toEqual([["mailto:help@example.com", "help@example.com"]]);
	});

	it("puts the product's links first, in their order, and the address last", () => {
		const links = [
			{ href: "https://example.com/privacy", label: "Privacy" },
			{ href: "https://example.com/terms", label: "Terms" },
		];
		expect(show({ links })).toEqual([
			["https://example.com/privacy", "Privacy"],
			["https://example.com/terms", "Terms"],
			["mailto:help@example.com", "help@example.com"],
		]);
	});

	it("lets the product's class win over its own", () => {
		show();
		const list = document.querySelector("[data-slot=app-footer]")!;
		expect(list.classList).toContain("gap-x-6");
		expect(list.classList).not.toContain("gap-x-4");
	});

	it("stays off a page that asks for one decision", () => {
		expect(show({ bare: true })).toEqual([]);
	});
});
