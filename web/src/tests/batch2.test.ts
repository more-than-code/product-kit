import { flushSync, mount, unmount } from "svelte";
import { toast } from "svelte-sonner";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import { Toaster } from "../lib/components/sonner/index.js";
import { Separator } from "../lib/components/separator/index.js";
import { Skeleton } from "../lib/components/skeleton/index.js";
import { Switch } from "../lib/components/switch/index.js";
import { Checkbox } from "../lib/components/checkbox/index.js";
import TabsFixture from "./TabsFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.classList.remove("dark");
	toast.dismiss();
});

beforeAll(() => {
	// jsdom has no matchMedia; svelte-sonner reads it for the system theme.
	window.matchMedia = ((media: string) => ({
		matches: false,
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

describe("Tabs", () => {
	it("styles by the attributes bits-ui sets (data-orientation, data-state), not data-active or data-horizontal", () => {
		app = mount(TabsFixture, { target: document.body });
		flushSync();
		const root = document.querySelector<HTMLElement>("[data-slot=tabs]")!;
		const [active, inactive] = document.querySelectorAll<HTMLElement>("[data-slot=tabs-trigger]");
		expect(root.dataset.orientation).toBe("horizontal");
		expect(root.className).toContain("data-[orientation=horizontal]:flex-col");
		expect(active.dataset.state).toBe("active");
		expect(inactive.dataset.state).toBe("inactive");
		expect(active.className).toContain("data-[state=active]:bg-background");
		for (const el of document.querySelectorAll<HTMLElement>("[data-slot^=tabs]")) {
			expect(el.className).not.toMatch(/data-(active|horizontal|vertical):/);
		}
	});
});

describe("Toaster", () => {
	async function showToast() {
		toast("saved");
		flushSync();
		await new Promise((r) => setTimeout(r, 0));
		flushSync();
		return document.querySelector<HTMLElement>("[data-sonner-toaster]")!;
	}

	it("follows the dark class on <html>", async () => {
		document.documentElement.classList.add("dark");
		app = mount(Toaster, { target: document.body, props: {} });
		expect((await showToast()).dataset.sonnerTheme).toBe("dark");
	});

	it("uses light without the dark class, and a theme prop wins", async () => {
		app = mount(Toaster, { target: document.body, props: {} });
		expect((await showToast()).dataset.sonnerTheme).toBe("light");
		unmount(app);
		document.documentElement.classList.add("dark");
		app = mount(Toaster, { target: document.body, props: { theme: "light" } });
		expect((await showToast()).dataset.sonnerTheme).toBe("light");
	});

	it("colours toasts with the popover tokens", async () => {
		app = mount(Toaster, { target: document.body, props: {} });
		expect((await showToast()).getAttribute("style")).toContain("--normal-bg: var(--color-popover)");
	});
});

describe("small primitives", () => {
	it("Separator is decorative and horizontal by default", () => {
		app = mount(Separator, { target: document.body, props: {} });
		const el = document.querySelector<HTMLElement>("[data-slot=separator]")!;
		expect(el.dataset.orientation).toBe("horizontal");
	});

	it("Skeleton renders a pulsing block", () => {
		app = mount(Skeleton, { target: document.body, props: { class: "h-4" } });
		expect(document.querySelector("[data-slot=skeleton]")?.className).toContain("animate-pulse");
	});

	it("Switch and Checkbox render as buttons with their state", () => {
		app = mount(Switch, { target: document.body, props: { checked: true } });
		expect(document.querySelector<HTMLElement>("[data-slot=switch]")?.dataset.state).toBe("checked");
		unmount(app);
		app = mount(Checkbox, { target: document.body, props: { checked: false } });
		expect(document.querySelector<HTMLElement>("[data-slot=checkbox]")?.dataset.state).toBe("unchecked");
	});
});
