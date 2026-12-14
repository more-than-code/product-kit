// Notifications bell (Product Kit fn94): NotificationsBell and bellLabel.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import { bellLabel, type BellRow } from "../lib/components/notifications-bell/index.js";
import NotificationsBellFixture from "./NotificationsBellFixture.svelte";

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

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	forcePhone(null);
	document.body.innerHTML = "";
});

const wait = () => new Promise((r) => setTimeout(r, 0));
// The popover moves focus inside on the next frame after it opens: let that happen first.
const frame = () => new Promise((r) => requestAnimationFrame(() => r(undefined)));
const q = <T extends HTMLElement = HTMLElement>(s: string) => document.querySelector<T>(s);
const trigger = () => q<HTMLButtonElement>("[data-slot=notifications-bell]")!;
const markAll = () => q<HTMLButtonElement>("[data-bell-mark-all]");
const rowKeys = () => [...document.querySelectorAll("[data-notification]")].map((a) => a.getAttribute("data-notification"));

const ROWS: BellRow[] = [
	{ key: "p1", title: "Host pi4 is offline", detail: "Since 10:02", href: "/hosts/pi4", unread: true, urgent: true, time: "open 25 min", timeTitle: "14 Dec 10:02", at: "2026-12-14T10:02:00Z" },
	{ key: "r1", title: "Deploybot v0.2.57 is out", href: "/whats-new#v0.2.57", unread: true, time: "24 Nov" },
	{ key: "d1", title: "Deploy finished", detail: "api", href: "/deploys/1", unread: false },
];

function render(props: Record<string, unknown>) {
	app = mount(NotificationsBellFixture, { target: document.body, props: props as never });
	flushSync();
}

describe("bellLabel", () => {
	it("names the unread and urgent counts", () => {
		expect(bellLabel(0)).toBe("Notifications");
		expect(bellLabel(3)).toBe("Notifications, 3 unread");
		expect(bellLabel(3, 1)).toBe("Notifications, 3 unread, 1 need action");
	});
});

describe("NotificationsBell", () => {
	it("shows the loading line, the empty line, and the rows in the given order", () => {
		render({ rows: null });
		expect(q("[data-bell-loading]")?.textContent).toBe("Loading…");
		unmount(app!);
		document.body.innerHTML = "";

		render({ rows: [] });
		expect(q("[data-bell-empty]")?.textContent).toBe("Nothing new.");
		expect(q("[data-bell-loading]")).toBeNull();
		unmount(app!);
		document.body.innerHTML = "";

		render({ rows: ROWS });
		expect(rowKeys()).toEqual(["p1", "r1", "d1"]);
		const first = q("[data-notification=p1]")!;
		expect(first.getAttribute("href")).toBe("/hosts/pi4");
		expect(first.querySelector("time")?.getAttribute("datetime")).toBe("2026-12-14T10:02:00Z");
		expect(first.querySelector("time")?.getAttribute("title")).toBe("14 Dec 10:02");
		expect(first.querySelector("[data-testid=icon-p1]")).not.toBeNull();
		expect(q("[data-notification=d1]")!.className).toContain("text-muted-foreground");
	});

	it("shows a load error instead of Loading, and above a kept list", () => {
		render({ rows: null, loadError: "Could not load notifications." });
		expect(q("[data-load-error]")?.textContent).toBe("Could not load notifications.");
		expect(q("[data-bell-loading]")).toBeNull();
		unmount(app!);
		document.body.innerHTML = "";

		render({ rows: ROWS, loadError: "Could not load notifications.", markError: "Could not mark them read." });
		const error = q("[data-load-error]")!;
		expect(error.compareDocumentPosition(q("[data-notification=p1]")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
		expect(q("[data-mark-error]")?.textContent).toBe("Could not mark them read.");
	});

	it("sets the dot and the trigger's name from unread and urgent rows", () => {
		render({ rows: [ROWS[2]], open: false });
		expect(trigger().querySelector("[data-bell-dot]")).toBeNull();
		expect(trigger().getAttribute("aria-label")).toBe("Notifications");
		unmount(app!);

		render({ rows: [ROWS[1], ROWS[2]], open: false });
		let dot = trigger().querySelector("[data-bell-dot]")!;
		expect(dot.getAttribute("class")).toContain("bg-primary");
		expect(dot.getAttribute("aria-hidden")).toBe("true");
		expect(trigger().getAttribute("aria-label")).toBe("Notifications, 1 unread");
		unmount(app!);

		render({ rows: ROWS, open: false });
		dot = trigger().querySelector("[data-bell-dot]")!;
		expect(dot.getAttribute("class")).toContain("bg-destructive");
		expect(trigger().getAttribute("aria-label")).toBe("Notifications, 2 unread, 1 need action");
		unmount(app!);

		// An urgent row that was read no longer turns the dot red.
		render({ rows: [{ ...ROWS[0], unread: false }, ROWS[1]], open: false, unread: 7, label: (u: number, n: number) => `Bell ${u}/${n}` });
		expect(trigger().querySelector("[data-bell-dot]")!.getAttribute("class")).toContain("bg-primary");
		expect(trigger().getAttribute("aria-label")).toBe("Bell 7/0");
	});

	it("calls onopen once and closes on a plain click; leaves a modified click to the browser", async () => {
		const onopen = vi.fn();
		const onOpenChange = vi.fn();
		render({ rows: ROWS, onopen, onOpenChange });
		const link = q("[data-notification=r1]")!;
		for (const init of [{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { button: 1 }]) {
			const event = new MouseEvent("click", { bubbles: true, cancelable: true, ...init });
			link.dispatchEvent(event);
			expect(event.defaultPrevented).toBe(false);
		}
		expect(onopen).not.toHaveBeenCalled();
		const plain = new MouseEvent("click", { bubbles: true, cancelable: true, button: 0 });
		link.dispatchEvent(plain);
		flushSync();
		await wait();
		expect(plain.defaultPrevented).toBe(true);
		expect(onopen).toHaveBeenCalledTimes(1);
		expect(onopen.mock.calls[0][0].key).toBe("r1");
		expect(onOpenChange).toHaveBeenCalledWith(false);
		expect(q("[data-notification=r1]")).toBeNull();
	});

	it("follows the link without onopen, and still closes", async () => {
		const onOpenChange = vi.fn();
		render({ rows: ROWS, onOpenChange });
		const plain = new MouseEvent("click", { bubbles: true, cancelable: true, button: 0 });
		q("[data-notification=r1]")!.dispatchEvent(plain);
		flushSync();
		await wait();
		expect(plain.defaultPrevented).toBe(false);
		expect(onOpenChange).toHaveBeenCalledWith(false);
	});

	it("hides Mark all read with no rows or no handler, disables it while marking or with nothing unread", () => {
		render({ rows: [], onmarkall: () => {} });
		expect(markAll()).toBeNull();
		unmount(app!);
		render({ rows: ROWS });
		expect(markAll()).toBeNull();
		unmount(app!);
		render({ rows: ROWS, onmarkall: () => {}, marking: true });
		expect(markAll()!.disabled).toBe(true);
		unmount(app!);
		render({ rows: [ROWS[2]], onmarkall: () => {} });
		expect(markAll()!.disabled).toBe(true);
		unmount(app!);
		render({ rows: ROWS, onmarkall: () => {} });
		expect(markAll()!.disabled).toBe(false);
		expect(markAll()!.textContent?.trim()).toBe("Mark all read");
	});

	it("moves focus to the title when Mark all read disables itself", async () => {
		const props = $state<Record<string, unknown>>({ rows: ROWS });
		props.onmarkall = async () => {
			props.rows = ROWS.map((row) => ({ ...row, unread: false }));
		};
		app = mount(NotificationsBellFixture, { target: document.body, props: props as never });
		flushSync();
		const button = markAll()!;
		button.focus();
		button.click();
		await wait();
		await tick();
		flushSync();
		expect(markAll()!.disabled).toBe(true);
		expect(document.activeElement?.getAttribute("data-slot")).toBe("popover-title");
		expect(document.activeElement?.textContent).toBe("Notifications");
	});

	// While `marking` disables the focused button, a browser drops focus without moving it to another
	// element: bits-ui's focus scope then puts it on the popover's container, or it stays on the page.
	// jsdom keeps focus on a disabled button, so these tests move it the way a browser does.
	function dropFocus(to: "container" | "page") {
		q("[data-slot=popover-content]")!.focus();
		if (to === "page") {
			Object.defineProperty(document, "activeElement", { configurable: true, get: () => document.body });
			document.addEventListener("focusin", () => delete (document as { activeElement?: unknown }).activeElement, { once: true, capture: true });
		}
	}

	function renderMarking(after: Record<string, unknown>, to: "container" | "page") {
		const props = $state<Record<string, unknown>>({ rows: ROWS });
		props.onmarkall = async () => {
			props.marking = true;
			flushSync();
			dropFocus(to);
			await wait();
			props.marking = false;
			Object.assign(props, after);
		};
		app = mount(NotificationsBellFixture, { target: document.body, props: props as never });
		flushSync();
	}

	async function clickMarkAll() {
		await frame();
		markAll()!.focus();
		markAll()!.click();
		await wait();
		await wait();
		flushSync();
	}

	for (const to of ["container", "page"] as const) {
		it(`puts focus back on Mark all read when a failed mark enables it again, focus dropped to the ${to} (p7d9)`, async () => {
			renderMarking({ markError: "Could not mark as read." }, to);
			await clickMarkAll();
			expect(q("[data-mark-error]")?.textContent).toBe("Could not mark as read.");
			expect(markAll()!.disabled).toBe(false);
			expect(document.activeElement).toBe(markAll());
		});

		it(`moves focus to the title when nothing is left unread, focus dropped to the ${to}`, async () => {
			renderMarking({ rows: ROWS.map((row) => ({ ...row, unread: false })) }, to);
			await clickMarkAll();
			expect(markAll()!.disabled).toBe(true);
			expect(document.activeElement?.getAttribute("data-slot")).toBe("popover-title");
		});
	}

	it("leaves focus alone when the person moved it to a row while marking", async () => {
		const props = $state<Record<string, unknown>>({ rows: ROWS });
		props.onmarkall = async () => {
			q<HTMLAnchorElement>("[data-notification=d1]")!.focus();
			await wait();
			props.markError = "Could not mark as read.";
		};
		app = mount(NotificationsBellFixture, { target: document.body, props: props as never });
		flushSync();
		await clickMarkAll();
		expect(document.activeElement?.getAttribute("data-notification")).toBe("d1");
	});

	it("does not leak a rejected onmarkall as an unhandled rejection", async () => {
		const onmarkall = vi.fn(() => Promise.reject(new Error("offline")));
		const unhandled = vi.fn();
		process.on("unhandledRejection", unhandled);
		try {
			render({ rows: ROWS, onmarkall, markError: "Could not mark them read." });
			markAll()!.click();
			await wait();
			await wait();
			expect(onmarkall).toHaveBeenCalledTimes(1);
			expect(unhandled).not.toHaveBeenCalled();
			expect(markAll()!.disabled).toBe(false);
		} finally {
			process.off("unhandledRejection", unhandled);
		}
	});

	it("renders the bottom sheet on a phone, with Mark all read in its header and the sheet footer", () => {
		forcePhone(true);
		render({ rows: ROWS, onmarkall: () => {} });
		const sheet = q("[data-phone-sheet]")!;
		expect(sheet).not.toBeNull();
		expect(sheet.querySelector("[data-slot=sheet-header] [data-bell-mark-all]")).not.toBeNull();
		expect(q("[data-testid=footer-sheet]")).not.toBeNull();
		expect(q("[data-testid=footer-popover]")).toBeNull();
		expect(q("[data-notification=p1]")!.className).toContain("min-h-14");
		expect(trigger().getAttribute("class")).toContain("size-11");
	});

	it("uses the popover footer on wide screens", () => {
		render({ rows: ROWS });
		expect(q("[data-testid=footer-popover]")).not.toBeNull();
		expect(q("[data-phone-sheet]")).toBeNull();
	});

	it("reads Unread: and the urgent prefix to a screen reader; the dots are hidden", () => {
		render({ rows: ROWS, urgentPrefix: "Needs you:" });
		const urgent = q("[data-notification=p1]")!;
		const words = [...urgent.querySelectorAll(".sr-only")].map((s) => s.textContent);
		expect(words).toEqual(["Unread:", "Needs you:"]);
		expect(urgent.querySelector("[data-row-dot]")!.getAttribute("aria-hidden")).toBe("true");
		expect([...q("[data-notification=d1]")!.querySelectorAll(".sr-only")]).toHaveLength(0);
	});
});
