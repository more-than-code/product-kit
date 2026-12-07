import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import BriefedPrimitivesFixture from "./BriefedPrimitivesFixture.svelte";
import { Textarea } from "../lib/components/textarea/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("Dialog", () => {
	it("renders title, description and a labelled close button when open", async () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: { dialogOpen: true } });
		await tick();
		const content = document.querySelector<HTMLElement>("[data-slot=dialog-content]")!;
		expect(content.getAttribute("role")).toBe("dialog");
		expect(content.querySelector("[data-slot=dialog-title]")?.textContent).toBe("Rename CV");
		expect(content.querySelector("[data-slot=dialog-description]")?.textContent).toContain("find later");
		expect(content.querySelector("[data-slot=dialog-close] .sr-only")?.textContent).toBe("Close");
		expect(document.querySelector("[data-slot=dialog-overlay]")).not.toBeNull();
	});

	it("leaves out the corner close button when showCloseButton is false", async () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: { dialogOpen: true, showCloseButton: false } });
		await tick();
		expect(document.querySelector("[data-slot=dialog-content] > [data-slot=dialog-close]")).toBeNull();
	});

	it("closes from the footer's Close button", async () => {
		const props = $state({ dialogOpen: true });
		app = mount(BriefedPrimitivesFixture, { target: document.body, props });
		await tick();
		const footerClose = [...document.querySelectorAll<HTMLButtonElement>("[data-slot=dialog-footer] button")].find(
			(b) => b.textContent === "Close",
		)!;
		footerClose.click();
		flushSync();
		await tick();
		expect(props.dialogOpen).toBe(false);
	});

	it("renders nothing while closed", async () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: {} });
		await tick();
		expect(document.querySelector("[data-slot=dialog-content]")).toBeNull();
	});
});

describe("Textarea", () => {
	it("binds its value and keeps the slot", () => {
		app = mount(Textarea, { target: document.body, props: { value: "hello" } });
		const el = document.querySelector("textarea")!;
		expect(el.value).toBe("hello");
		expect(el.dataset.slot).toBe("textarea");
	});
});

describe("InputGroup", () => {
	it("focuses the input when its addon is clicked", () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: {} });
		document.querySelector<HTMLElement>("[data-testid=addon]")!.click();
		expect(document.activeElement).toBe(document.querySelector("input[placeholder=handle]"));
	});

	it("does not steal focus when a button in an addon is clicked", () => {
		app = mount(BriefedPrimitivesFixture, { target: document.body, props: {} });
		const go = [...document.querySelectorAll("button")].find((b) => b.textContent === "Go")!;
		expect(go.getAttribute("type")).toBe("button");
		go.click();
		expect(document.activeElement).not.toBe(document.querySelector("input[placeholder=handle]"));
	});

	it("marks its controls and binds the textarea", () => {
		const props = $state({ note: "" });
		app = mount(BriefedPrimitivesFixture, { target: document.body, props });
		const area = document.querySelector<HTMLTextAreaElement>("textarea[placeholder=note]")!;
		expect(area.dataset.slot).toBe("input-group-control");
		area.value = "typed";
		area.dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
		expect(props.note).toBe("typed");
	});
});

describe("RadioGroup", () => {
	it("checks the bound item and changes value on click", () => {
		const props = $state({ choice: "a" });
		app = mount(BriefedPrimitivesFixture, { target: document.body, props });
		const [a, b] = document.querySelectorAll<HTMLElement>("[data-slot=radio-group-item]");
		expect(a.dataset.state).toBe("checked");
		expect(b.getAttribute("role")).toBe("radio");
		b.click();
		flushSync();
		expect(props.choice).toBe("b");
		expect(b.dataset.state).toBe("checked");
	});
});

describe("Collapsible", () => {
	it("opens from its trigger", async () => {
		const props = $state({ expanded: false });
		app = mount(BriefedPrimitivesFixture, { target: document.body, props });
		const trigger = document.querySelector<HTMLElement>("[data-slot=collapsible-trigger]")!;
		expect(trigger.getAttribute("aria-expanded")).toBe("false");
		trigger.click();
		flushSync();
		await tick();
		expect(props.expanded).toBe(true);
		expect(trigger.getAttribute("aria-expanded")).toBe("true");
		const content = document.querySelector<HTMLElement>("[data-slot=collapsible-content]")!;
		expect(content.dataset.state).toBe("open");
		expect(content.textContent).toContain("Hidden detail");
	});
});
