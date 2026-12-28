// A project's people, its visibility, an organization's members, and an account that becomes an organization.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { orgErrorText } from "../lib/components/handle-field/index.js";
import { kitEnglish } from "../lib/components/i18n/index.js";
import { AccountToOrg, MemberList, projectErrorText, ProjectVisibility, type ProjectPerson } from "../lib/components/project-people/index.js";
import Fixture from "./ProjectPeopleFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const settle = async () => {
	for (let i = 0; i < 5; i++) await tick();
	await new Promise((r) => setTimeout(r, 20));
	flushSync();
};
function show(component: unknown, props: Record<string, unknown>) {
	app = mount(component as never, { target: document.body, props } as never);
	flushSync();
}
const button = (text: string) => [...document.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") ?? b.textContent)?.trim() === text)!;
const press = async (text: string) => {
	button(text).click();
	await settle();
};
const dialog = () => document.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
const alert = () => document.querySelector("[role=alert]")?.textContent?.trim();
const rows = () => [...document.querySelectorAll<HTMLElement>("[data-slot=person-row]")];
const row = (name: string) => rows().find((r) => r.textContent?.includes(name))!;
async function pick(select: HTMLSelectElement, value: string) {
	select.value = value;
	select.dispatchEvent(new Event("change", { bubbles: true }));
	await settle();
}
const field = (label: string) => document.getElementById([...document.querySelectorAll("label")].find((l) => l.textContent?.trim() === label)!.htmlFor) as HTMLInputElement & HTMLSelectElement;
async function type(input: HTMLInputElement, value: string) {
	input.value = value;
	input.dispatchEvent(new Event("input", { bubbles: true }));
	await settle();
}
const send = async () => {
	dialog()!.querySelector("form")!.requestSubmit();
	await settle();
};

const ann: ProjectPerson = { id: "1", name: "Ann", email: "ann@example.com", role: "admin", source: "org", own: "", you: true };
const ben: ProjectPerson = { id: "2", name: "Ben", role: "viewer", source: "project", own: "viewer" };
const cy: ProjectPerson = { id: "3", name: "Cy", role: "admin", source: "project", own: "admin" };
const demo: ProjectPerson = { id: "9", name: "Demo", role: "admin", source: "outside", own: "" };
const dee = { id: "4", name: "Dee", email: "dee@example.com" };

describe("ProjectPeople", () => {
	it("shows who is on the project, as what, and from where", () => {
		show(Fixture, { start: [ann, ben, demo], visibility: "org_view" });
		expect(document.querySelector("[data-slot=people-everyone]")?.textContent).toContain("Everyone in acme can view");
		expect(row("Ann").textContent).toMatch(/you.*ann@example\.com.*Owner or admin of acme.*Admin/s);
		expect(row("Demo").textContent).toMatch(/Outside.*Not in acme.*Admin/s);
		// Only a role given on the project can change, and only a given one can go.
		expect(rows().map((r) => !!r.querySelector("select"))).toEqual([false, true, false]);
		expect(rows().map((r) => r.querySelector("button")?.getAttribute("aria-label") ?? null)).toEqual([null, "Remove Ben", "Remove Demo"]);
	});

	it("never says that the access of an owner of the organization ends with their role", async () => {
		// `Access` answers "project" for them when their own role is admin too: they look like anybody else.
		show(Fixture, { start: [ann, cy] });
		await press("Remove Cy");
		expect(dialog()?.textContent).toContain("The role ends. Without a role, only owners and admins of acme can open web.");
		expect(dialog()?.textContent).not.toMatch(/access/i);
	});

	it("gives the focus back to the role after a change, unless the person went on", async () => {
		// A browser takes the focus from a control that is disabled; jsdom does not.
		const onrole = vi.fn(async () => (document.activeElement as HTMLElement).blur());
		show(Fixture, { start: [ann, ben, cy], onrole });
		const select = row("Ben").querySelector("select")!;
		select.focus();
		await pick(select, "admin");
		expect(onrole).toHaveBeenCalledOnce();
		expect(document.activeElement).toBe(select);

		onrole.mockImplementation(async () => button("Remove Cy").focus());
		await pick(select, "admin");
		expect(onrole).toHaveBeenCalledTimes(2);
		expect(document.activeElement).toBe(button("Remove Cy"));
	});

	it("gives somebody who does not manage it the list, and only their own way out", async () => {
		const onremove = vi.fn(async () => {});
		show(Fixture, { start: [cy, { ...ben, you: true }], manages: false, onremove });
		expect(document.querySelector("select")).toBeNull();
		expect([...document.querySelectorAll("button")].map((b) => b.textContent?.trim())).toEqual(["Leave"]);
		await press("Leave");
		expect(dialog()?.textContent).toMatch(/Leave web\?.*The role ends\. Without a role, only owners and admins of acme can open web\./s);
		expect(onremove).not.toHaveBeenCalled();
		await press("Yes, leave");
		expect(onremove).toHaveBeenCalledOnce();
	});

	it("shows an email only where the answer has one", () => {
		show(Fixture, { start: [ann, ben, { ...cy, name: "", email: null }], manages: false });
		expect(row("Ben").textContent).not.toContain("@");
		expect(rows()[2].textContent).toContain("No name yet");
	});

	it("changes a role, and goes back to the one that holds when it is refused", async () => {
		show(Fixture, { start: [ben, cy] });
		await pick(row("Ben").querySelector("select")!, "member");
		expect(row("Ben").querySelector("select")!.value).toBe("member");
		await unmount(app!);
		show(Fixture, { start: [ben], onrole: () => Promise.reject({ error: "forbidden" }) });
		const select = row("Ben").querySelector("select")!;
		await pick(select, "admin");
		expect([select.value, select.disabled]).toEqual(["viewer", false]);
		expect(alert()).toBe("You can't do this here. Ask an admin of the project.");
	});

	it("leaves the own role to others", () => {
		show(Fixture, { start: [{ ...cy, you: true }] });
		expect(document.querySelector("li select")).toBeNull();
		expect(button("Leave")).toBeTruthy();
	});

	it("shows the product's own role as it is, and its own actions", async () => {
		const onselect = vi.fn();
		const actions = (p: ProjectPerson) => (p.fixedRole ? [] : [{ label: "Make owner", onselect }]);
		show(Fixture, { start: [{ ...cy, fixedRole: "Owner" }, ben], actions });
		expect(row("Cy").textContent).toContain("Owner");
		expect(row("Cy").querySelector("select, button")).toBeNull();
		expect(row("Ben").querySelector("[aria-label='More actions for Ben']")).toBeTruthy();
		await unmount(app!);
		show(Fixture, { start: [{ ...cy, you: true, fixedRole: "Owner" }], manages: false });
		expect(document.querySelector("li button")).toBeNull();
	});

	it("offers only the product's roles, and keeps one from before", () => {
		show(Fixture, { start: [ben, { ...cy, own: "member", role: "member" }], roles: ["admin", "viewer"] });
		const options = (name: string) => [...row(name).querySelectorAll("option")].map((o) => o.value);
		expect(options("Ben")).toEqual(["admin", "viewer"]);
		expect(options("Cy")).toEqual(["member", "admin", "viewer"]);
	});

	it("asks before it removes, says what stays, and moves the focus from the button that went", async () => {
		show(Fixture, { start: [ann, ben], visibility: "org_view" });
		await press("Remove Ben");
		expect(dialog()?.textContent).toMatch(/Remove Ben from web\?.*web stays open to everyone in acme/s);
		await press("Yes, remove");
		expect(rows()).toHaveLength(1);
		expect(dialog()).toBeNull();
		expect(document.activeElement?.textContent).toBe("People");
	});

	it("keeps the question open when the removal is refused", async () => {
		show(Fixture, { start: [ann, ben], onremove: () => Promise.reject({ error: "not_project_member" }) });
		await press("Remove Ben");
		await press("Yes, remove");
		expect(alert()).toContain("no role of their own here any more");
		expect(rows()).toHaveLength(2);
	});

	it("adds somebody of the organization, with the least role unless another is chosen", async () => {
		const onadd = vi.fn(async () => {});
		show(Fixture, { start: [ann], candidates: [dee], onadd });
		await press("Add people");
		expect([...field("Person").options].map((o) => o.textContent)).toEqual(["Choose a person", "Dee (dee@example.com)"]);
		expect(dialog()?.textContent).toContain("Only an owner or admin of acme can invite somebody new.");
		expect(field("Role").value).toBe("viewer");
		await send();
		expect(onadd).not.toHaveBeenCalled();
		await pick(field("Person"), "p:4");
		await pick(field("Role"), "member");
		expect(dialog()?.textContent).toContain("Can work here");
		await send();
		expect(onadd).toHaveBeenCalledExactlyOnceWith(dee, "member");
		expect(dialog()).toBeNull();
	});

	it("invites somebody new, says that they join the organization, and keeps the form when refused", async () => {
		const oninvite = vi.fn().mockRejectedValueOnce({ error: "rate_limited" }).mockResolvedValueOnce(undefined);
		show(Fixture, { start: [ann], candidates: [dee], oninvite });
		await press("Add people");
		await pick(field("Person"), "new");
		expect(dialog()?.textContent).toContain("They also become a member of acme.");
		expect(field("Email address").type).toBe("email");
		await type(field("Email address"), " new@example.com ");
		await send();
		expect(alert()).toBe("Too many tries. Wait a while and try again.");
		expect(field("Email address").value).toContain("new@example.com");
		await send();
		expect(oninvite).toHaveBeenLastCalledWith("new@example.com", "viewer");
		expect(dialog()).toBeNull();
	});

	it("goes straight to the invitation when everybody is on the project, and says so without one", async () => {
		show(Fixture, { start: [ann], oninvite: vi.fn(), inviteLabel: "GitHub login" });
		await press("Add people");
		expect(field("GitHub login").type).toBe("text");
		await unmount(app!);
		document.body.innerHTML = "";
		show(Fixture, { start: [ann] });
		await press("Add people");
		expect(dialog()?.textContent).toContain("Everyone in acme has a role here already.");
		expect(dialog()?.querySelector("form")).toBeNull();
	});

	it("turns the person's account into an organization first, and goes on in the same dialog", async () => {
		show(Fixture, { start: [ann], turns: true, oninvite: vi.fn() });
		await press("Add people");
		expect(dialog()?.textContent).toMatch(/Turn your account into an organization\?.*can't be undone/s);
		expect(field("Name of the organization").value).toBe("ann");
		await send();
		expect(dialog()?.textContent).toContain("Add people to web");
		expect(dialog()?.textContent).toContain("They also become a member of acme-new.");
		expect(dialog()?.contains(document.activeElement)).toBe(true);
	});

	it("closes that dialog when the product does not go on in it", async () => {
		show(Fixture, { start: [ann], account: { name: "", onconvert: async () => {} } });
		await press("Add people");
		await type(field("Name of the organization"), "acme");
		await send();
		expect(dialog()).toBeNull();
	});
});

describe("ProjectVisibility", () => {
	const props = { value: "private", project: "web", org: "acme", manages: true };
	const radios = () => [...document.querySelectorAll<HTMLButtonElement>("[role=radio]")];

	it("says what a choice changes and asks before it saves", async () => {
		const onchange = vi.fn(async () => {});
		show(ProjectVisibility, { ...props, notes: { org_view: "They see its logs too." }, onchange });
		expect(radios().map((r) => r.getAttribute("aria-checked"))).toEqual(["true", "false", "false"]);
		radios()[1].click();
		await settle();
		expect(dialog()?.textContent).toMatch(/Let everyone in acme view web\?.*can look, but change nothing.*They see its logs too\./s);
		expect(onchange).not.toHaveBeenCalled();
		await press("Cancel");
		expect(radios()[0].getAttribute("aria-checked")).toBe("true");
		radios()[2].click();
		await settle();
		await press("Yes, change");
		expect(onchange).toHaveBeenCalledExactlyOnceWith("org_work");
		expect(dialog()).toBeNull();
	});

	it("shows a refusal in the question and leaves the choice", async () => {
		show(ProjectVisibility, { ...props, value: "org_view", onchange: () => Promise.reject({ error: "forbidden" }) });
		radios()[0].click();
		await settle();
		expect(dialog()?.textContent).toContain("Make web private?");
		await press("Yes, change");
		expect(alert()).toContain("Ask an admin of the project");
		expect(radios()[1].getAttribute("aria-checked")).toBe("true");
	});

	it("offers the product's values, and the current one", () => {
		show(ProjectVisibility, { ...props, values: ["private", "org_view"], onchange: vi.fn() });
		expect(radios().map((r) => r.id.split("-").pop())).toEqual(["private", "org_view"]);
	});

	it.each([
		["somebody who does not manage it", { manages: false, value: "org_view" }, "Everyone in acme can view"],
		["an account's project", { account: true }, "Only you"],
	])("is one line for %s", (_, extra, line) => {
		show(ProjectVisibility, { ...props, onchange: vi.fn(), ...extra });
		expect(radios()).toEqual([]);
		expect(document.body.textContent).toContain(line);
	});
});

describe("MemberList", () => {
	const members = [{ id: 1, name: "Ann", role: "owner", you: true }, { id: 2, name: "Ben", email: "ben@example.com", role: "member" }];

	it("shows names and roles, an email only where the answer has one, and the product's actions", () => {
		show(MemberList, { members, actions: (m: { you?: boolean }) => (m.you ? [] : [{ label: "Remove" }]) });
		expect(document.querySelector("ul")?.getAttribute("aria-label")).toBe("Members");
		expect(row("Ann").textContent).toMatch(/you.*Owner/s);
		expect(row("Ann").textContent).not.toContain("@");
		expect(row("Ben").textContent).toMatch(/ben@example\.com.*Member/s);
		expect([...document.querySelectorAll("button")].map((b) => b.getAttribute("aria-label"))).toEqual(["More actions for Ben"]);
	});
});

describe("AccountToOrg", () => {
	it("sends the name, shows a refusal at the box, and closes when it is done", async () => {
		const onconvert = vi.fn().mockRejectedValueOnce({ error: "name_unavailable" }).mockResolvedValueOnce(undefined);
		show(AccountToOrg, { name: "ann", onconvert, note: "Its servers stay connected." });
		await press("Turn into an organization");
		expect(dialog()?.textContent).toContain("Its servers stay connected.");
		await type(field("Name of the organization"), "acme");
		await send();
		expect(alert()).toBe("This name is not available.");
		await send();
		expect(onconvert).toHaveBeenLastCalledWith("acme");
		expect(dialog()).toBeNull();
	});
});

describe("projectErrorText", () => {
	it("has its own sentence for every refusal of server/project, and org's for the rest", () => {
		const codes = ["not_found", "forbidden", "not_project_member", "not_in_org", "already_project_member", "invalid_input", "invite_invalid", "personal_org", "rate_limited"];
		const texts = codes.map((error) => projectErrorText({ error }));
		expect(new Set(texts).size).toBe(codes.length);
		expect(texts).not.toContain(kitEnglish.error_general);
		expect(projectErrorText({ error: "org_limit" })).toBe(orgErrorText({ error: "org_limit" }));
		expect(orgErrorText({ error: "not_personal_org" })).toBe("This is an organization already.");
	});
});
