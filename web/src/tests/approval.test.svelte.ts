// Approval page pieces: ApprovalCard, ApprovalFields, ApprovalRecords, ApprovalSwitches.
import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApprovalRecords, ApprovalSwitches, ApprovalWho, type Who } from "../lib/components/approval/index.js";
import ApprovalFixture from "./ApprovalFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const approve = () => q<HTMLButtonElement>("[data-approval=approve]");
const decline = () => q<HTMLButtonElement>("[data-approval=decline]");
const statusLine = () => q("[data-slot=approval-status]")!;

function show<P extends Record<string, unknown>>(component: Component<any>, initial: P): P {
	const props = $state(initial);
	app = mount(component, { target: document.body, props });
	flushSync();
	return props;
}

const hostile = '<script>alert(1)</script> <img src=x onerror=alert(1)> [click](https://evil.example) https://evil.example';

describe("ApprovalCard", () => {
	it("shows the request, the status line, the change and both buttons, Approve first", () => {
		show(ApprovalFixture, { headingId: "t", meta: "Asked today", hint: "Approving runs it once." });
		expect(q("[data-slot=approval-card]")!.dataset.status).toBe("pending");
		expect(q("h1#t")!.textContent).toBe("Claude asks to: Change a report template");
		expect(q("[data-slot=approval-meta]")!.textContent).toBe("Asked today");
		expect(statusLine().getAttribute("role")).toBe("status");
		expect(statusLine().textContent).toBe("Waiting for you to approve it.");
		expect(q("[data-slot=approval-fields]")).not.toBeNull();
		expect(q("#after")).toBeNull();
		expect([...document.querySelectorAll("button")].map((b) => b.textContent!.trim())).toEqual(["Show everything", "Approve", "Decline"]);
		expect(document.getElementById(approve()!.getAttribute("aria-describedby")!)!.textContent).toBe("Approving runs it once.");
		expect(document.activeElement).toBe(document.body);
	});

	it("is an h2 with level 2", () => {
		show(ApprovalFixture, { level: 2 });
		expect(q("h1")).toBeNull();
		expect(q("h2")).not.toBeNull();
	});

	it.each(["approved", "declined", "failed", "expired"])("has no buttons and no change once %s, and shows after", (status) => {
		show(ApprovalFixture, { status, statusText: "Done.", hint: "Approving runs it once." });
		expect(q("[data-slot=approval-card]")!.dataset.status).toBe(status);
		expect(document.querySelectorAll("button")).toHaveLength(0);
		expect(q("[data-slot=approval-fields]")).toBeNull();
		expect(q("[data-slot=approval-hint]")).toBeNull();
		expect(q("#after")).not.toBeNull();
	});

	it("calls the product on each button and does nothing while busy", () => {
		const onapprove = vi.fn();
		const ondecline = vi.fn();
		const props = show(ApprovalFixture, { onapprove, ondecline, busy: false });
		expect(approve()!.getAttribute("aria-busy")).toBe("false");
		approve()!.click();
		decline()!.click();
		expect(onapprove).toHaveBeenCalledTimes(1);
		expect(ondecline).toHaveBeenCalledTimes(1);
		props.busy = true;
		flushSync();
		expect(approve()!.disabled).toBe(true);
		expect(decline()!.disabled).toBe(true);
		expect(approve()!.getAttribute("aria-busy")).toBe("true");
		approve()!.click();
		decline()!.click();
		expect(onapprove).toHaveBeenCalledTimes(1);
		expect(ondecline).toHaveBeenCalledTimes(1);
	});

	it("updates the same status line after a decision and moves the lost focus to the heading", () => {
		const props = show(ApprovalFixture, { status: "pending", statusText: "Waiting.", busy: false });
		const line = statusLine();
		approve()!.focus();
		approve()!.click();
		props.busy = true;
		flushSync();
		approve()!.blur(); // a browser drops the focus of a disabled button; jsdom does not
		props.status = "approved";
		props.statusText = "Saved.";
		props.busy = false;
		flushSync();
		expect(statusLine()).toBe(line);
		expect(line.textContent).toBe("Saved.");
		expect(document.activeElement).toBe(q("h1"));
	});

	it("gives the focus back to the button after a failed try, but not when it moved on", () => {
		const props = show(ApprovalFixture, { busy: false, error: "" });
		decline()!.focus();
		decline()!.click();
		props.busy = true;
		flushSync();
		decline()!.blur();
		props.error = "Couldn't reach Example.";
		props.busy = false;
		flushSync();
		expect(q("[role=alert]")!.textContent).toContain("Couldn't reach Example.");
		expect(document.activeElement).toBe(decline());

		decline()!.click();
		props.busy = true;
		flushSync();
		q("#elsewhere")!.focus();
		props.busy = false;
		flushSync();
		expect(document.activeElement).toBe(q("#elsewhere"));
	});

	it("never moves the focus when the change was decided somewhere else", () => {
		const props = show(ApprovalFixture, { status: "pending" });
		props.status = "declined";
		flushSync();
		expect(document.activeElement).toBe(document.body);
	});

	it("warns only about an app that named itself", () => {
		const props = show(ApprovalFixture, { unverified: false });
		expect(q("[data-slot=approval-unverified]")).toBeNull();
		props.unverified = true;
		flushSync();
		expect(q("[data-slot=approval-unverified]")!.textContent).toContain("Unverified app");
	});

	it("shows every string as text", () => {
		show(ApprovalFixture, {
			title: hostile,
			meta: hostile,
			statusText: hostile,
			hint: hostile,
			error: hostile,
			who: { scope: "organization", owner: hostile, note: hostile, affects: hostile, role: hostile, account: hostile },
			note: "",
			noteLabel: hostile,
			approveLabel: hostile,
			declineLabel: hostile,
			unverified: true,
			unverifiedTitle: hostile,
			unverifiedHint: hostile,
			fields: [{ key: "a", label: hostile, after: hostile }],
		});
		expect(document.querySelector("script, img, a")).toBeNull();
		expect(document.body.textContent!.split(hostile)).toHaveLength(18);
	});
});

describe("ApprovalCard: who and note", () => {
	it("says who it is for above the buttons, while it waits only", () => {
		const props = show(ApprovalFixture, { status: "pending" });
		const who = q("[data-slot=approval-who]")!;
		expect(who.compareDocumentPosition(approve()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
		props.status = "approved";
		flushSync();
		expect(q("[data-slot=approval-who]")).toBeNull();
	});

	it("has a note field only when the product binds one, and gives back what is typed", () => {
		show(ApprovalFixture, {});
		expect(q("[data-approval=note]")).toBeNull();
		unmount(app!);
		const props = show(ApprovalFixture, { note: "", noteMaxLength: 500, busy: false, status: "pending" });
		const field = q<HTMLInputElement>("[data-approval=note]")!;
		expect(q(`label[for="${field.id}"]`)!.textContent).toBe("Note (optional)");
		expect(field.maxLength).toBe(500);
		field.value = "Looks safe";
		field.dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
		expect(q("#typed")!.textContent).toBe("Looks safe");
		props.busy = true;
		flushSync();
		expect(field.disabled).toBe(true);
		props.status = "approved";
		flushSync();
		expect(q("[data-approval=note]")).toBeNull();
	});
});

describe("ApprovalWho", () => {
	const lines = (who: Who) => {
		show(ApprovalWho, { who });
		return [...document.querySelectorAll("dl > div")].map((row) => [...row.querySelectorAll("dt, dd > span")].map((e) => e.textContent));
	};
	const rest = { affects: "Everyone can install it.", role: "Example operator", account: "sam" };

	it("names the selected organization a product-wide approval is not for", () => {
		expect(lines({ scope: "product", owner: "Example, the public catalog", notFor: "Acme", ...rest })).toEqual([
			["Approving for", "Example, the public catalog", "Not for Acme or any other organization."],
			["Who it affects", "Everyone can install it."],
			["You approve as", "Example operator", "Signed in as sam"],
		]);
	});

	it.each<[string, Who, string[]]>([
		["a product with no organization selected", { scope: "product", owner: "Example", notFor: null, ...rest }, ["Example"]],
		["an organization", { scope: "organization", owner: "Acme", ...rest }, ["Acme", "Organization"]],
		["a project", { scope: "project", owner: "web", ...rest }, ["web", "Project"]],
		["a project with the product's note", { scope: "project", owner: "web", note: "Project in Acme", ...rest }, ["web", "Project in Acme"]],
		["several, with no note", { scope: "organization", owner: "Acme, Beta", note: "", ...rest }, ["Acme, Beta"]],
		["an account", { scope: "account", owner: "Your Example account", ...rest }, ["Your Example account"]],
	])("%s", (_, who, first) => {
		expect(lines(who)[0].slice(1)).toEqual(first);
	});

	it("shows the badge after a verified organization, and none for another", () => {
		const who = { scope: "organization" as const, owner: "acme", ...rest };
		show(ApprovalWho, { who: { ...who, verified: { kind: "operator", by: "Example" } } });
		const badge = document.querySelector("[data-slot=help-tip]")!;
		expect(badge.closest("dd")!.querySelector("span")!.textContent).toBe("acme");
		expect(badge.getAttribute("aria-label")).toBe("Verified");
		expect(badge.getAttribute("aria-description")).toBe("Verified by Example");
		document.body.innerHTML = "";
		show(ApprovalWho, { who: { ...who, verified: null } });
		expect(document.querySelector("[data-slot=help-tip]")).toBeNull();
	});

	it("leaves out the signed-in line when the name is empty", () => {
		expect(lines({ scope: "account", owner: "You", ...rest, account: "" })[2]).toEqual(["You approve as", "Example operator"]);
	});
});

describe("ApprovalFields", () => {
	it("shows the new text with its line breaks", () => {
		show(ApprovalFixture, { fields: [{ key: "content", label: "Text", before: "old", after: "one\n\n  two" }] });
		expect(q("[data-slot=approval-fields] dt")!.textContent).toBe("Text");
		expect(q("[data-slot=approval-fields] dd")!.textContent).toBe("one\n\n  two");
		expect(q("[data-slot=approval-fields] dd")!.className).toContain("whitespace-pre-wrap");
	});

	it("draws each value with the product's snippet", () => {
		show(ApprovalFixture, { diff: true });
		expect(q("dd del")!.textContent).toBe("old");
		expect(q("dd ins")!.textContent).toBe("new");
	});
});

describe("ApprovalRecords", () => {
	const records = (list: { title: string; href?: string }[]) =>
		show(ApprovalRecords, { label: "It deletes:", records: list, emptyText: "They are no longer there." });

	it("lists what goes, named by its label, with links for addresses that are safe", () => {
		const good = ["/reports/9", "/", "/reports/9?tab=a#b", "https://example.com/reports/9"];
		records([...good.map((href) => ({ title: "Same title", href })), { title: "No link" }]);
		const list = q("ul")!;
		expect(document.getElementById(list.getAttribute("aria-labelledby")!)!.textContent).toBe("It deletes:");
		expect([...document.querySelectorAll("a")].map((a) => a.getAttribute("href"))).toEqual(good);
		expect(document.querySelectorAll("li")).toHaveLength(5);
	});

	it("shows only the title for any other address", () => {
		const bad = [
			"javascript:alert(1)",
			"JavaScript:alert(1)",
			" javascript:alert(1)",
			"data:text/html,x",
			"//evil.example",
			"/\\evil.example",
			"\\\\evil.example",
			"/\t/evil.example",
			"/\n/evil.example",
			"http://example.com",
			"https:evil.example",
			"https://user:pass@example.com",
			"https://",
			"reports/9",
			"",
		];
		records(bad.map((href, i) => ({ title: `Record ${i}`, href })));
		expect(document.querySelectorAll("a")).toHaveLength(0);
		expect(document.querySelectorAll("li")).toHaveLength(bad.length);
	});

	it("shows titles as text, and a line when nothing is left", () => {
		const props = records([{ title: hostile, href: "/reports/9" }]);
		expect(document.querySelectorAll("a")).toHaveLength(1);
		expect(document.querySelector("script, img")).toBeNull();
		expect(q("a")!.textContent).toBe(hostile);
		props.records = [];
		flushSync();
		expect(q("ul")).toBeNull();
		expect(document.body.textContent).toContain("They are no longer there.");
		expect(document.body.textContent).not.toContain("It deletes:");
	});
});

describe("ApprovalSwitches", () => {
	const items = [
		{ kind: "edits", label: "Changes to your records", hint: "Revising a report or a note." },
		{ kind: "deletes", label: "Deletes" },
	];
	const control = (kind: string) => q<HTMLButtonElement>(`[data-kind=${kind}] [role=switch]`)!;

	it("names each switch by its label and describes it by its hint", () => {
		show(ApprovalSwitches, { items, values: { edits: true, deletes: false }, onchange: () => {} });
		const named = (el: Element, attr: string) => document.getElementById(el.getAttribute(attr) ?? "")?.textContent;
		expect(named(control("edits"), "aria-labelledby")).toBe("Changes to your records");
		expect(named(control("edits"), "aria-describedby")).toBe("Revising a report or a note.");
		expect(named(control("deletes"), "aria-labelledby")).toBe("Deletes");
		expect(control("deletes").hasAttribute("aria-describedby")).toBe(false);
	});

	it("asks for the change and keeps showing the saved values", () => {
		const onchange = vi.fn();
		const props = show(ApprovalSwitches, { items, values: { edits: true, deletes: false }, onchange });
		control("edits").click();
		flushSync();
		expect(onchange).toHaveBeenLastCalledWith("edits", false);
		expect(control("edits").getAttribute("aria-checked")).toBe("true");
		// The save failed: a second press asks for the same thing again.
		control("edits").click();
		flushSync();
		expect(onchange).toHaveBeenCalledTimes(2);
		expect(onchange).toHaveBeenLastCalledWith("edits", false);
		props.values = { edits: false, deletes: false };
		flushSync();
		expect(control("edits").getAttribute("aria-checked")).toBe("false");
		control("deletes").click();
		expect(onchange).toHaveBeenLastCalledWith("deletes", true);
	});

	it("works from the label, shows a missing kind as on, and stops when disabled", () => {
		const onchange = vi.fn();
		const props = show(ApprovalSwitches, { items, values: { edits: true } as Record<string, boolean>, onchange, disabled: false });
		expect(control("deletes").getAttribute("aria-checked")).toBe("true");
		q("[data-kind=deletes] label")!.click();
		expect(onchange).toHaveBeenLastCalledWith("deletes", false);
		props.disabled = true;
		flushSync();
		control("edits").click();
		expect(onchange).toHaveBeenCalledTimes(1);
	});

	it("shows a failed save", () => {
		show(ApprovalSwitches, { items, values: {}, onchange: () => {}, error: "Not saved. Try again." });
		expect(q("[role=alert]")!.textContent).toContain("Not saved. Try again.");
	});
});
