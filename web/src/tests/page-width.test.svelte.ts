// The page body and the frame's widths (DD 14ox).
import { createRawSnippet, flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { AppShell } from "../lib/components/app-shell/index.js";
import { PageBody } from "../lib/components/page-body/index.js";

let mounted: Record<string, unknown>[] = [];
afterEach(() => {
	for (const m of mounted) void unmount(m);
	mounted = [];
	document.body.replaceChildren();
});

function show(component: unknown, props: Record<string, unknown>, slot: string): HTMLElement {
	document.body.replaceChildren();
	mounted.push(mount(component as Component<Record<string, unknown>>, { target: document.body, props }));
	flushSync();
	return document.querySelector<HTMLElement>(`[data-slot=${slot}]`)!;
}

const text = (words: string) => createRawSnippet(() => ({ render: () => `<p>${words}</p>` }));
const body = (props = {}) => show(PageBody, { children: text("Hi"), ...props }, "page-body");
const widths = (el: HTMLElement) => [...el.classList].filter((c) => c.startsWith("max-w-"));

describe("PageBody", () => {
	it("is 768 px wide unless told otherwise, and always takes the whole room", () => {
		const el = body();
		expect([...el.classList]).toEqual(expect.arrayContaining(["mx-auto", "w-full", "max-w-3xl"]));
		expect(el.textContent?.trim()).toBe("Hi");
	});

	it.each([
		["page", "max-w-3xl"],
		["wide", "max-w-6xl"],
		["narrow", "max-w-md"],
	])("%s is %s", (width, name) => {
		expect(widths(body({ width }))).toEqual([name]);
	});

	it("takes other space and attributes from the product", () => {
		const el = body({ class: "flex py-3", id: "save-bar", "data-testid": "bar" });
		expect([...el.classList]).toEqual(expect.arrayContaining(["flex", "py-3", "px-4", "max-w-3xl"]));
		expect([...el.classList]).not.toContain("pt-6");
		expect([...el.classList]).not.toContain("pb-10");
		expect(el.id).toBe("save-bar");
		expect(el.dataset.testid).toBe("bar");
	});
});

describe("AppShell width", () => {
	it.each([
		[undefined, "max-w-6xl"],
		["wide", "max-w-6xl"],
		["6xl", "max-w-6xl"],
		["5xl", "max-w-5xl"],
		["full", "max-w-none"],
	] as const)("%s is %s", (width, name) => {
		expect(widths(show(AppShell, { brand: text("Brand"), children: text("Page"), pathname: "/", width }, "app-shell"))).toEqual([name]);
	});
});
