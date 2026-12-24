// What the page actions rule sends people to: a section's header and the form dialog (DD lhzh), and
// the two layout fixes under them (r94v PageHeader, qmej dialog height). jsdom has no layout, so
// those two are held here by their classes; the PR has the browser measurements.
import { createRawSnippet, flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PageHeader } from "../lib/components/page-header/index.js";
import { Confirm } from "../lib/components/confirm/index.js";
import FormDialogFixture from "./FormDialogFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const settled = async () => {
	flushSync();
	await tick();
	await new Promise((r) => setTimeout(r, 30));
	flushSync();
};
const dialog = () => document.querySelector<HTMLElement>("[role=dialog]");
const trigger = () => document.querySelector<HTMLButtonElement>("[data-slot=dialog-trigger]")!;
const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!;

describe("PageHeader", () => {
	it("is an h1 by default and a section's h2 at level 2", () => {
		app = mount(PageHeader, { target: document.body, props: { title: "Members" } });
		expect(document.querySelector("h1")?.className).toContain("text-2xl");
		unmount(app);
		app = mount(PageHeader, { target: document.body, props: { title: "Invites", level: 2, headingId: "invites" } });
		expect(document.querySelector("h1")).toBeNull();
		expect(document.querySelector("h2#invites")?.className).toContain("text-base");
	});

	it("lets the title block shrink beside the actions from 640 px", () => {
		app = mount(PageHeader, { target: document.body, props: { title: "Catalog", subtitle: "Long" } });
		expect(document.querySelector("h1")!.parentElement!.parentElement!.className).toContain("sm:flex-[1_1_16rem]");
	});
});

describe("Confirm", () => {
	it("scrolls the message and details between the title and the buttons, at every width", async () => {
		const details = createRawSnippet(() => ({ render: () => "<input aria-label='Name' />" }));
		app = mount(Confirm, { target: document.body, props: { open: true, title: "Remove?", message: "It goes.", confirmLabel: "Yes, remove", details, onconfirm: () => {} } });
		await settled();
		const el = document.querySelector<HTMLElement>("[role=alertdialog]")!;
		expect(el.className).toMatch(/(^| )max-h-\[calc\(100dvh-2rem\)\]/);
		const body = el.querySelector("[data-slot=confirm-body]")!;
		expect(body.className).toContain("overflow-y-auto");
		expect(body.textContent).toContain("It goes.");
		expect(body.querySelector("input")).not.toBeNull();
		expect(body.textContent).not.toContain("Remove?");
		expect(body.querySelector("button")).toBeNull();
		expect(document.getElementById(el.getAttribute("aria-describedby")!)?.textContent).toBe("It goes.");
	});

	// jsdom has no layout, so this checks the classes; the widths were measured in Chromium (DD 8429).
	it("lets one long unbroken name wrap in the title, the message and a label", async () => {
		const details = createRawSnippet(() => ({ render: () => "<label>Type a_long_name to confirm</label>" }));
		app = mount(Confirm, { target: document.body, props: { open: true, title: "Delete a_long_name?", message: "a_long_name goes.", confirmLabel: "Yes, delete", details, onconfirm: () => {} } });
		await settled();
		expect([...document.querySelector("[data-slot=alert-dialog-title]")!.classList]).toContain("wrap-anywhere");
		const body = [...document.querySelector("[data-slot=confirm-body]")!.classList];
		expect(body).toEqual(expect.arrayContaining(["grid-cols-1", "break-words", "[&_label]:wrap-anywhere"]));
	});
});

describe("FormDialog", () => {
	it("opens from its button, closes on success and returns focus to the button", async () => {
		const onCloseComplete = vi.fn();
		app = mount(FormDialogFixture, { target: document.body, props: { onCloseComplete } });
		expect(dialog()).toBeNull();
		flushSync();
		trigger().click();
		await settled();
		expect(dialog()?.textContent).toContain("Add a member");
		expect(dialog()?.textContent).toContain("They need an account first.");
		button("Add").click();
		await settled();
		expect(dialog()).toBeNull();
		expect(document.activeElement).toBe(trigger());
		expect(onCloseComplete).toHaveBeenCalledOnce();
	});

	it("stays open on a failure, keeps the form, and closes on Cancel", async () => {
		app = mount(FormDialogFixture, { target: document.body, props: { result: "failure" } });
		flushSync();
		trigger().click();
		await settled();
		dialog()!.querySelector("input")!.value = "a@b.c";
		button("Add").click();
		await settled();
		expect(dialog()?.querySelector("input")?.value).toBe("a@b.c");
		button("Cancel").click();
		await settled();
		expect(dialog()).toBeNull();
	});

	it("opens on a new failure, and a dismissed one stays closed", async () => {
		const props = $state({ open: false, failed: true });
		app = mount(FormDialogFixture, { target: document.body, props });
		await settled();
		expect(dialog()).not.toBeNull();
		button("Cancel").click();
		await settled();
		expect(dialog()).toBeNull();
		props.failed = false;
		await settled();
		expect(dialog()).toBeNull();
		props.failed = true;
		await settled();
		expect(dialog()).not.toBeNull();
	});

	it("uses the product's id, or one of its own", () => {
		app = mount(FormDialogFixture, { target: document.body, props: { id: "add-member" } });
		expect(trigger().id).toBe("add-member");
		unmount(app);
		app = mount(FormDialogFixture, { target: document.body });
		expect(trigger().id).not.toBe("");
	});
});
