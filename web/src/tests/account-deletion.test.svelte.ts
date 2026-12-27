// Deleting an account, and GitHub with the sign-up notices on the sign-in card (Product Kit sx0m).
import { mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AccountDeletionWait, DeleteAccount } from "../lib/components/account-deletion/index.js";
import { createI18n } from "../lib/components/i18n/index.js";
import { AccountRefusal, SignInCard } from "../lib/components/sign-in/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const settle = async () => {
	for (let i = 0; i < 4; i++) await new Promise((r) => setTimeout(r, 0));
};
async function show(card: unknown, props: Record<string, unknown>) {
	app = mount(card as never, { target: document.body, props } as never);
	await settle();
}
const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const text = () => document.body.textContent!.replace(/\s+/g, " ");
const press = (label: string) => [...document.querySelectorAll<HTMLElement>("button, a")].find((b) => b.textContent?.trim() === label);
const refuse = (code: string, status = 403) => new AccountRefusal(code, status);
const DUE = "2026-12-31T10:00:00Z";
const formatDate = (iso: string) => `<${iso}>`;

describe("SignInCard with GitHub", () => {
	const only = { email: false, google: false, github: true };

	it("links to the route or makes the call, and is the main button when it is the only way in", async () => {
		await show(SignInCard, { methods: only, githubHref: "/auth/github/start" });
		expect(press("Continue with GitHub")!.getAttribute("href")).toBe("/auth/github/start");
		expect(press("Continue with GitHub")!.className).toContain("bg-primary");
		expect(q("form")).toBeNull();
		await unmount(app!);
		const ongithub = vi.fn();
		await show(SignInCard, { methods: { ...only, google: true }, ongithub, googleHref: "/g" });
		expect(press("Continue with GitHub")!.className).not.toContain("bg-primary");
		press("Continue with GitHub")!.click();
		press("Continue with GitHub")!.click();
		await settle();
		expect(ongithub).toHaveBeenCalledTimes(1);
	});

	it("is not there for a product that does not say so", async () => {
		await show(SignInCard, { methods: { email: true, google: true }, googleHref: "/g", githubHref: "/auth/github/start", onsubmit: vi.fn() });
		expect(press("Continue with GitHub")).toBeUndefined();
	});

	it.each([
		["signup_invite_only", "info", "by invitation"],
		["signup_closed", "info", "cannot be made right now"],
		["signup_full", "info", "tomorrow"],
		["sign_in_first", "info", "Sign in the way you did before, then add this sign-in under “Sign-in methods”."],
		["account_blocked", "error", "This account is blocked."],
		["state", "error", "Something went wrong"],
	])("says why it was refused: %s", async (refusal, tone, sentence) => {
		await show(SignInCard, { methods: only, githubHref: "/x", refusal, contact: "help@example.com" });
		expect(q("[data-slot=notice]")!.dataset.tone).toBe(tone);
		expect(text()).toContain(sentence);
		expect(q("a[href='mailto:help@example.com']") !== null).toBe(refusal === "account_blocked");
	});

	it("says it for a refused password too, and the page's old refusal is gone", async () => {
		await show(SignInCard, { methods: { email: true, google: false }, onsubmit: () => Promise.reject(refuse("account_blocked")), refusal: "signup_full", contact: "help@example.com" });
		for (const [name, value] of [["email", "a@b.co"], ["password", "long enough"]]) {
			const input = q<HTMLInputElement>(`input[name=${name}]`)!;
			input.value = value;
			input.dispatchEvent(new Event("input", { bubbles: true }));
		}
		q("form")!.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
		await settle();
		expect(document.querySelectorAll("[data-slot=notice]")).toHaveLength(1);
		expect(text()).toContain("This account is blocked. Questions? Write to help@example.com");
	});
});

describe("DeleteAccount", () => {
	const personal = { id: "1", name: "octocat", personal: true };
	const acme = { id: "2", name: "acme", personal: false };
	const props = (more: Record<string, unknown> = {}) => ({
		days: 7,
		what: ["Your name and sign-in"],
		confirm: { name: "octocat" },
		plan: vi.fn(async () => ({ goes: [personal], need_owner: [] as unknown[] })),
		ondelete: vi.fn(async () => ({ deletion_at: DUE })),
		formatDate,
		...more,
	});
	async function type(value: string) {
		const input = q<HTMLInputElement>("form input")!;
		input.value = value;
		input.dispatchEvent(new Event("input", { bubbles: true }));
		await settle();
	}
	async function submit() {
		q("form")!.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
		await settle();
	}

	it("says what goes, asks for the name, and shows the date", async () => {
		const p = props();
		await show(DeleteAccount, p);
		expect(text()).toContain("7 days after you ask");
		expect(text()).toContain("Your name and sign-in");
		expect(text()).toContain("Your account (octocat)");
		expect(q<HTMLButtonElement>("button[type=submit]")!.disabled).toBe(true);
		await type("octokat");
		await submit();
		expect(p.ondelete).not.toHaveBeenCalled();
		expect(q("[data-slot=field-error]")!.textContent).toContain("not your account’s name");
		await type(" OctoCat ");
		await submit();
		expect(p.ondelete).toHaveBeenCalledWith(" OctoCat ");
		expect(q("form")).toBeNull();
		expect(document.activeElement!.textContent).toBe(`Your account will be deleted on <${DUE}>`);
	});

	it("has no form while an organization needs an owner, only what to do about each", async () => {
		await show(DeleteAccount, props({ plan: async () => ({ goes: [], need_owner: [acme, personal] }), orgHref: (o: { id: string }) => `/orgs/${o.id}` }));
		expect(q("form")).toBeNull();
		const lines = [...document.querySelectorAll("[data-slot=deletion-blocked] a")];
		expect(lines.map((a) => [a.getAttribute("href"), a.textContent])).toEqual([
			["/orgs/2", "acme: make someone else an owner, or delete it"],
			["/orgs/1", "Your account (octocat): remove the other people in it"],
		]);
	});

	it("shows who joined since the page opened", async () => {
		const plan = vi
			.fn()
			.mockResolvedValueOnce({ goes: [acme], need_owner: [] })
			.mockResolvedValueOnce({ goes: [], need_owner: [acme] });
		await show(DeleteAccount, props({ plan, ondelete: () => Promise.reject(refuse("organizations_need_owner", 409)) }));
		await type("octocat");
		await submit();
		expect(q("form")).toBeNull();
		expect(text()).toContain("acme: make someone else an owner");
		expect(document.activeElement).not.toBe(document.body);
		expect(document.activeElement!.contains(q("[data-slot=deletion-blocked]"))).toBe(true);
	});

	it("says so when the check after that refusal fails", async () => {
		const plan = vi
			.fn()
			.mockResolvedValueOnce({ goes: [], need_owner: [] })
			.mockRejectedValueOnce(refuse("network", 0))
			.mockResolvedValueOnce({ goes: [], need_owner: [] });
		await show(DeleteAccount, props({ plan, ondelete: () => Promise.reject(refuse("organizations_need_owner", 409)) }));
		await type("octocat");
		await submit();
		expect(q("form")).toBeNull();
		expect(q("[role=alert]")!.textContent).toContain("The server did not answer");
		expect(document.activeElement!.contains(q("[role=alert]"))).toBe(true);
		expect(document.activeElement).not.toBe(document.body);
		press("Check again")!.click();
		await settle();
		expect(document.activeElement).toBe(q("form input"));
		expect(q("[data-slot=notice]")).toBeNull();
	});

	it("asks to try again when nothing is in the way any more", async () => {
		const ondelete = vi.fn().mockRejectedValueOnce(refuse("organizations_need_owner", 409)).mockResolvedValueOnce({ deletion_at: DUE });
		await show(DeleteAccount, props({ ondelete }));
		await type("octocat");
		await submit();
		expect(q("[role=alert]")!.textContent).toContain("Your account was not deleted.");
		expect(document.activeElement).toBe(q("form input"));
		await submit();
		expect(text()).toContain(`Your account will be deleted on <${DUE}>`);
		expect(q("[role=alert]")).toBeNull();
	});

	it("does not ask twice while it checks again", async () => {
		const plan = vi.fn().mockResolvedValueOnce({ goes: [], need_owner: [] }).mockReturnValueOnce(new Promise(() => {}));
		const ondelete = vi.fn(() => Promise.reject(refuse("organizations_need_owner", 409)));
		await show(DeleteAccount, props({ plan, ondelete }));
		await type("octocat");
		await submit();
		await submit();
		expect(ondelete).toHaveBeenCalledTimes(1);
		expect(q("button[type=submit]")!.getAttribute("aria-busy")).toBe("true");
	});

	it.each([
		["invalid_input", "Check what you typed"],
		["account_leaving", "already set to be deleted"],
	])("has a sentence for %s", async (code, sentence) => {
		await show(DeleteAccount, props({ ondelete: () => Promise.reject(refuse(code, 400)) }));
		await type("octocat");
		await submit();
		expect(q("[role=alert]")!.textContent).toContain(sentence);
	});

	it("has no form until it could check, and checks again", async () => {
		const plan = vi.fn().mockRejectedValueOnce(refuse("network", 0)).mockResolvedValueOnce({ goes: [personal], need_owner: [] });
		await show(DeleteAccount, props({ plan }));
		expect(q("form")).toBeNull();
		expect(q("[role=alert]")).not.toBeNull();
		press("Check again")!.click();
		await settle();
		expect(q("form")).not.toBeNull();
	});

	it("takes a password, without a plan for a product with no organizations", async () => {
		await show(DeleteAccount, props({ confirm: "password", plan: undefined, days: 1, ondelete: () => Promise.reject(refuse("wrong_password", 401)) }));
		expect(text()).toContain("1 day after you ask");
		expect(q<HTMLInputElement>("form input")!.type).toBe("password");
		await type("not this one");
		await submit();
		expect(q("[data-slot=field-error]")!.textContent).toBe("That is not your password.");
		expect(q("[data-slot=notice]")).toBeNull();
		expect(document.activeElement).toBe(q("form input"));
	});
});

describe("AccountDeletionWait", () => {
	it("keeps the account once, and signs out", async () => {
		const onkeep = vi.fn(async () => {}), onsignout = vi.fn(async () => {});
		await show(AccountDeletionWait, { deletionAt: DUE, onkeep, onsignout, formatDate });
		expect(q("h1")!.textContent).toBe(`Your account will be deleted on <${DUE}>`);
		press("Keep my account")!.click();
		press("Keep my account")!.click();
		await settle();
		press("Sign out")!.click(); // the card is on its way out
		await settle();
		expect([onkeep.mock.calls.length, onsignout.mock.calls.length]).toEqual([1, 0]);
	});

	it("offers only sign out once the date has passed, and tries again after a failure", async () => {
		const onkeep = vi.fn().mockRejectedValueOnce(refuse("network", 0)).mockRejectedValueOnce(refuse("deletion_started", 409));
		const onsignout = vi.fn(async () => {});
		await show(AccountDeletionWait, { deletionAt: DUE, onkeep, onsignout });
		expect(q("h1")!.textContent).toMatch(/on .*2026/);
		press("Keep my account")!.click();
		await settle();
		press("Keep my account")!.click();
		await settle();
		expect(press("Keep my account")).toBeUndefined();
		expect(q("[role=alert]")!.textContent).toContain("can no longer be kept");
		press("Sign out")!.click();
		await settle();
		expect(onsignout).toHaveBeenCalledTimes(1);
	});

	it("follows the language", async () => {
		const i18n = createI18n({ key: "test.locale", base: { a: "a" }, locales: { "zh-CN": { a: "a" } } });
		try {
			await i18n.setLocale("zh-CN");
			await show(AccountDeletionWait, { deletionAt: DUE, onkeep: vi.fn(), onsignout: vi.fn() });
			expect(q("h1")!.textContent).toMatch(/2026年12月31日|2027年1月1日/);
			expect(press("保留我的账户")).toBeDefined();
		} finally {
			await i18n.setLocale("en");
			localStorage.clear();
		}
	});
});
