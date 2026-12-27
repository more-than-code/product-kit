// What a connected app may save without asking (Product Kit 5y33): ApprovalChoices, ApprovalSwitches' locked row and
// form field, and ApprovalCard's line to Settings.
import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApprovalChoices, ApprovalSwitches, withoutAsking } from "../lib/components/approval/index.js";
import ApprovalFixture from "./ApprovalFixture.svelte";

let app: Record<string, unknown> | undefined;
let form: HTMLFormElement;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const control = (kind: string) => q<HTMLButtonElement>(`[data-kind=${kind}] [role=switch]`);
const now = () => q("[data-slot=approval-choices-now]")!.textContent!.trim();

function show<P extends Record<string, unknown>>(component: Component<any>, initial: P): P {
	const props = $state(initial);
	form = document.body.appendChild(document.createElement("form"));
	app = mount(component, { target: form, props });
	flushSync();
	return props;
}

const items = [
	{ kind: "library", label: "Library notes and files" },
	{ kind: "cvs", label: "CVs and cover letters" },
	{ kind: "creates", label: "New records", hint: "Save at once today" },
	{ kind: "always", label: "Deleting and sharing", locked: true },
];
const start = { library: true, cvs: true, creates: false };
const hostile = '<img src=x onerror=alert(1)> [click](https://evil.example)';

describe("withoutAsking", () => {
	it("lists only what is off, has a switch and is shown", () => {
		expect(withoutAsking(items, start)).toEqual(["creates"]);
		expect(withoutAsking(items, {})).toEqual([]);
		expect(withoutAsking(items, { library: false, always: false, surveys: false })).toEqual(["library"]);
	});
});

describe("ApprovalChoices", () => {
	it("starts closed and says how it stands now, naming what does not ask", () => {
		const props = show(ApprovalChoices, { items, values: start as Record<string, boolean>, onchange: () => {} });
		expect(q<HTMLDetailsElement>("details")!.open).toBe(false);
		expect(q("summary")!.textContent).toContain("Changes it makes");
		expect(now()).toBe("It asks you first, except for: New records");
		props.values = { library: false, cvs: true, creates: false };
		flushSync();
		expect(now()).toBe("It asks you first, except for: Library notes and files, New records");
		props.values = {};
		flushSync();
		expect(now()).toBe("It asks you first");
	});

	it("opens again when a change was not saved, so the person sees it", () => {
		const props = show(ApprovalChoices, { items, values: start, error: undefined as string | undefined, onchange: () => {} });
		expect(q<HTMLDetailsElement>("details")!.open).toBe(false);
		props.error = "Not saved. Try again.";
		flushSync();
		expect(q<HTMLDetailsElement>("details")!.open).toBe(true);
		expect(q("[role=alert]")!.textContent).toContain("Not saved");
	});

	it("opens to the list, whose switches belong to its title", async () => {
		show(ApprovalChoices, { items, values: start, onchange: () => {} });
		q("summary")!.click();
		await vi.waitFor(() => expect(q("summary")!.textContent).toContain("Hide"));
		const group = q("[role=group]")!;
		expect(document.getElementById(group.getAttribute("aria-labelledby")!)!.textContent).toBe("Changes it makes");
		expect(document.getElementById(group.getAttribute("aria-describedby")!)!.textContent).toBe("On: it asks you first. Off: it saves without asking.");
		expect(group.querySelectorAll("[role=switch]")).toHaveLength(3);
	});

	it("posts what is off, also while it is closed", () => {
		const props = show(ApprovalChoices, { items, values: start as Record<string, boolean>, name: "without_asking", onchange: () => {} });
		const posted = () => new FormData(form).getAll("without_asking");
		expect(posted()).toEqual(["creates"]);
		props.values = { library: false, always: false, creates: true };
		flushSync();
		expect(posted()).toEqual(["library"]);
	});

	it("asks for a change and never flips by itself, or posts the form", () => {
		const onchange = vi.fn();
		show(ApprovalChoices, { items, values: start, open: true, name: "without_asking", onchange });
		const submit = vi.fn((event: Event) => event.preventDefault());
		form.addEventListener("submit", submit);
		control("library")!.click();
		flushSync();
		expect(onchange).toHaveBeenCalledExactlyOnceWith("library", false);
		expect(control("library")!.getAttribute("aria-checked")).toBe("true");
		expect(new FormData(form).getAll("without_asking")).toEqual(["creates"]);
		expect(submit).not.toHaveBeenCalled();
	});

	it("shows every string as text", () => {
		show(ApprovalChoices, { items: [{ kind: "a", label: hostile, hint: hostile }], values: { a: false }, title: hostile, hint: hostile, error: hostile, onchange: () => {} });
		expect(document.querySelector("img, a")).toBeNull();
		expect(document.body.textContent!.split(hostile)).toHaveLength(7);
	});
});

describe("ApprovalSwitches", () => {
	it("shows a locked row with no switch, whatever values says", () => {
		show(ApprovalSwitches, { items, values: { always: false }, onchange: () => {} });
		expect(control("always")).toBeNull();
		expect(q("[data-kind=always]")!.textContent).toContain("Always asks");
		expect(q("[data-kind=always] label")).toBeNull();
	});

	it("posts nothing without a name", () => {
		show(ApprovalSwitches, { items, values: start, onchange: () => {} });
		expect([...new FormData(form).keys()]).toEqual([]);
	});
});

describe("ApprovalCard: the line to Settings", () => {
	const line = () => q("[data-slot=approval-choices-link]");
	const choices = { text: "Don't want to be asked for Library notes from Claude?", href: "/settings/connected-apps#claude" };

	it("shows once approved, after the product's own link", () => {
		show(ApprovalFixture, { status: "approved", choices });
		expect(line()!.textContent!.replace(/\s+/g, " ").trim()).toBe(`${choices.text} Change it in Settings`);
		expect(line()!.querySelector("a")!.getAttribute("href")).toBe(choices.href);
		expect(q("#after")!.compareDocumentPosition(line()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});

	it.each(["pending", "declined", "failed", "expired"])("does not show while %s", (status) => {
		show(ApprovalFixture, { status, choices });
		expect(line()).toBeNull();
	});

	it("does not show for an address it may not use", () => {
		show(ApprovalFixture, { status: "approved", choices: { ...choices, href: "javascript:alert(1)" } });
		expect(line()).toBeNull();
	});
});
