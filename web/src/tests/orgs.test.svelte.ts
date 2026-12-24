// The organization switch and the name box (Product Kit fuw8).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HANDLE_PATTERN, HandleField, orgErrorText } from "../lib/components/handle-field/index.js";
import { OrgSwitch } from "../lib/components/org-switch/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.lang = "";
});

function show(component: unknown, props: Record<string, unknown>) {
	app = mount(component as never, { target: document.body, props } as never);
	flushSync();
}
const select = () => document.querySelector("select")!;
const field = () => document.querySelector("input")!;

const orgs = [
	{ id: "1", name: "acme" },
	{ id: "2", name: "ann", personal: true },
	{ id: "3", name: null },
];

describe("OrgSwitch", () => {
	it("puts the account first, as Your account, and names the current organization", () => {
		show(OrgSwitch, { orgs, value: "1", onswitch: () => {} });
		expect([...select().options].map((o) => o.textContent)).toEqual(["Your account (ann)", "acme", "No name yet"]);
		expect(select().value).toBe("1");
		expect(select().labels?.[0]?.textContent).toBe("Organization");
		expect(select().labels?.[0]?.className).toBe("sr-only");
	});

	it("shows an account without a name as Your account, and the label when asked", () => {
		show(OrgSwitch, { orgs: [{ id: "2", personal: true }, orgs[0]], value: "1", onswitch: () => {}, showLabel: true });
		expect(select().options[0].textContent).toBe("Your account");
		expect(select().labels?.[0]?.className).not.toContain("sr-only");
	});

	it("asks for the switch and moves only when the product does", () => {
		const onswitch = vi.fn();
		const props = $state({ orgs, value: "1", onswitch });
		show(OrgSwitch, props);
		select().value = "2";
		select().dispatchEvent(new Event("change", { bubbles: true }));
		flushSync();
		expect(onswitch).toHaveBeenCalledExactlyOnceWith("2");
		expect(select().value).toBe("1");
		props.value = "2";
		flushSync();
		expect(select().value).toBe("2");
	});

	it("shows the badge of the current organization only", () => {
		const verified = { kind: "github", name: "acme" };
		const props = $state({ orgs: [{ ...orgs[0], verified }, orgs[1]], value: "2", onswitch: () => {} });
		show(OrgSwitch, props);
		expect(document.querySelector("[data-slot=verified-badge]")).toBeNull();
		props.value = "1";
		flushSync();
		expect(document.querySelector("[data-slot=help-tip]")!.getAttribute("aria-description")).toBe("Verified: owns github.com/acme");
	});

	it("shows nothing for one organization", () => {
		show(OrgSwitch, { orgs: [orgs[1]], value: "2", onswitch: () => {} });
		expect(document.querySelector("select")).toBeNull();
	});
});

describe("HandleField", () => {
	it("has the rule, checks a name's form and binds the value", () => {
		const props = $state({ value: "" });
		show(HandleField, props);
		expect(field().labels?.[0]?.textContent).toBe("Name");
		expect(document.getElementById(field().getAttribute("aria-describedby")!)?.textContent).toContain("39 at most");
		expect(field().maxLength).toBe(39);
		expect(document.body.textContent).not.toContain("GitHub");
		field().value = "acme";
		field().dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
		expect(props.value).toBe("acme");
		const form = new RegExp(`^(?:${HANDLE_PATTERN})$`, "v");
		for (const good of ["a", "Acme-2", "a-b-c"]) expect(form.test(good), good).toBe(true);
		for (const bad of ["-a", "a-", "a--b", "a_b", "a b", "é"]) expect(form.test(bad), bad).toBe(false);
	});

	it("says what a rename means and whose GitHub names are", () => {
		show(HandleField, { value: "", current: "acme", gitHub: true });
		expect(document.body.textContent).toContain("acme stays yours");
		expect(document.body.textContent).toContain("A GitHub account's name goes only to its owner.");
	});

	it("warns that a rename leaves the badge behind", () => {
		show(HandleField, { value: "", current: "acme", verified: true });
		expect(document.body.textContent).toContain("The Verified badge belongs to acme.");
		expect(document.body.textContent).toContain("nobody else can take it");
	});

	it("does not promise an unverified organization that its name is safe", () => {
		show(HandleField, { value: "", current: "acme", verified: false });
		expect(document.body.textContent).toContain("unless another organization proves that the name is its own");
		expect(document.body.textContent).not.toContain("nobody else can take it");
		expect(document.body.textContent).not.toContain("Verified badge");
	});

	it("shows a refusal, tied to the box, and clears it", () => {
		const props = $state<{ value: string; error: unknown }>({ value: "x", error: { error: "name_unavailable" } });
		show(HandleField, props);
		const alert = document.querySelector("[role=alert]")!;
		expect(alert.textContent).toBe("This name is not available.");
		expect(field().getAttribute("aria-invalid")).toBe("true");
		expect(field().getAttribute("aria-describedby")!.split(" ")).toContain(alert.id);
		props.error = null;
		flushSync();
		expect(document.querySelector("[role=alert]")).toBeNull();
		expect(field().hasAttribute("aria-invalid")).toBe(false);
	});
});

describe("orgErrorText", () => {
	it("has a sentence of its own for each code of server/handle and server/org", () => {
		const general = orgErrorText({ error: "something_else" });
		const codes = ["invalid_input", "name_unavailable", "name_on_github", "unavailable", "forbidden", "rename_too_soon", "org_limit", "last_owner", "personal_org", "rate_limited",
			"name_verified", "name_not_proved", "name_not_own", "name_not_taken", "takeover_pending", "takeover_not_due"];
		const texts = codes.map((error) => orgErrorText({ error }));
		expect(new Set([...texts, general]).size).toBe(codes.length + 1);
	});

	it("names the day of the next rename, in the page's language", () => {
		const refusal = Object.assign(new Error("409"), { error: "rename_too_soon", rename_after: "2027-01-21T12:00:00Z" });
		document.documentElement.lang = "en-GB";
		expect(orgErrorText(refusal)).toContain("from 21 Jan 2027.");
		expect(orgErrorText({ error: "rename_too_soon", rename_after: "soon" })).toBe("A name can change once in 30 days.");
	});
});
