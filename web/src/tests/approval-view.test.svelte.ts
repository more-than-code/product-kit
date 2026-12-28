// Decisions open compact, with a row that shows everything: ApprovalView, ApprovalMore and both cards.
import { flushSync, mount, tick, unmount, type Component } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import type { ApprovalEffect, ApprovalImpact, Story } from "../lib/components/approval/index.js";
import { createI18n } from "../lib/components/i18n/index.js";
import ApprovalFixture from "./ApprovalFixture.svelte";
import ApprovalViewFixture from "./ApprovalViewFixture.svelte";
import ConsentFixture from "./ConsentFixture.svelte";

const KEY = "product-kit.approval-view";
const scrolled = vi.fn();
let app: Record<string, unknown> | undefined;
const leave = () => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
};
beforeAll(() => {
	Element.prototype.scrollIntoView = scrolled;
});
afterEach(() => {
	leave();
	localStorage.clear();
	scrolled.mockClear();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
const clean = (e: Element | null) => e?.textContent?.replace(/\s+/g, " ").trim();
const row = () => q<HTMLButtonElement>("[data-slot=approval-view-toggle]")!;
/** What only a screen reader gets. */
const unseen = (e: Element | null) => e!.classList.contains("sr-only");
const press = async () => {
	row().click();
	flushSync();
	await tick();
};
/** Whether `a` comes before `b` on the page. */
const before = (a: Element, b: Element) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

function show<P extends Record<string, unknown>>(component: Component<any>, initial: P): P {
	const props = $state(initial);
	app = mount(component, { target: document.body, props });
	flushSync();
	return props;
}

const impact = (severity: string): ApprovalImpact =>
	({ severity, kind: "Permission", reason: "Gives a project power", touches: { access: true, secrets: false, data: false } }) as ApprovalImpact;
const effects: ApprovalEffect[] = [
	{ key: "records", label: "Changes in Example", headline: "One permission", detail: "Now: no access.", mark: 1 },
	{ key: "host", label: "Writes on the host", headline: null, detail: "The policy file stays as it is." },
	{ key: "runs", label: "Installs or starts", headline: null },
	{ key: "lasts", label: "Lasts", headline: "Until someone removes it", detail: "An owner removes it.", mark: "time" },
];
const story: Story = { asked: "An agent asked", act: "1 change", next: "The note is saved" };

describe("ApprovalView", () => {
	it("opens with what the person needs to decide, and the row right before the page's buttons", () => {
		show(ApprovalViewFixture, { impact: impact("medium"), effects });
		expect(q("[data-slot=approval-level]")).not.toBeNull();
		expect(all("[data-slot=approval-who] dd").map(clean)).toEqual(["Northwind · Organization", "Its members.", "Owner of Northwind · Signed in as ann@example.com"]);
		expect(all("[data-touch]")).toHaveLength(3);
		expect(all("dl[aria-labelledby] > div").map(clean)).toEqual([
			"1Changes in Example: One permission Now: no access.",
			"Lasts: Until someone removes it",
			"–Nothing: Writes on the host · Installs or starts",
		]);
		expect(q("[data-slot=approval-story], [data-slot=approval-claim], #ends")).toBeNull();
		expect(clean(row())).toBe("Show everything");
		expect(row().getAttribute("aria-expanded")).toBe("false");
		expect(q("[data-slot=approval-view]")!.nextElementSibling!.id).toBe("approve");
		expect(q("[data-slot=approval-view]")!.lastElementChild).toBe(row());
	});

	it("keeps the words it takes from the page for screen readers", () => {
		show(ApprovalViewFixture, { impact: impact("medium"), effects });
		for (const list of ["ul", "[data-slot=approval-effects] dl"]) {
			const label = document.getElementById(q(list)!.getAttribute("aria-labelledby")!);
			expect(clean(label)).toBe(list === "ul" ? "What it touches" : "What approving does");
			expect(unseen(label)).toBe(true);
		}
		expect(clean(q("[data-slot=approval-untouched]"))).toBe("Not touched: Secrets, Data.");
		expect(unseen(q("[data-slot=approval-untouched]"))).toBe(true);
	});

	it("shows everything on a press, and less on the next, with the focus on the row", async () => {
		show(ApprovalViewFixture, { impact: impact("medium"), effects });
		const toggle = row();
		toggle.focus();
		await press();
		expect(row()).toBe(toggle);
		expect(document.activeElement).toBe(toggle);
		expect(clean(toggle)).toBe("Show less");
		expect(toggle.getAttribute("aria-expanded")).toBe("true");
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		expect(q("[data-slot=approval-claim]")).not.toBeNull();
		expect(q("#ends")).not.toBeNull();
		expect(all("[data-effect]").map((e) => e.dataset.effect)).toEqual(["records", "host", "runs", "lasts"]);
		expect(q("[data-effect=host]")!.textContent).toContain("The policy file stays as it is.");
		expect(unseen(q("[data-slot=approval-untouched]"))).toBe(false);
		expect(scrolled).not.toHaveBeenCalled();
		await press();
		expect(q("[data-slot=approval-story]")).toBeNull();
		expect(document.activeElement).toBe(toggle);
		expect(scrolled.mock.contexts).toEqual([toggle]);
	});

	it.each([["low", false], ["medium", false], ["high", true], ["critical", true]])("at level %s keeps the sentence about how long it lasts: %s", (severity, kept) => {
		show(ApprovalViewFixture, { impact: impact(severity as string), effects });
		expect(q("[data-effect=lasts]")!.textContent!.includes("An owner removes it.")).toBe(kept);
		expect(q("[data-effect=records]")!.textContent).toContain("Now: no access.");
	});

	it("names no unchanged row when there is none, and only those when nothing happens", () => {
		const props = show(ApprovalViewFixture, { impact: impact("low"), effects: [effects[0]] });
		expect(q("[data-nothing=true]")).toBeNull();
		props.effects = [effects[1]];
		flushSync();
		expect(all("dl[aria-labelledby] > div").map(clean)).toEqual(["–Nothing: Writes on the host"]);
	});

	it("keeps a name's text direction to itself, away from the small print beside it", () => {
		const name = `North${String.fromCharCode(0x202e)}wind`;
		show(ApprovalViewFixture, { impact: impact("medium"), effects, owner: name });
		const line = q("[data-slot=approval-who] dd")!;
		expect(line.querySelector("bdi")!.textContent).toBe(name);
		expect(line.querySelector("bdi [data-small]")).toBeNull();
		expect(line.querySelector("[data-small]")!.textContent).toContain("Organization");
	});

	it("changes no part that stands outside it", () => {
		show(ApprovalViewFixture, { impact: impact("medium"), effects, wrapped: false });
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		expect(q("[data-slot=approval-claim]")).not.toBeNull();
		expect(q("#ends")).not.toBeNull();
		expect(all("[data-effect]")).toHaveLength(4);
		expect(row()).toBeNull();
	});
});

describe("the choice", () => {
	it("stays on the device until Show less, for every kind of page", async () => {
		show(ApprovalViewFixture, { impact: impact("medium"), effects });
		await press();
		leave();
		show(ApprovalFixture, { story });
		expect(clean(row())).toBe("Show less");
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		leave();
		show(ConsentFixture, { story });
		expect(clean(row())).toBe("Show less");
		await press();
		expect(localStorage.getItem(KEY)).toBeNull();
		leave();
		show(ApprovalFixture, { story });
		expect(clean(row())).toBe("Show everything");
	});

	it("lasts for the page where storage is refused", async () => {
		const refuse = () => {
			throw new Error("refused");
		};
		vi.stubGlobal("localStorage", { getItem: refuse, setItem: refuse, removeItem: refuse, clear() {} });
		show(ApprovalFixture, { story });
		expect(clean(row())).toBe("Show everything");
		await press();
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		await press();
		expect(q("[data-slot=approval-story]")).toBeNull();
	});
});

describe("the cards", () => {
	it("ApprovalCard opens compact: the change, the warning and the hint stay, the row stands before the buttons", () => {
		show(ApprovalFixture, { story, unverified: true, hint: "Approving asks for your passkey.", note: "", error: "Try again.", meta: "Asked today" });
		for (const slot of ["meta", "level", "unverified", "who", "touches", "fields", "hint"]) {
			const part = q(`[data-slot=approval-${slot}]`);
			expect(part, slot).not.toBeNull();
			expect(unseen(part), slot).toBe(false);
		}
		expect(q("[data-slot=approval-story]")).toBeNull();
		expect(before(q("[data-slot=approval-fields]")!, row())).toBe(true);
		for (const after of ["[data-approval=note]", "[data-slot=approval-hint]", "[data-decision]"]) expect(before(row(), q(after)!)).toBe(true);
	});

	it("ApprovalCard still announces its status, and shows everything once it is decided", () => {
		const props = show(ApprovalFixture, { story, status: "pending", statusText: "Waiting." });
		const line = q("[data-slot=approval-status]")!;
		expect(line.getAttribute("role")).toBe("status");
		expect(unseen(line)).toBe(true);
		props.status = "approved";
		props.statusText = "Saved.";
		flushSync();
		expect(q("[data-slot=approval-status]")).toBe(line);
		expect(unseen(line)).toBe(false);
		expect(line.textContent).toBe("Saved.");
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		expect(row()).toBeNull();
	});

	it("reaches the parts a product puts in a card", async () => {
		const effectsIn = () => all("[data-effect]").length;
		show(ApprovalFixture, { effects });
		expect(effectsIn()).toBe(2);
		await press();
		expect(effectsIn()).toBe(4);
	});

	it("ConsentCard opens compact, and the row never answers the request", async () => {
		const onallow = vi.fn();
		const ondeny = vi.fn();
		show(ConsentFixture, { story, unverified: true, onallow, ondeny });
		expect(q("[data-slot=approval-story]")).toBeNull();
		expect(q("[data-slot=consent-unverified]")).not.toBeNull();
		expect(q("[data-slot=consent-returns-to]")).not.toBeNull();
		expect(before(q("#field")!, row())).toBe(true);
		expect(before(row(), q("[data-consent=allow]")!)).toBe(true);
		await press();
		expect(q("[data-slot=approval-story]")).not.toBeNull();
		expect(onallow).not.toHaveBeenCalled();
		expect(ondeny).not.toHaveBeenCalled();
	});
});

it("speaks Chinese", async () => {
	const i18n = createI18n({ key: "test.locale", base: { a: "a" }, locales: { "zh-CN": { a: "a" } } });
	try {
		await i18n.setLocale("zh-CN");
		show(ApprovalViewFixture, { impact: impact("medium"), effects });
		expect(clean(row())).toBe("显示全部");
		expect(clean(q("[data-nothing=true] dt"))).toBe("–无：");
		await press();
		expect(clean(row())).toBe("收起");
	} finally {
		await i18n.setLocale("en");
	}
});
