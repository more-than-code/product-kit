// NoticeList: what needs action stays in view, the rest folds into one line (DD ld6h).
import { flushSync, mount, tick, unmount, type ComponentProps } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { NoticeList } from "../lib/components/notice/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const show = (props: ComponentProps<typeof NoticeList>) => {
	app = mount(NoticeList, { target: document.body, props });
	flushSync();
};
const root = () => document.querySelector('[data-slot="notice-list"]');
const items = () => [...document.querySelectorAll('[data-slot="notice-items"] > li')];
const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text);
const info = { summary: "14 skills install on workstations only", lines: ["disk-cleanup", "role-ops"] };
const many = (n: number) => Array.from({ length: n }, (_, i) => ({ text: `Problem ${i + 1}` }));

describe("NoticeList", () => {
	it("shows nothing when there is nothing to say", () => {
		show({ items: [], info: { summary: "0 skills", lines: [] } });
		expect(root()).toBeNull();
	});

	it("is a warning with each item's advice, and says so without colour", () => {
		show({ items: [{ text: "No version fits.", advice: "Move the range." }, { text: "Not in the registry." }], info });
		expect(root()!.getAttribute("data-tone")).toBe("warning");
		expect(root()!.className).toContain("text-warning");
		expect(document.querySelector(".sr-only")!.textContent).toBe("Needs action:");
		expect(items().map((li) => [...li.children].map((line) => line.textContent))).toEqual([["No version fits.", "Move the range."], ["Not in the registry."]]);
	});

	it("is quiet with only information", () => {
		show({ info });
		expect(root()!.getAttribute("data-tone")).toBe("quiet");
		expect(root()!.className).not.toContain("warning");
		expect(document.querySelector(".sr-only")).toBeNull();
		expect(root()!.textContent).toContain(info.summary);
	});

	it("folds the information until asked, and the button says whether it is open", () => {
		show({ items: many(1), info });
		const toggle = button("Show details")!;
		const lines = document.getElementById(toggle.getAttribute("aria-controls")!)!;
		expect([toggle.getAttribute("aria-expanded"), lines.hidden]).toEqual(["false", true]);
		toggle.click();
		flushSync();
		expect([toggle.getAttribute("aria-expanded"), lines.hidden, toggle.textContent?.trim()]).toEqual(["true", false, "Hide details"]);
		expect([...lines.children].map((li) => li.textContent)).toEqual(info.lines);
		toggle.click();
		flushSync();
		expect([toggle.getAttribute("aria-expanded"), lines.hidden]).toEqual(["false", true]);
	});

	it("cuts a long list of items short, and shows the rest with focus on the first new one", async () => {
		show({ items: many(7) });
		expect(items()).toHaveLength(3);
		button("Show 4 more")!.click();
		await tick();
		flushSync();
		expect(items()).toHaveLength(7);
		expect(document.activeElement).toBe(items()[3]);
		expect(document.querySelector("button")).toBeNull();
	});

	it("shows no button when the items fit", () => {
		show({ items: many(3) });
		expect(items()).toHaveLength(3);
		expect(document.querySelector("button")).toBeNull();
	});

	it("is not a live message, so opening it is not read aloud in full", () => {
		show({ items: many(1), info });
		expect(root()!.getAttribute("role")).toBe("note");
		expect(document.querySelector('[role="status"], [role="alert"], [aria-live]')).toBeNull();
	});

	it("takes the product's words and shows text as text", () => {
		show({ items: [{ text: "<b>x</b>" }, { text: "y" }], info, limit: 1, showDetailsLabel: "Voir", showMoreLabel: (n) => `Encore ${n}` });
		expect(root()!.querySelector("b")).toBeNull();
		expect(button("Voir")).toBeDefined();
		expect(button("Encore 1")).toBeDefined();
	});
});
