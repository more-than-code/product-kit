// Small page pieces, second batch (DD j0db): row-menu, row-action, page-header, sheet-resize.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import { menuOnWide, sheetItemLabel, itemName, type RowMenuItem } from "../lib/components/row-menu/index.js";
import RowFixture from "./RowFixture.svelte";
import PageHeaderFixture from "./PageHeaderFixture.svelte";
import ResizeFixture from "./ResizeFixture.svelte";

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

const wait = (ms = 0) => new Promise((r) => setTimeout(r, ms));

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) unmount(app);
	app = undefined;
	forcePhone(null);
	document.body.innerHTML = "";
	await wait(30);
});

describe("row menu helpers", () => {
	it("shows the wide button only when some item is not phone-only", () => {
		expect(menuOnWide([{ label: "Deploy", phoneOnly: true }])).toBe(false);
		expect(menuOnWide([{ label: "Deploy", phoneOnly: true }, "separator", { label: "Delete" }])).toBe(true);
	});

	it("drops the row's name in the phone sheet and names blocked items with their reason", () => {
		expect(sheetItemLabel("Deploy api", ["api"])).toBe("Deploy");
		expect(sheetItemLabel("Restart web on pi4", ["api", "web on pi4"])).toBe("Restart");
		expect(sheetItemLabel("Copy digest", ["api"])).toBe("Copy digest");
		expect(itemName({ label: "Start api", disabledReason: "No host" })).toBe("Start api. No host");
	});
});

describe("RowMenu on a wide screen", () => {
	it("opens a dropdown, runs the action after it closes, and never clicks the row", async () => {
		const onrow = vi.fn();
		const deploy = vi.fn();
		const items: RowMenuItem[] = [
			{ key: "deploy", label: "Deploy api", onselect: deploy },
			{ label: "Docs", href: "/docs/api" },
			"separator",
			{ key: "delete", label: "Delete api", destructive: true, onselect: vi.fn(), disabledReason: "In use" },
		];
		app = mount(RowFixture, { target: document.body, props: { items, onrow } });
		flushSync();
		const trigger = document.querySelector<HTMLButtonElement>("#menu-api")!;
		expect(trigger.getAttribute("aria-label")).toBe("More actions for api");
		expect(trigger.dataset.rowMenu).toBe("deploy Docs delete");
		trigger.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, pointerType: "mouse" }));
		flushSync();
		await tick();
		expect(onrow).not.toHaveBeenCalled();
		const menuItems = [...document.querySelectorAll('[data-slot="dropdown-menu-item"]')];
		expect(menuItems.map((e) => e.textContent?.trim())).toEqual(["Deploy api", "Docs", "Delete api. In use"]);
		expect(menuItems[1].tagName).toBe("A");
		expect(menuItems[1].getAttribute("href")).toBe("/docs/api");
		expect(menuItems[2].getAttribute("data-variant")).toBe("destructive");
		// The highlight is a token a product can set (--menu-highlight), falling back to --accent.
		expect(menuItems[0].className).toContain("focus:bg-[color:var(--menu-highlight,var(--accent))]");
		expect(menuItems[0].className).not.toMatch(/(^|\s)focus:bg-accent(\s|$)/);
		expect(menuItems[2].hasAttribute("data-disabled")).toBe(true);
		expect(document.querySelector('[data-slot="dropdown-menu-separator"]')).not.toBeNull();
		(menuItems[0] as HTMLElement).click();
		flushSync();
		expect(deploy).not.toHaveBeenCalled();
		await wait();
		expect(deploy).toHaveBeenCalledOnce();
		trigger.click();
		flushSync();
		expect(onrow).not.toHaveBeenCalled();
	});

	it("opens a newTab link item in a new tab, and other links in the same tab", async () => {
		const items: RowMenuItem[] = [
			{ key: "print", label: "Print", href: "/cvs/1/print", newTab: true },
			{ key: "docs", label: "Docs", href: "/docs/api" },
		];
		app = mount(RowFixture, { target: document.body, props: { items, onrow: vi.fn() } });
		flushSync();
		document.querySelector("#menu-api")!.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, pointerType: "mouse" }));
		flushSync();
		await tick();
		const print = document.querySelector('[data-menu-key="print"]')!;
		expect(print.getAttribute("target")).toBe("_blank");
		expect(print.getAttribute("rel")).toBe("noopener");
		expect(document.querySelector('[data-menu-key="docs"]')!.hasAttribute("target")).toBe(false);
	});

	const openMenu = async (trigger: Element) => {
		trigger.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, pointerType: "mouse" }));
		flushSync();
		await tick();
		expect(isOpen()).toBe(true);
	};
	const pointOutside = async (target: Element) => {
		// bits-ui's dismissable layer closes a mouse menu on the pointerdown itself, but starts listening
		// only a moment after opening (later on a slow runner), so press until it closes or time runs out.
		// The press must be cancelable, or bits-ui's preventDefault (the bug's path) is ignored. jsdom lays
		// nothing out, so it needs a point off the menu's (empty) box to count as outside.
		const at = { bubbles: true, cancelable: true, button: 0, clientX: 400, clientY: 400, pointerType: "mouse" };
		await vi.waitFor(
			() => {
				target.dispatchEvent(new PointerEvent("pointerdown", at));
				flushSync();
				expect(isOpen()).toBe(false);
			},
			{ timeout: 1500, interval: 50 },
		);
		// bits-ui gives the body its pointer events back on a short timer.
		await vi.waitFor(() => expect(document.body.style.pointerEvents).not.toBe("none"), { timeout: 1000 });
	};
	const isOpen = () => document.querySelector('[data-slot="dropdown-menu-content"]') !== null;

	// DD hb2z: without an id, RowMenu blanked bits-ui's trigger id, so every id-less outside target
	// matched the trigger and the menu never closed (and the page stayed unclickable).
	it("keeps a stable trigger id when the app passes none", () => {
		app = mount(RowFixture, { target: document.body, props: { items: [{ label: "Deploy api" }], onrow: vi.fn(), noId: true } });
		flushSync();
		const trigger = document.querySelector<HTMLButtonElement>('[data-row-menu]')!;
		expect(trigger.id).not.toBe("");
		const first = trigger.id;
		flushSync();
		expect(trigger.id).toBe(first);
	});

	for (const noId of [true, false]) {
		const name = noId ? "without an id" : "with an id";
		it(`closes on a pointer press outside, ${name}`, async () => {
			const outside = document.createElement("div");
			document.body.append(outside);
			app = mount(RowFixture, { target: document.body, props: { items: [{ label: "Deploy api", onselect: vi.fn() }], onrow: vi.fn(), noId } });
			flushSync();
			const trigger = document.querySelector('[data-row-menu]')!;
			await openMenu(trigger);
			await pointOutside(outside);
			expect(trigger.getAttribute("aria-expanded")).toBe("false");
			await openMenu(trigger);
			await pointOutside(document.body);
		});
	}

	it("still closes on Escape without an id", async () => {
		app = mount(RowFixture, { target: document.body, props: { items: [{ label: "Deploy api" }], onrow: vi.fn(), noId: true } });
		flushSync();
		await openMenu(document.querySelector('[data-row-menu]')!);
		await vi.waitFor(
			() => {
				document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
				flushSync();
				expect(isOpen()).toBe(false);
			},
			{ timeout: 1500, interval: 50 },
		);
	});

	it("hides the button from 640 px up when every item is phone-only", () => {
		app = mount(RowFixture, { target: document.body, props: { items: [{ label: "Deploy api", phoneOnly: true }], onrow: vi.fn() } });
		flushSync();
		expect(document.querySelector("#menu-api")!.className).toContain("sm:hidden");
	});
});

describe("RowMenu on a phone", () => {
	it("opens a bottom sheet titled with the row, and runs the action once the sheet has closed", async () => {
		forcePhone(true);
		const onrow = vi.fn();
		const deploy = vi.fn();
		const blocked = vi.fn();
		app = mount(RowFixture, {
			target: document.body,
			props: {
				onrow,
				items: [
					{ key: "deploy", label: "Deploy api", onselect: deploy },
					{ key: "start", label: "Start api", onselect: blocked, disabledReason: "No host" },
				],
			},
		});
		flushSync();
		const trigger = document.querySelector<HTMLButtonElement>("#menu-api")!;
		trigger.click();
		flushSync();
		await tick();
		expect(onrow).not.toHaveBeenCalled();
		const rows = [...document.querySelectorAll<HTMLButtonElement>("[data-menu-key]")];
		expect(rows.map((r) => r.textContent?.replace(/\s+/g, " ").trim())).toEqual(["Deploy", "Start No host"]);
		expect(rows[1].getAttribute("aria-label")).toBe("Start api. No host");
		rows[1].click();
		flushSync();
		expect(document.querySelector('[data-menu-key="deploy"]')).not.toBeNull();
		rows[0].click();
		flushSync();
		await wait(600);
		flushSync();
		expect(deploy).toHaveBeenCalledOnce();
		expect(blocked).not.toHaveBeenCalled();
	});
});

describe("RowMenu newTab on a phone", () => {
	it("opens a newTab link item in a new tab from the sheet", async () => {
		forcePhone(true);
		const items: RowMenuItem[] = [
			{ key: "open", label: "Open in new tab", href: "/library/1/file", newTab: true },
			{ key: "docs", label: "Docs", href: "/docs/api" },
		];
		app = mount(RowFixture, { target: document.body, props: { items, onrow: vi.fn() } });
		flushSync();
		document.querySelector<HTMLButtonElement>("#menu-api")!.click();
		flushSync();
		await tick();
		const open = document.querySelector('a[data-menu-key="open"]')!;
		expect(open.getAttribute("target")).toBe("_blank");
		expect(open.getAttribute("rel")).toBe("noopener");
		expect(document.querySelector('a[data-menu-key="docs"]')!.hasAttribute("target")).toBe(false);
	});
});

describe("RowAction", () => {
	it("runs its action without clicking the row, with the label as its name", () => {
		const onrow = vi.fn();
		const onaction = vi.fn();
		app = mount(RowFixture, { target: document.body, props: { items: [], onrow, onaction } });
		const button = document.querySelector<HTMLButtonElement>('button[aria-label="Edit api"]')!;
		button.click();
		expect(onaction).toHaveBeenCalledOnce();
		expect(onrow).not.toHaveBeenCalled();
	});

	it("stays focusable when blocked and says why", () => {
		const onrow = vi.fn();
		const onaction = vi.fn();
		app = mount(RowFixture, { target: document.body, props: { items: [], onrow, onaction, blockedReason: "Read only" } });
		const button = document.querySelector<HTMLButtonElement>('button[aria-label="Edit api"]')!;
		expect(button.disabled).toBe(false);
		expect(button.getAttribute("aria-disabled")).toBe("true");
		expect(document.getElementById(button.getAttribute("aria-describedby")!)?.textContent).toBe("Read only");
		button.click();
		expect(onaction).not.toHaveBeenCalled();
		expect(onrow).not.toHaveBeenCalled();
	});

	it("is a link with href", () => {
		app = mount(RowFixture, { target: document.body, props: { items: [], onrow: vi.fn(), href: "/hosts/1/edit" } });
		const link = document.querySelector<HTMLAnchorElement>('a[aria-label="Edit api"]')!;
		expect(link.getAttribute("href")).toBe("/hosts/1/edit");
	});
});

describe("PageHeader", () => {
	it("renders the title, subtitle, count and every slot", () => {
		app = mount(PageHeaderFixture, { target: document.body });
		const header = document.querySelector('[data-slot="page-header"]')!;
		const h1 = header.querySelector("h1")!;
		expect(h1.id).toBe("h");
		expect(h1.textContent).toBe("Defects");
		expect(h1.className).toContain("font-semibold");
		expect(header.querySelector("nav")?.textContent).toBe("Home");
		expect(h1.nextElementSibling?.getAttribute("aria-label")).toBe("About Defects");
		expect(header.textContent).toContain("Everything open");
		expect(header.querySelector('[data-slot="page-header-meta"]')?.textContent).toBe("42 defects");
		expect([...header.querySelectorAll("button")].map((b) => b.textContent)).toContain("New defect");
		expect(header.querySelector("input[aria-label='Search']")).not.toBeNull();
	});
});

describe("SheetResize", () => {
	const key = (el: Element, k: string, shiftKey = false) => el.dispatchEvent(new KeyboardEvent("keydown", { key: k, shiftKey, bubbles: true }));

	it("resizes with the arrow keys within min and max, and commits each change", () => {
		const oncommit = vi.fn();
		app = mount(ResizeFixture, { target: document.body, props: { oncommit, max: 700 } });
		const handle = document.querySelector('[role="separator"]')!;
		expect(handle.getAttribute("aria-label")).toBe("Resize job drawer");
		expect(handle.className).toContain("max-md:hidden");
		key(handle, "ArrowLeft");
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("620");
		key(handle, "ArrowLeft", true);
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("700");
		key(handle, "ArrowRight", true);
		key(handle, "Home");
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("420");
		expect(oncommit.mock.calls.map((c) => c[0])).toEqual([620, 700, 620, 420]);
		key(handle, "a");
		expect(oncommit).toHaveBeenCalledTimes(4);
	});

	it("takes the product's key steps, and End gives the widest width", () => {
		const oncommit = vi.fn();
		app = mount(ResizeFixture, { target: document.body, props: { oncommit, max: 900, step: 16, largeStep: 64 } });
		const handle = document.querySelector('[role="separator"]')!;
		key(handle, "ArrowLeft");
		key(handle, "ArrowLeft", true);
		key(handle, "ArrowRight");
		key(handle, "End");
		flushSync();
		expect(oncommit.mock.calls.map((c) => c[0])).toEqual([616, 680, 664, 900]);
		expect(document.querySelector("output")?.textContent).toBe("900");
	});

	it("calls onreset on a double-click, and does nothing without it", () => {
		const onreset = vi.fn();
		app = mount(ResizeFixture, { target: document.body, props: { onreset } });
		const handle = document.querySelector('[role="separator"]')!;
		handle.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
		expect(onreset).toHaveBeenCalledTimes(1);
		unmount(app);
		document.body.innerHTML = "";
		const oncommit = vi.fn();
		app = mount(ResizeFixture, { target: document.body, props: { oncommit } });
		document.querySelector('[role="separator"]')!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("600");
		expect(oncommit).not.toHaveBeenCalled();
	});

	it("follows a pointer drag and commits once at the end", () => {
		const oncommit = vi.fn();
		Object.defineProperty(window, "innerWidth", { configurable: true, value: 1400 });
		app = mount(ResizeFixture, { target: document.body, props: { oncommit } });
		const handle = document.querySelector('[role="separator"]')!;
		handle.dispatchEvent(new PointerEvent("pointerdown", { button: 0, pointerId: 1, bubbles: true }));
		handle.dispatchEvent(new PointerEvent("pointermove", { clientX: 600, pointerId: 1, bubbles: true }));
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("800");
		handle.dispatchEvent(new PointerEvent("pointermove", { clientX: 10, pointerId: 1, bubbles: true }));
		handle.dispatchEvent(new PointerEvent("pointerup", { pointerId: 1, bubbles: true }));
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("1352");
		expect(oncommit.mock.calls).toEqual([[1352]]);
	});

	it("sets aria-valuemax to max, or to the window less 48 px and follows a window resize", () => {
		app = mount(ResizeFixture, { target: document.body, props: { max: 700 } });
		expect(document.querySelector('[role="separator"]')!.getAttribute("aria-valuemax")).toBe("700");
		unmount(app);
		document.body.innerHTML = "";
		Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
		app = mount(ResizeFixture, { target: document.body });
		const handle = document.querySelector('[role="separator"]')!;
		flushSync();
		expect(handle.getAttribute("aria-valuemax")).toBe("1232");
		Object.defineProperty(window, "innerWidth", { configurable: true, value: 1000 });
		window.dispatchEvent(new Event("resize"));
		flushSync();
		expect(handle.getAttribute("aria-valuemax")).toBe("952");
	});

	it("ends the drag when the pointer capture is lost without a pointerup", () => {
		const oncommit = vi.fn();
		Object.defineProperty(window, "innerWidth", { configurable: true, value: 1400 });
		app = mount(ResizeFixture, { target: document.body, props: { oncommit } });
		const handle = document.querySelector('[role="separator"]')!;
		handle.dispatchEvent(new PointerEvent("pointerdown", { button: 0, pointerId: 1, bubbles: true }));
		handle.dispatchEvent(new PointerEvent("pointermove", { clientX: 600, pointerId: 1, bubbles: true }));
		flushSync();
		expect(handle.className).toContain("bg-ring/60");
		handle.dispatchEvent(new PointerEvent("lostpointercapture", { pointerId: 1, bubbles: true }));
		flushSync();
		expect(oncommit.mock.calls).toEqual([[800]]);
		expect(handle.className).not.toMatch(/(^| )bg-ring\/60/);
		handle.dispatchEvent(new PointerEvent("pointermove", { clientX: 900, pointerId: 1, bubbles: true }));
		handle.dispatchEvent(new PointerEvent("pointerup", { pointerId: 1, bubbles: true }));
		flushSync();
		expect(document.querySelector("output")?.textContent).toBe("800");
		expect(oncommit).toHaveBeenCalledTimes(1);
	});
});
