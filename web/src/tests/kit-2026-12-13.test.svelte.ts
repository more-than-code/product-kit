// Badge tones, Breadcrumbs (diwh) and the standalone Pager.
import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import { Badge } from "../lib/components/badge/index.js";
import { Breadcrumbs } from "../lib/components/breadcrumb/index.js";
import PagerFixture from "./PagerFixture.svelte";

beforeAll(() => {
	window.matchMedia ??= ((media: string) => ({
		matches: false,
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

const text = (s: string) => createRawSnippet(() => ({ render: () => `<span>${s}</span>` }));

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

describe("Badge tone", () => {
	it("is a soft fill over the default variant, replacing its colours", () => {
		app = mount(Badge, { target: document.body, props: { tone: "success", children: text("up") } });
		const badge = document.querySelector<HTMLElement>("[data-slot=badge]")!;
		expect(badge.dataset.tone).toBe("success");
		expect(badge.className).toContain("bg-success/15");
		expect(badge.className).toContain("text-success");
		expect(badge.className).not.toContain("bg-primary ");
		expect(badge.className).not.toContain("text-primary-foreground");
	});

	it("hovers in its tone when it is a link", () => {
		app = mount(Badge, { target: document.body, props: { tone: "info", href: "/x", children: text("x") } });
		const badge = document.querySelector<HTMLElement>("a[data-slot=badge]")!;
		expect(badge.className).toContain("[a]:hover:bg-info/25");
		expect(badge.className).not.toContain("[a]:hover:bg-primary/80");
	});

	it("tints the border and text of an outline badge", () => {
		app = mount(Badge, { target: document.body, props: { tone: "error", variant: "outline", children: text("down") } });
		const badge = document.querySelector<HTMLElement>("[data-slot=badge]")!;
		expect(badge.className).toContain("border-destructive/50");
		expect(badge.className).toContain("text-destructive");
		expect(badge.className).not.toContain("border-border");
	});

	it("looks as before without a tone", () => {
		app = mount(Badge, { target: document.body, props: { variant: "secondary", children: text("x") } });
		const badge = document.querySelector<HTMLElement>("[data-slot=badge]")!;
		expect(badge.dataset.tone).toBeUndefined();
		expect(badge.className).toContain("bg-secondary");
	});
});

describe("Breadcrumbs", () => {
	it("links items with href, marks the last plain item as the page, and leaves earlier plain items as text", () => {
		app = mount(Breadcrumbs, {
			target: document.body,
			props: { items: [{ label: "Projects", href: "/projects" }, { label: "In no project" }, { label: "api" }] },
		});
		const nav = document.querySelector("nav")!;
		expect(nav.getAttribute("aria-label")).toBe("Breadcrumb");
		const links = nav.querySelectorAll("a");
		expect(links).toHaveLength(1);
		expect(links[0].getAttribute("href")).toBe("/projects");
		expect(nav.querySelector("[data-slot=breadcrumb-text]")?.textContent).toBe("In no project");
		const current = nav.querySelector("[aria-current=page]")!;
		expect(current.textContent?.trim()).toBe("api");
		expect(nav.querySelectorAll("[data-slot=breadcrumb-separator]")).toHaveLength(2);
		expect(nav.querySelector("[data-slot=breadcrumb-separator]")?.getAttribute("aria-hidden")).toBe("true");
	});

	it("takes the nav's name and has no current page when the last item is a link", () => {
		app = mount(Breadcrumbs, {
			target: document.body,
			props: { label: "Brotkrumen", items: [{ label: "Skills", href: "/skills" }] },
		});
		expect(document.querySelector("nav")?.getAttribute("aria-label")).toBe("Brotkrumen");
		expect(document.querySelector("[aria-current]")).toBeNull();
	});

	it.each([
		["the nearest link above the page", [{ label: "Projects", href: "/projects" }, { label: "shop", href: "/projects/shop" }, { label: "Members" }], "shop"],
		["the last item when that is a link", [{ label: "Projects", href: "/projects" }, { label: "shop", href: "/projects/shop" }], "shop"],
		["a link further up, past plain text", [{ label: "Projects", href: "/projects" }, { label: "In no project" }, { label: "api" }], "Projects"],
		["the text above the page when nothing is a link", [{ label: "Account menu" }, { label: "Profile" }], "Account menu"],
		["the page itself when it stands alone", [{ label: "Profile" }], "Profile"],
	])("shows one item on a phone: %s", (_, items, expected) => {
		app = mount(Breadcrumbs, { target: document.body, props: { items } });
		const shown = [...document.querySelectorAll("li")].filter((li) => !li.className.split(" ").includes("max-sm:hidden"));
		expect(shown.map((li) => li.textContent?.trim())).toEqual([expected]);
	});
});

describe("Pager", () => {
	const button = (name: string) => document.querySelector<HTMLButtonElement>(`[aria-label='${name}']`)!;
	const range = () => document.querySelector("[data-slot=pager-range]")?.textContent;

	it("moves between pages and shows the range", () => {
		const props = $state({ count: 23, page: 1 });
		app = mount(PagerFixture, { target: document.body, props });
		flushSync();
		expect(range()).toBe("1–10 of 23");
		expect(button("Zurück").disabled).toBe(true);
		button("Next page").click();
		flushSync();
		expect(props.page).toBe(2);
		expect(range()).toBe("11–20 of 23");
		button("Next page").click();
		flushSync();
		expect(range()).toBe("21–23 of 23");
		expect(button("Next page").disabled).toBe(true);
	});

	it("clamps a page out of range and says 0 of 0 when empty", () => {
		app = mount(PagerFixture, { target: document.body, props: { count: 0, page: 4 } });
		flushSync();
		expect(range()).toBe("0 of 0");
		expect(button("Zurück").disabled).toBe(true);
		expect(button("Next page").disabled).toBe(true);
	});

	it("links previous and next with href and leaves page to the server", () => {
		const props = $state({ count: 45, page: 2, href: (p: number) => `/issues?page=${p}` });
		app = mount(PagerFixture, { target: document.body, props });
		flushSync();
		expect(document.querySelector<HTMLAnchorElement>("a[aria-label='Zurück']")?.getAttribute("href")).toBe("/issues?page=1");
		const next = document.querySelector<HTMLAnchorElement>("a[aria-label='Next page']")!;
		expect(next.getAttribute("href")).toBe("/issues?page=3");
		next.addEventListener("click", (e) => e.preventDefault());
		next.click();
		flushSync();
		expect(props.page).toBe(2);
	});

	it("takes the range text from the product", () => {
		app = mount(PagerFixture, {
			target: document.body,
			props: { count: 45, page: 2, rangeText: (r) => `Seite ${r.page} von ${r.pages}` },
		});
		flushSync();
		expect(range()).toBe("Seite 2 von 5");
	});

	it("offers Rows per page when pageSizes is given", () => {
		app = mount(PagerFixture, { target: document.body, props: { count: 45, pageSizes: [10, 25] } });
		flushSync();
		expect(document.querySelector("[aria-label='Rows per page']")?.textContent).toContain("10");
	});
});
