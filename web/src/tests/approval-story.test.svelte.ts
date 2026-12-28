// The whole story of an approval as a small flow: ApprovalStory and the cards' `story`.
import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { ApprovalStory, type Story } from "../lib/components/approval/index.js";
import { createI18n } from "../lib/components/i18n/index.js";
import ApprovalFixture from "./ApprovalFixture.svelte";
import ConsentFixture from "./ConsentFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	localStorage.clear();
});

const q = (s: string) => document.querySelector<HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
const clean = (e: Element | null) => e?.textContent?.replace(/\s+/g, " ").trim();
/** Each step as [step, mark, word, text]. */
const steps = () => all("li[data-step]").map((li) => [li.dataset.step, li.dataset.mark, ...[...li.querySelectorAll("p")].map(clean)]);

function show<P extends Record<string, unknown>>(component: Component<any>, initial: P): P {
	const props = $state(initial);
	app = mount(component, { target: document.body, props });
	flushSync();
	return props;
}

/** The approved design's request: Deploy access for a project. */
const story: Story = { asked: "An agent asked, 6 min ago", act: "1 permission", next: "The project can deploy here", claim: "ARM64 install test" };
const says = "What the agent says, not checked";

describe("ApprovalStory", () => {
	it("shows the decision as the step that everything after it waits for", () => {
		show(ApprovalStory, { story, status: "pending" });
		expect(steps()).toEqual([
			["asked", "done", "Done", "An agent asked, 6 min ago"],
			["act", "waiting", "Waits for you", "1 permission"],
			["next", "locked", "After you approve", "The project can deploy here"],
			["claim", "locked", says, "“ARM64 install test”"],
		]);
		expect(all("[aria-current=step]").map((e) => e.dataset.step)).toEqual(["act"]);
		expect(clean(q("[data-step=act] [aria-hidden]:last-of-type")!.closest("li")!.querySelector(".rounded-full"))).toBe("2");
		expect(clean(q("[data-slot=approval-story-hint]"))).toBe(
			"Nothing after step 2 happens until you approve. The dashed step is what the agent says comes next. Nobody has checked it.",
		);
	});

	it("ticks what is now possible once approved, and never the claim", () => {
		show(ApprovalStory, { story: { ...story, act: "You approved 1 permission", claimHint: "Example starts nothing by itself." }, status: "approved" });
		expect(steps()).toEqual([
			["asked", "done", "Done", "An agent asked, 6 min ago"],
			["act", "done", "Done", "You approved 1 permission"],
			["next", "done", "Now possible", "The project can deploy here"],
			["claim", "open", says, "“ARM64 install test” Example starts nothing by itself."],
		]);
		expect(clean(q("q"))).toBe("“ARM64 install test”");
		expect(q("[aria-current]")).toBeNull();
		expect(clean(q("[data-slot=approval-story-hint]"))).toBe("The dashed step is what the agent says comes next. Nobody has checked it.");
	});

	it.each([["declined", "Declined"], ["expired", "Expired"]])("says nothing is possible when it is %s, and drops the claim", (status, word) => {
		show(ApprovalStory, { story: { ...story, act: "Nothing changed", next: "The project cannot deploy here" }, status });
		expect(steps()).toEqual([
			["asked", "done", "Done", "An agent asked, 6 min ago"],
			["act", "stopped", word, "Nothing changed"],
			["next", "impossible", "Not possible", "The project cannot deploy here"],
		]);
		expect(q("[data-slot=approval-story-hint]")).toBeNull();
	});

	it.each(["failed", "revoked"])("promises nothing after a failure or a status it does not know (%s)", (status) => {
		show(ApprovalStory, { story: { ...story, act: "It could not be saved" }, status });
		expect(steps().slice(1)).toEqual([["act", "stopped", "Failed", "It could not be saved"]]);
	});

	it("keeps the claim apart: dashed, in italics, behind a rule", () => {
		show(ApprovalStory, { story, status: "pending" });
		const dashed = all("li").filter((li) => li.querySelector(".border-dashed"));
		expect(dashed.map((li) => li.dataset.step)).toEqual(["claim"]);
		expect(q("[data-step=claim] .border-l-4")).not.toBeNull();
		expect(all("li .italic").every((e) => e.closest("li")!.dataset.step === "claim")).toBe(true);
	});

	it("leaves out a step with nothing to say, and the strip when the decision is the whole story", () => {
		const props = show(ApprovalStory, { story: { ...story, claim: " " } as Story, status: "pending" });
		expect(steps().map(([step]) => step)).toEqual(["asked", "act", "next"]);
		expect(clean(q("[data-slot=approval-story-hint]"))).toBe("Nothing after step 2 happens until you approve.");
		props.story = { ...story, next: null };
		flushSync();
		expect(steps().map(([step]) => step)).toEqual(["asked", "act", "claim"]);
		props.story = { asked: story.asked, act: story.act };
		flushSync();
		expect(q("[data-slot=approval-story]")).toBeNull();
	});

	it("cuts a long claim to one short line and keeps the quotation closed", () => {
		show(ApprovalStory, { story: { ...story, claim: `Install\n\n${"👍 ok ".repeat(40)}` }, status: "pending" });
		const quote = q("q")!.textContent!;
		expect(quote.startsWith("“Install 👍 ok 👍")).toBe(true);
		expect(quote.endsWith("…”")).toBe(true);
		expect(Array.from(quote).length).toBeLessThanOrEqual(82);
	});

	it("shows every string as text, with hidden characters as their codes", () => {
		const hostile = '<img src=x onerror=alert(1)> [x](https://evil.example)';
		show(ApprovalStory, { story: { asked: hostile, act: "a\u200bb", next: "c\u202ed", claim: "Run \u202etxt.exe", by: "Clau\u200bde" }, status: "pending" });
		expect(q("img, a, script")).toBeNull();
		expect(steps().map((step) => step[3])).toEqual([hostile, "aU+200Bb", "cU+202Ed", "“Run U+202Etxt.exe”"]);
		expect(steps()[3][2]).toBe("What ClauU+200Bde says, not checked");
	});
});

describe("the cards' story", () => {
	it("ApprovalCard shows it after the touches, and keeps it in its new state after the decision", () => {
		localStorage.setItem("product-kit.approval-view", "full");
		const props = show(ApprovalFixture, { story, status: "pending", impact: { severity: "medium", reason: "Why", touches: { access: true } } });
		const slots = () => all("[data-slot^=approval-]").map((e) => e.dataset.slot);
		expect(slots()).toEqual(["approval-card", "approval-level", "approval-who", "approval-touches", "approval-story", "approval-story-hint", "approval-status", "approval-fields", "approval-view-toggle"]);
		props.status = "declined";
		flushSync();
		expect(slots()).toEqual(["approval-card", "approval-story", "approval-status"]);
		expect(steps().map((step) => step[1])).toEqual(["done", "stopped", "impossible"]);
	});

	it("ConsentCard shows it while the person decides, and follows what is picked", () => {
		localStorage.setItem("product-kit.approval-view", "full");
		const props = show(ConsentFixture, { story });
		expect(steps().map((step) => step[1])).toEqual(["done", "waiting", "locked", "locked"]);
		props.story = { ...story, act: "2 permissions" };
		flushSync();
		expect(clean(q("[data-step=act] p:last-child"))).toBe("2 permissions");
	});

	it("neither card changes without one", () => {
		show(ApprovalFixture, {});
		expect(q("[data-slot=approval-story]")).toBeNull();
	});
});

it("speaks Chinese", async () => {
	const i18n = createI18n({ key: "test.locale", base: { a: "a" }, locales: { "zh-CN": { a: "a" } } });
	try {
		await i18n.setLocale("zh-CN");
		show(ApprovalStory, { story, status: "pending" });
		expect(steps().map((step) => step[2])).toEqual(["已完成", "等你决定", "你批准之后", "智能体的说法，未经核实"]);
	} finally {
		await i18n.setLocale("en");
	}
});
