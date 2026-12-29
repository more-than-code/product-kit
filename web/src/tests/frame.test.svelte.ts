import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import Folder from "@lucide/svelte/icons/folder";
import { groupNav, isCurrentPath, splitNav, type HeaderAssistant, type NavItem } from "../lib/components/app-shell/index.js";
import { avatarInitial, avatarSrc } from "../lib/components/account-menu/index.js";
import { createTheme } from "../lib/components/theme/index.js";
import FrameFixture from "./FrameFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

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

const nav = (count: number): NavItem[] =>
	Array.from({ length: count }, (_, i) => ({
		href: `/p${i + 1}`,
		label: i === 0 ? "Connected agents" : `Page ${i + 1}`,
		short: i === 0 ? "Agents" : undefined,
		icon: Folder,
	}));

function links(selector: string): HTMLAnchorElement[] {
	return [...document.querySelectorAll<HTMLAnchorElement>(`${selector} a`)];
}

describe("AppNav functions", () => {
	it("isCurrentPath matches the page and the pages below it, not a longer sibling", () => {
		expect(isCurrentPath("/projects", "/projects")).toBe(true);
		expect(isCurrentPath("/projects/abc", "/projects")).toBe(true);
		expect(isCurrentPath("/projects-old", "/projects")).toBe(false);
		expect(isCurrentPath("/", "/")).toBe(true);
		expect(isCurrentPath("/x", "/")).toBe(false);
		expect(isCurrentPath("/settings/", "/settings/")).toBe(true);
		expect(isCurrentPath("/settings/a", "/settings/")).toBe(true);
	});

	it("splitNav keeps five in the bar, else four and the rest under More", () => {
		expect(splitNav([1, 2, 3, 4, 5])).toEqual({ bar: [1, 2, 3, 4, 5], more: [] });
		expect(splitNav([1, 2, 3, 4, 5, 6])).toEqual({ bar: [1, 2, 3, 4], more: [5, 6] });
		expect(splitNav([1, 2, 3], 2)).toEqual({ bar: [1], more: [2, 3] });
	});


	it("groupNav starts a section wherever the group changes, no group being a value of its own", () => {
		const items = [{ n: 1 }, { n: 2 }, { n: 3, group: "Reference" }, { n: 4, group: "Reference" }, { n: 5 }, { n: 6, group: "B" }];
		expect(groupNav(items).map((s) => [s.group, s.items.map((i) => i.n)])).toEqual([
			[undefined, [1, 2]],
			["Reference", [3, 4]],
			[undefined, [5]],
			["B", [6]],
		]);
		expect(groupNav([])).toEqual([]);
	});
});

// Example's nine pages: work pages, a "Reference" section, then the rest.
const opsNav: NavItem[] = ["Packs", "Images", "Jobs", "PDF", "Templates", "Audios", "Library", "Analytics", "Settings"].map((label, i) => ({
	href: `/${label.toLowerCase()}`,
	label,
	icon: Folder,
	group: i >= 4 && i <= 6 ? "Reference" : undefined,
}));

describe("AppNav groups", () => {
	it("draws no divider or heading for a list without groups", () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: nav(7) } });
		flushSync();
		expect(document.querySelector("[data-nav-divider], [data-nav-heading], [role=group]")).toBeNull();
	});

	it("divides the tabs into sections and names the Reference section", () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: opsNav, pathname: "/audios" } });
		flushSync();
		const tabs = document.querySelector("[data-slot=app-nav-tabs]")!;
		expect(tabs.querySelectorAll("[data-nav-divider]")).toHaveLength(2);
		const group = tabs.querySelector<HTMLElement>("[role=group]")!;
		expect(group.getAttribute("aria-label")).toBe("Reference");
		expect(group.querySelector("[data-nav-heading]")!.textContent).toBe("Reference");
		expect([...group.querySelectorAll("a")].map((a) => a.textContent)).toEqual(["Templates", "Audios", "Library"]);
		expect(links("[data-slot=app-nav-tabs]").map((a) => a.textContent)).toEqual(opsNav.map((i) => i.label));
		expect(group.querySelectorAll("a")[1].getAttribute("aria-current")).toBe("page");
	});

	it("keeps the phone bar as before and shows the sections in the More sheet", async () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: opsNav, pathname: "/settings" } });
		flushSync();
		const bar = document.querySelector("[data-slot=app-nav-bar]")!;
		expect(links("[data-slot=app-nav-bar]").map((a) => a.textContent?.trim())).toEqual(["Packs", "Images", "Jobs", "PDF"]);
		expect(bar.querySelector(":scope > [data-nav-heading], :scope > [data-nav-divider]")).toBeNull();
		bar.querySelector<HTMLButtonElement>("button")!.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-phone-sheet]")!;
		const lists = [...sheet.querySelectorAll("ul")];
		expect(lists.map((ul) => [ul.getAttribute("aria-label"), [...ul.querySelectorAll("a")].map((a) => a.textContent?.trim())])).toEqual([
			["Reference", ["Templates", "Audios", "Library"]],
			[null, ["Analytics", "Settings"]],
		]);
		expect(sheet.querySelector("[data-nav-heading]")!.textContent).toBe("Reference");
		expect(sheet.querySelectorAll("[data-nav-divider]")).toHaveLength(1);
	});
});

describe("AppShell and AppNav", () => {
	it("renders the skip link, the header pieces in order, and main#content", () => {
		app = mount(FrameFixture, { target: document.body, props: {} });
		flushSync();
		const skip = document.querySelector<HTMLAnchorElement>("a[href='#content']")!;
		expect(skip.textContent).toBe("Skip to content");
		const header = document.querySelector("[data-slot=app-shell-header]")!;
		expect(header.className).toContain("max-sm:sticky");
		const order = [...header.querySelectorAll("[data-brand], [data-context], [aria-label=Notifications], [data-slot=account-menu]")];
		expect(order.map((el) => el.getAttribute("data-slot") ?? el.getAttribute("aria-label") ?? Object.keys((el as HTMLElement).dataset)[0])).toEqual([
			"brand",
			"context",
			"Notifications",
			"account-menu",
		]);
		expect(document.querySelector("main#content")?.textContent).toContain("Page");
		expect(document.querySelector("[data-slot=app-shell]")!.className).toContain("max-w-6xl");
	});

	it("renders no navigation without items", () => {
		app = mount(FrameFixture, { target: document.body, props: {} });
		flushSync();
		expect(document.querySelector("nav")).toBeNull();
		expect(document.querySelector("main")!.className).not.toContain("5rem");
	});

	it("shows tabs from 640 px and a bottom bar of five on phones, marking the current page", () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: nav(5), pathname: "/p2/detail" } });
		flushSync();
		const tabs = document.querySelector("[data-slot=app-nav-tabs]")!;
		expect(tabs.className).toContain("max-sm:hidden");
		expect(links("[data-slot=app-nav-tabs]").map((a) => a.textContent)).toEqual(["Connected agents", "Page 2", "Page 3", "Page 4", "Page 5"]);
		expect(links("[data-slot=app-nav-tabs]")[1].getAttribute("aria-current")).toBe("page");
		const bar = document.querySelector("[data-slot=app-nav-bar]")!;
		expect(bar.className).toContain("sm:hidden");
		expect(bar.className).toContain("pb-[env(safe-area-inset-bottom)]");
		const barLinks = links("[data-slot=app-nav-bar]");
		expect(barLinks.map((a) => a.textContent?.trim())).toEqual(["Agents", "Page 2", "Page 3", "Page 4", "Page 5"]);
		expect(barLinks[1].getAttribute("aria-current")).toBe("page");
		expect(bar.querySelector("button")).toBeNull();
		expect(document.querySelector("main")!.className).toContain("max-sm:pb-[calc(5rem+env(safe-area-inset-bottom))]");
	});

	it("puts the pages past four under More, which is current when one of them is", async () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: nav(7), pathname: "/p6" } });
		flushSync();
		expect(links("[data-slot=app-nav-bar]")).toHaveLength(4);
		const more = document.querySelector<HTMLButtonElement>("[data-slot=app-nav-bar] button")!;
		expect(more.textContent).toContain("More");
		expect(more.getAttribute("aria-current")).toBe("page");
		more.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-phone-sheet]")!;
		const items = [...sheet.querySelectorAll<HTMLAnchorElement>("li a")];
		expect(items.map((a) => a.textContent?.trim())).toEqual(["Page 5", "Page 6", "Page 7"]);
		expect(items[1].getAttribute("aria-current")).toBe("page");
		expect(more.querySelector("span")!.className).toContain("bg-primary/20");
	});

	it("keeps bar labels on one line, with short in the bar and label in the tabs and the More sheet", async () => {
		const items: NavItem[] = [...nav(4), { href: "/orgs", label: "Organizations", short: "Orgs", icon: Folder }, ...nav(6).slice(4)];
		app = mount(FrameFixture, { target: document.body, props: { nav: items, pathname: "/p1" } });
		flushSync();
		const labels = [...document.querySelectorAll<HTMLElement>("[data-slot=app-nav-bar] [data-tab-label]")];
		expect(labels.map((l) => l.textContent)).toEqual(["Agents", "Page 2", "Page 3", "Page 4", "More"]);
		for (const label of labels) expect(label.className).toContain("whitespace-nowrap");
		expect(links("[data-slot=app-nav-tabs]").map((a) => a.textContent)).toContain("Organizations");
		document.querySelector<HTMLButtonElement>("[data-slot=app-nav-bar] button")!.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-phone-sheet]")!;
		expect([...sheet.querySelectorAll("li a")].map((a) => a.textContent?.trim())).toEqual(["Organizations", "Page 5", "Page 6"]);
	});

	it("moves the phone's bottom padding to the footer when there is one", () => {
		app = mount(FrameFixture, { target: document.body, props: { nav: nav(3), withFooter: true } });
		flushSync();
		expect(document.querySelector("main")!.className).not.toContain("5rem");
		expect(document.querySelector("footer")!.className).toContain("max-sm:pb-[calc(5rem+env(safe-area-inset-bottom))]");
	});

	it("leaves only the brand and the page when bare, and comes back", () => {
		const props = $state({ nav: nav(7), withFooter: true, bare: true });
		app = mount(FrameFixture, { target: document.body, props });
		flushSync();
		const shell = document.querySelector("[data-slot=app-shell]")!;
		expect(shell.querySelector("[data-brand]")).not.toBeNull();
		expect(shell.querySelector("main#content h1")).not.toBeNull();
		expect(shell.querySelectorAll("nav, footer, button, [data-context]")).toHaveLength(0);
		expect(shell.querySelector("main")!.className).not.toContain("safe-area");
		props.bare = false;
		flushSync();
		expect(shell.querySelector("[data-context]")).not.toBeNull();
		expect(shell.querySelector("nav")).not.toBeNull();
		expect(shell.querySelector("footer")).not.toBeNull();
	});
});

describe("AccountMenu", () => {
	beforeEach(() => localStorage.clear());

	it("avatarSrc takes only https URLs; avatarInitial falls back to ?", () => {
		expect(avatarSrc("https://a.example/x.png")).toBe("https://a.example/x.png");
		expect(avatarSrc("http://a.example/x.png")).toBeNull();
		expect(avatarSrc("javascript:alert(1)")).toBeNull();
		expect(avatarSrc(null)).toBeNull();
		expect(avatarInitial(" ada")).toBe("A");
		expect(avatarInitial("")).toBe("?");
	});

	it("on wide screens is the avatar alone, with the name as its tooltip, opening a dropdown", async () => {
		const onsignout = vi.fn();
		app = mount(FrameFixture, {
			target: document.body,
			props: { links: [{ href: "/whats-new", label: "What's new", icon: Folder, meta: "v1.2" }], onsignout },
		});
		flushSync();
		const wide = document.querySelector("[data-slot=account-menu]")!;
		expect(wide.className).toContain("max-sm:hidden");
		const trigger = wide.querySelector<HTMLButtonElement>("button")!;
		expect(trigger.getAttribute("aria-label")).toBe("Account: Ada Lovelace");
		expect(trigger.textContent!.trim()).toBe("A");
		expect(trigger.title).toBe("Ada Lovelace");
		trigger.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, pointerType: "mouse" }));
		flushSync();
		await tick();
		const menu = document.querySelector<HTMLElement>("[role=menu]")!;
		expect(menu.textContent).toContain("Ada Lovelace");
		expect(menu.textContent).toContain("ada@example.com");
		const link = menu.querySelector<HTMLAnchorElement>("a[href='/whats-new']")!;
		expect(link.textContent).toContain("v1.2");
		const signOut = [...menu.querySelectorAll<HTMLElement>("[role=menuitem]")].find((el) => el.textContent?.includes("Sign out"))!;
		signOut.click();
		flushSync();
		expect(onsignout).toHaveBeenCalledOnce();
	});

	it("tries a new avatar URL after an earlier one failed", () => {
		const props = $state({ user: { name: "Ada", avatarUrl: "https://a.example/broken.png" } });
		app = mount(FrameFixture, { target: document.body, props });
		flushSync();
		const img = () => document.querySelector<HTMLImageElement>("[data-slot=account-menu] img");
		img()!.dispatchEvent(new Event("error"));
		flushSync();
		expect(img()).toBeNull();
		props.user = { name: "Bob", avatarUrl: "https://a.example/bob.png" };
		flushSync();
		expect(img()?.getAttribute("src")).toBe("https://a.example/bob.png");
	});

	it("on phones is an avatar button opening a bottom sheet with the same rows, the theme and Sign out", async () => {
		const onsignout = vi.fn();
		let theme: ReturnType<typeof createTheme> | undefined;
		const cleanup = $effect.root(() => {
			theme = createTheme({ key: "frame.theme" });
		});
		app = mount(FrameFixture, {
			target: document.body,
			props: {
				user: { name: "Ada", avatarUrl: "https://a.example/a.png" },
				links: [{ href: "/account/apps", label: "Connected apps", icon: Folder }],
				theme,
				onsignout,
			},
		});
		flushSync();
		const trigger = document.querySelector<HTMLButtonElement>("button[aria-label='Account: Ada'].sm\\:hidden")!;
		expect(trigger.querySelector("img")?.getAttribute("src")).toBe("https://a.example/a.png");
		expect(trigger.title).toBe("Ada");
		trigger.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-phone-sheet]")!;
		expect(sheet.textContent).toContain("Ada");
		expect(sheet.querySelector("a[href='/account/apps']")?.textContent).toContain("Connected apps");
		expect(sheet.querySelector("[data-slot=theme-switch]")).not.toBeNull();
		const signOut = [...sheet.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("Sign out"))!;
		signOut.click();
		flushSync();
		expect(onsignout).toHaveBeenCalledOnce();
		cleanup();
	});
});

describe("the header's assistant button", () => {
	const props = $state({ assistant: { label: "Assistant", icon: Folder, open: false, onclick: vi.fn() } as HeaderAssistant | undefined, bare: false });
	const button = () => document.querySelector<HTMLButtonElement>("[data-slot=assistant-button]");

	beforeEach(() => {
		props.assistant = { label: "Assistant", icon: Folder, open: false, onclick: vi.fn() };
		props.bare = false;
		app = mount(FrameFixture, { target: document.body, props });
		flushSync();
	});

	it("is first of the icons and has a spoken name and a tooltip, but no word", () => {
		const icons = [...document.querySelectorAll("header [data-slot=assistant-button], header [aria-label=Notifications], header [data-slot=account-menu]")];
		expect(icons.map((el) => el.getAttribute("aria-label") ?? el.getAttribute("data-slot"))).toEqual(["Assistant", "Notifications", "account-menu"]);
		expect(button()!.title).toBe("Assistant");
		expect(button()!.textContent!.trim()).toBe("");
		expect(button()!.querySelector("svg")!.getAttribute("aria-hidden")).toBe("true");
	});

	it("calls onclick with the focus on itself, and says whether the panel is open", () => {
		expect(button()!.getAttribute("aria-expanded")).toBe("false");
		button()!.click();
		expect(props.assistant!.onclick).toHaveBeenCalledOnce();
		expect(document.activeElement).toBe(button());
		props.assistant = { ...props.assistant!, open: true };
		flushSync();
		expect(button()!.getAttribute("aria-expanded")).toBe("true");
	});

	it("is not there without an assistant, nor on a page that asks for one decision", () => {
		props.bare = true;
		flushSync();
		expect(button()).toBeNull();
		props.bare = false;
		props.assistant = undefined;
		flushSync();
		expect(button()).toBeNull();
	});
});
