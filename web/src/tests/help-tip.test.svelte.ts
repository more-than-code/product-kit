// The help icon and the heading tips built on it (Product Kit y2kj). jsdom has no layout: where the
// panel lands and the phone's 44 px were checked in a browser (the PR has the pictures).
import { createRawSnippet, flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DataTable, type Column } from "../lib/components/data-table/index.js";
import { ColumnTips, HelpTip } from "../lib/components/help-tip/index.js";
import { HELP_TIP_CLOSED, helpTipNext, type HelpTipEvent } from "../lib/components/help-tip/help-tip.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const show = (component: unknown, props: Record<string, unknown>) => {
	app = mount(component as never, { target: document.body, props } as never);
	flushSync();
};
const icons = () => [...document.querySelectorAll<HTMLElement>("[data-slot=help-tip]")];
const panel = () => document.querySelector<HTMLElement>("[data-slot=help-tip-content]");
const settle = async (ms = 0) => {
	await new Promise((r) => setTimeout(r, ms));
	await tick();
	flushSync();
};
const pointer = (type: string, pointerType: string) =>
	Object.assign(new MouseEvent(type), { pointerType }) as unknown as PointerEvent;

describe("helpTipNext", () => {
	const run = (...events: HelpTipEvent[]) => events.reduce(helpTipNext, HELP_TIP_CLOSED);
	const looked = { open: true, pinned: false };
	const pinned = { open: true, pinned: true };

	it.each<[HelpTipEvent[], object]>([
		[["hover"], looked],
		[["hover", "leave"], HELP_TIP_CLOSED],
		[["focus"], looked],
		[["focus", "blur"], HELP_TIP_CLOSED],
		[["press"], pinned],
		[["press", "leave", "blur"], pinned],
		[["press", "press"], HELP_TIP_CLOSED],
		[["hover", "press"], pinned],
		[["press", "dismiss"], HELP_TIP_CLOSED],
	])("%j", (events, state) => expect(run(...events)).toEqual(state));
});

describe("HelpTip", () => {
	it("opens by tap, names its panel, and closes by a second tap", async () => {
		show(HelpTip, { label: "About From", text: "Who asks for it." });
		const [icon] = icons();
		expect(icon.getAttribute("aria-label")).toBe("About From");
		expect(icon.getAttribute("aria-description")).toBe("Who asks for it.");
		expect(panel()).toBeNull();
		icon.dispatchEvent(pointer("pointerenter", "touch"));
		await settle();
		expect(panel()).toBeNull();
		icon.click();
		await settle();
		expect(panel()!.textContent!.trim()).toBe("Who asks for it.");
		expect(panel()!.getAttribute("aria-label")).toBe("About From");
		expect(panel()!.contains(document.getElementById(icon.getAttribute("aria-controls")!))).toBe(true);
		icon.click();
		await settle(50);
		expect(icon.getAttribute("aria-expanded")).toBe("false");
	});

	it("opens under the mouse and stays while the mouse moves onto the panel", async () => {
		show(HelpTip, { label: "About From", text: "Who asks for it." });
		const [icon] = icons();
		icon.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle();
		expect(panel()).not.toBeNull();
		icon.dispatchEvent(pointer("pointerleave", "mouse"));
		panel()!.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle(200);
		expect(icon.getAttribute("aria-expanded")).toBe("true");
		panel()!.dispatchEvent(pointer("pointerleave", "mouse"));
		await settle(200);
		expect(icon.getAttribute("aria-expanded")).toBe("false");
	});

	it.each(["Enter", " "])("opens by key %j and closes by Escape", async (key) => {
		show(HelpTip, { label: "About From", text: "Who asks for it." });
		const [icon] = icons();
		icon.focus();
		icon.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
		await settle();
		expect(icon.getAttribute("aria-expanded")).toBe("true");
		icon.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
		await settle();
		expect(icon.getAttribute("aria-expanded")).toBe("false");
	});

	it("shows children instead of text", async () => {
		show(HelpTip, { label: "About From", children: createRawSnippet(() => ({ render: () => '<a href="/help">Help</a>' })) });
		icons()[0].click();
		await settle();
		expect(panel()!.querySelector("a")!.textContent).toBe("Help");
		expect(icons()[0].hasAttribute("aria-description")).toBe(false);
	});
});

describe("ColumnTips", () => {
	it("opens every tip from one phone-only button", async () => {
		show(ColumnTips, { tips: [{ label: "From", text: "Who asks." }, { label: "Action", text: "Remove: …\nAlways kept: …" }] });
		const button = document.querySelector("button")!;
		expect(button.textContent!.trim()).toBe("About the columns");
		expect(button.className).toContain("sm:hidden");
		button.click();
		await settle();
		expect([...document.querySelectorAll("[data-slot=column-tips] dt")].map((e) => e.textContent)).toEqual(["From", "Action"]);
		expect(document.querySelectorAll("[data-slot=column-tips] dd")[1].textContent).toBe("Remove: …\nAlways kept: …");
	});

	it("opens with two columns of the same name", async () => {
		show(ColumnTips, { tips: [{ label: "Used", text: "This week." }, { label: "Used", text: "In all." }] });
		document.querySelector("button")!.click();
		await settle();
		expect([...document.querySelectorAll("[data-slot=column-tips] dd")].map((e) => e.textContent)).toEqual(["This week.", "In all."]);
	});

	it("shows nothing without tips", () => {
		show(ColumnTips, { tips: [] });
		expect(document.querySelector("button")).toBeNull();
	});
});

describe("DataTable column tip", () => {
	type Row = { name: string; from: string };
	const columns: Column<Row>[] = [
		{ key: "name", label: "Skill", value: (r) => r.name },
		{ key: "from", label: "From", value: (r) => r.from, sortable: true, tip: "Who asks for it." },
	];
	const props = { rows: [{ name: "b", from: "repo" }], columns, rowKey: (r: Row) => r.name, label: "Skills", empty: "None" };
	const sheetButton = () => [...document.querySelectorAll("button")].find((b) => b.textContent!.includes("About the columns"));

	it("puts one icon beside the heading, apart from the sort button, and none on the rows", async () => {
		const sort = vi.fn();
		show(DataTable, { ...props, get sort() { return null; }, set sort(v) { sort(v); } });
		const [icon, ...others] = icons();
		expect(others).toEqual([]);
		const head = icon.closest("th")!;
		expect(head.getAttribute("aria-label")).toBe("From");
		expect(icon.closest("button")).toBeNull();
		icon.click();
		await settle();
		expect(panel()!.textContent!.trim()).toBe("Who asks for it.");
		expect(sort).not.toHaveBeenCalled();
		head.querySelector("button")!.click();
		expect(sort).toHaveBeenCalledWith({ key: "from", dir: "asc" });
		expect(document.querySelector("th")!.hasAttribute("aria-label")).toBe(false);
	});

	it("shows one tip at a time, by press and by hover", async () => {
		show(DataTable, { ...props, columns: columns.map((c) => ({ ...c, tip: `About ${c.label}` })) });
		const [skill, from] = icons();
		const open = () => [skill, from].map((icon) => icon.getAttribute("aria-expanded"));
		skill.click();
		await settle();
		from.click();
		await settle();
		expect(open()).toEqual(["false", "true"]);
		skill.dispatchEvent(pointer("pointerenter", "mouse"));
		await settle();
		expect(open()).toEqual(["true", "false"]);
	});

	it("adds the phone button when rows stack, also with nothing to sort", () => {
		show(DataTable, { ...props, columns: columns.map((c) => ({ ...c, sortable: false })) });
		expect(sheetButton()).toBeDefined();
	});

	it("leaves the phone button out when the headings stay, or no column has a tip", async () => {
		show(DataTable, { ...props, stack: false });
		expect(sheetButton()).toBeUndefined();
		await unmount(app!);
		show(DataTable, { ...props, columns: columns.map((c) => ({ ...c, tip: undefined })) });
		expect(sheetButton()).toBeUndefined();
		expect(icons()).toEqual([]);
	});
});
