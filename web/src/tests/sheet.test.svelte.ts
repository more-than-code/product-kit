// Sheet behaviours products rely on (DD ytho; Deploybot's image drawer and drawer resize handle).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import SheetFixture from "./SheetFixture.svelte";

const wait = (ms = 0) => new Promise((r) => setTimeout(r, ms));

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	await wait(30);
});

describe("Sheet", () => {
	it("passes Root's other props to bits-ui Dialog.Root: onOpenChangeComplete runs once the sheet has closed", async () => {
		const onOpenChangeComplete = vi.fn();
		const props = $state({ open: true, onOpenChangeComplete });
		app = mount(SheetFixture, { target: document.body, props });
		flushSync();
		await tick();
		expect(onOpenChangeComplete).not.toHaveBeenCalled();
		props.open = false;
		flushSync();
		await vi.waitFor(() => expect(onOpenChangeComplete).toHaveBeenCalledWith(false));
		expect(document.querySelector("[data-slot=sheet-content]")).toBeNull();
	});

	// The order keeps a resize handle last in tab order, so focus still opens on the first control.
	// (jsdom has no layout, so bits-ui's focus trap finds nothing tabbable; the order is what is pinned.)
	it("renders the after snippet last in the content, after the close button", async () => {
		app = mount(SheetFixture, { target: document.body, props: { open: true } });
		flushSync();
		await tick();
		const content = document.querySelector<HTMLElement>("[data-slot=sheet-content]")!;
		const close = content.querySelector("[data-slot=sheet-close]")!;
		const after = content.querySelector("[data-testid=after]")!;
		expect(content.lastElementChild).toBe(after);
		expect(close.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
		expect(content.querySelector("[data-testid=first]")!.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});
});
