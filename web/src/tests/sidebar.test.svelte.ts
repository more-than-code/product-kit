import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import SidebarFixture from "./SidebarFixture.svelte";

let app: Record<string, unknown> | undefined;
let phone = false;

beforeEach(() => {
	// jsdom has no matchMedia; the sidebar's IsMobile (max-width: 767px) reads it.
	window.matchMedia = ((media: string) => ({
		matches: phone && media.includes("max-width: 767px"),
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	phone = false;
	document.body.innerHTML = "";
});

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("Sidebar on a desktop", () => {
	it("renders the fixed sidebar, expanded, with the default width", async () => {
		app = mount(SidebarFixture, { target: document.body, props: {} });
		await tick();
		const sidebar = document.querySelector<HTMLElement>("[data-slot=sidebar]")!;
		expect(sidebar.dataset.state).toBe("expanded");
		expect(sidebar.querySelector("[data-slot=sidebar-container]")).not.toBeNull();
		expect(document.querySelector("[data-sidebar=menu-button]")?.getAttribute("data-active")).toBe("true");
		const wrapper = document.querySelector<HTMLElement>("[data-slot=sidebar-wrapper]")!;
		expect(wrapper.getAttribute("style")).toContain("--sidebar-width: 16rem");
	});

	it("lets the product set its width with a style on the provider", async () => {
		app = mount(SidebarFixture, { target: document.body, props: { style: "--sidebar-width: 16.5rem" } });
		await tick();
		const wrapper = document.querySelector<HTMLElement>("[data-slot=sidebar-wrapper]")!;
		expect(wrapper.style.getPropertyValue("--sidebar-width")).toBe("16.5rem");
	});

	it("has no menu title or sheet on a desktop", async () => {
		app = mount(SidebarFixture, { target: document.body, props: {} });
		await tick();
		expect(document.body.textContent).not.toContain("Menü");
	});
});

describe("Sidebar on a phone", () => {
	it("opens as a sheet titled with menuLabel from the trigger", async () => {
		phone = true;
		app = mount(SidebarFixture, { target: document.body, props: {} });
		await tick();
		expect(document.querySelector("[data-mobile=true]")).toBeNull();
		document.querySelector<HTMLButtonElement>("[data-sidebar=trigger]")!.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-mobile=true]")!;
		expect(sheet.getAttribute("role")).toBe("dialog");
		expect(sheet.querySelector("[data-slot=sheet-title]")?.textContent).toBe("Menü");
		expect(sheet.querySelector("[data-slot=sheet-close]")).not.toBeNull();
		expect(sheet.textContent).toContain("Chats");
	});

	it("leaves the sheet's close button out when showCloseButton is false", async () => {
		phone = true;
		app = mount(SidebarFixture, { target: document.body, props: { showCloseButton: false } });
		await tick();
		document.querySelector<HTMLButtonElement>("[data-sidebar=trigger]")!.click();
		flushSync();
		await tick();
		const sheet = document.querySelector<HTMLElement>("[data-mobile=true]")!;
		expect(sheet.querySelector("[data-slot=sheet-close]")).toBeNull();
	});
});
