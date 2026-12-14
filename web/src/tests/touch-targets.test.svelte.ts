import { mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import BriefedPrimitivesFixture from "./BriefedPrimitivesFixture.svelte";
import NotificationsBellFixture from "./NotificationsBellFixture.svelte";
import { forcePhone } from "../lib/index.js";
import { buttonVariants } from "../lib/components/button/index.js";

// Below 640 px (Tailwind `max-sm`) every kit button is at least 44 x 44 px; desktop sizes stay.
// jsdom has no layout, so these check the classes; the PR records the sizes measured in a browser.

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const tick = () => new Promise((r) => setTimeout(r, 0));
const classes = (el: Element | null) => (el?.getAttribute("class") ?? "").split(/\s+/);

describe("Button phone touch targets", () => {
	it("gives every size a 44 px minimum below 640 px", () => {
		for (const size of ["default", "xs", "sm", "lg"] as const) {
			const c = buttonVariants({ size }).split(/\s+/);
			expect(c, size).toContain("max-sm:min-h-11");
			expect(c, size).toContain("max-sm:min-w-11");
		}
	});

	it("makes every icon size 44 x 44 below 640 px and keeps its desktop size", () => {
		const desktop = { icon: "size-8", "icon-xs": "size-6", "icon-sm": "size-7", "icon-lg": "size-9" } as const;
		for (const [size, wide] of Object.entries(desktop)) {
			const c = buttonVariants({ size: size as keyof typeof desktop }).split(/\s+/);
			expect(c, size).toContain("max-sm:size-11");
			expect(c, size).toContain(wide);
		}
	});
});

describe("Small close and clear buttons", () => {
	it("dialog close is 44 x 44 below 640 px", async () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: { dialogOpen: true } });
		await tick();
		const close = document.querySelector("[data-slot=dialog-content] > [data-slot=dialog-close]");
		expect(classes(close)).toContain("max-sm:size-11");
		expect(classes(close)).toContain("size-7");
	});

	it("input-group icon button is 44 x 44 and its group 44 px tall below 640 px", async () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: {} });
		await tick();
		const group = document.querySelector("[data-testid=search-group]");
		const clear = group!.querySelector("button[aria-label=Clear]");
		expect(classes(clear)).toContain("max-sm:size-11");
		expect(classes(clear)).toContain("size-6");
		expect(classes(group)).toContain("max-sm:min-h-11");
		expect(classes(clear!.parentElement)).toContain("max-sm:has-[>button]:py-0");
	});
});

describe("Notifications bell trigger", () => {
	it("is 44 x 44 below 640 px and on the phone sheet", async () => {
		app = mount(NotificationsBellFixture, { target: document.body, props: { rows: [], open: false } });
		await tick();
		expect(classes(document.querySelector("[data-slot=notifications-bell]"))).toContain("max-sm:size-11");
		unmount(app);
		forcePhone(true);
		try {
			app = mount(NotificationsBellFixture, { target: document.body, props: { rows: [], open: false } });
			await tick();
			expect(classes(document.querySelector("[data-slot=notifications-bell]"))).toContain("size-11");
		} finally {
			forcePhone(null);
		}
	});
});
