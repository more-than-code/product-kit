// The sign-in methods on an account, and the refusals of an outside sign-in (Product Kit xi9a).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { kitText, setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import { AccountRefusal, accountErrorText } from "../lib/components/sign-in/index.js";
import { SignInMethodsCard, signInMethodsText, type AccountMethods } from "../lib/components/sign-in-methods/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	setKitTable(en);
});

const settle = async () => {
	for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
	flushSync();
};
const google = { provider: "google", label: "ada@gmail.example" };
const github = { provider: "github", label: "octocat" };
const refuse = (code: string) => new AccountRefusal(code, 403);

/** Shows the card; the returned props are live, as a page's are. */
async function show(methods: Partial<AccountMethods>, props: Record<string, unknown> = {}) {
	const live = $state({
		methods: { password: true, identities: [], fresh: true, ...methods } as AccountMethods,
		providers: ["github", "google"],
		email: "ada@example.com",
		onadd: vi.fn(async () => {}),
		onremove: vi.fn(async () => {}),
		onsigninagain: vi.fn(async () => {}),
		...props,
	});
	app = mount(SignInMethodsCard, { target: document.body, props: live });
	await settle();
	return live;
}
const all = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)];
const dialog = () => document.querySelector<HTMLElement>("[role=alertdialog]");
const named = (name: string) => all("button, a").find((b) => (b.getAttribute("aria-label") ?? b.textContent?.trim()) === name && !dialog()?.contains(b));
const inDialog = (name: string) => [...dialog()!.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === name);
const press = async (button: HTMLElement | undefined) => {
	button!.click();
	await settle();
};
const field = () => dialog()?.querySelector<HTMLInputElement>("input[name=password]");
const type = async (value: string) => {
	field()!.value = value;
	field()!.dispatchEvent(new Event("input", { bubbles: true }));
	await settle();
};
const text = () => document.body.textContent!.replace(/\s+/g, " ");
const row = (provider: string) => document.querySelector(`[data-provider=${provider}]`)?.textContent?.replace(/\s+/g, " ").trim();

describe("SignInMethodsCard", () => {
	it("lists the password, what is on the account and what can be added", async () => {
		await show({ identities: [google] }, { passwordHref: "/settings/password" });
		expect(text()).toContain("Password ada@example.com");
		expect(named("Change password")!.getAttribute("href")).toBe("/settings/password");
		expect(row("google")).toBe("Google ada@gmail.example Remove");
		expect(row("github")).toBe("GitHub Not added Add");
	});

	it("shows two identities of one provider as one row, and a provider the product stopped offering", async () => {
		await show({ identities: [google, { provider: "google", label: "work@corp.example" }, github] }, { providers: ["google"] });
		expect(row("google")).toBe("Google ada@gmail.example, work@corp.example Remove");
		expect(row("github")).toBe("GitHub octocat Remove");
	});

	it("has one order whatever the product passes, with an icon on each row", async () => {
		await show({ identities: [{ provider: "acme", label: "" }, github] }, { providers: ["github", "apple", "google"] });
		const rows = all("[data-slot=settings-row]");
		expect(rows.map((r) => r.dataset.provider ?? "password")).toEqual(["google", "apple", "github", "acme", "password"]);
		expect(rows[0].querySelector("img")!.src.startsWith("data:image/webp;base64,")).toBe(true);
		expect(rows[2].querySelector("svg[data-logo=github]")).not.toBeNull();
		// Apple allows its logo inside its own button only.
		expect(rows[1].querySelector("img")).toBeNull();
		expect(rows.slice(1).map((r) => r.querySelector("svg")?.getAttribute("aria-hidden"))).toEqual(["true", "true", "true", "true"]);
	});

	it("does not offer to remove the only way in, and says why", async () => {
		const props = await show({ password: false, identities: [google] }, { passwordHref: "/set" });
		expect(named("Remove Google")).toBeUndefined();
		expect(text()).toContain("This is your only way to sign in.");
		expect(text()).toContain("Password Not set");
		expect(named("Set a password")).toBeDefined();
		props.methods = { password: false, identities: [google, github], fresh: true };
		await settle();
		expect(named("Remove Google")).toBeDefined();
		expect(text()).not.toContain("only way");
	});

	it("adds at once with a fresh session, once, and stays busy while the browser leaves", async () => {
		const { onadd } = await show({});
		await press(named("Add Google"));
		await press(named("Add Google"));
		await press(named("Add GitHub"));
		expect(onadd.mock.calls).toEqual([["google", ""]]);
		expect(dialog()).toBeNull();
		expect(named("Add Google")!.getAttribute("aria-busy")).toBe("true");
	});

	it("asks for the password when the session is older, and says when it is wrong", async () => {
		const onadd = vi.fn().mockRejectedValueOnce(refuse("wrong_password")).mockResolvedValue(undefined);
		await show({ fresh: false }, { onadd });
		await press(named("Add GitHub"));
		expect(dialog()!.textContent).toContain("Enter your password first. Then you sign in with GitHub.");
		await press(inDialog("Continue"));
		expect(onadd).not.toHaveBeenCalled();
		expect(dialog()!.textContent).toContain("Enter your password.");
		expect(document.activeElement).toBe(field());
		await type("wrong");
		await press(inDialog("Continue"));
		expect(dialog()!.textContent).toContain("That is not your password.");
		await type("right one");
		dialog()!.querySelector("form")!.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
		await settle();
		expect(onadd.mock.calls).toEqual([["github", "wrong"], ["github", "right one"]]);
	});

	it("confirms a removal, then says it is gone and puts the focus back on the row", async () => {
		const props = await show({ identities: [google] });
		props.onremove = vi.fn(async () => {
			props.methods = { password: true, identities: [], fresh: true };
		});
		await settle();
		await press(named("Remove Google"));
		expect(dialog()!.textContent).toContain("Remove Google?");
		expect(dialog()!.textContent).toContain("Your other devices are signed out.");
		expect(field()).toBeFalsy();
		expect(props.onremove).not.toHaveBeenCalled();
		await press(inDialog("Remove"));
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(props.onremove).toHaveBeenCalledWith("google", "");
		expect(document.querySelector("[role=status]")!.textContent).toBe("Google removed");
		await vi.waitFor(() => expect(document.activeElement).toBe(named("Add Google")));
	});

	it("keeps the dialog open with the reason when a removal fails, and drops it on Cancel", async () => {
		await show({ identities: [google], fresh: false }, { onremove: () => Promise.reject(refuse("network")) });
		await press(named("Remove Google"));
		await type("my password");
		await press(inDialog("Remove"));
		expect(dialog()!.textContent).toContain("The server did not answer.");
		await press(inDialog("Cancel"));
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(text()).not.toContain("The server did not answer.");
		await press(named("Remove Google"));
		expect(field()!.value).toBe("");
	});

	it("asks for a new sign-in on an account without a password", async () => {
		const { onadd, onsigninagain } = await show({ password: false, identities: [google], fresh: false });
		await press(named("Add GitHub"));
		expect(dialog()!.textContent).toContain("Sign in again first");
		expect(field()).toBeFalsy();
		await press(inDialog("Sign in"));
		expect(onsigninagain).toHaveBeenCalledOnce();
		expect(onadd).not.toHaveBeenCalled();
	});

	it.each([
		[true, "Enter your password first."],
		[false, "Sign in again first"],
	])("asks after all when the session got too old on the open page (password: %s)", async (password, asked) => {
		const onadd = vi.fn().mockRejectedValueOnce(refuse("proof_needed")).mockResolvedValue(undefined);
		await show({ password, identities: [google] }, { onadd });
		await press(named("Add GitHub"));
		expect(dialog()!.textContent).toContain(asked);
		expect(dialog()!.querySelector("[data-slot=notice]")).toBeNull();
		if (password) {
			await type("right one");
			await press(inDialog("Continue"));
			expect(onadd).toHaveBeenLastCalledWith("github", "right one");
		}
	});

	it("says why the provider's callback was refused, until the next try", async () => {
		await show({}, { refusal: "identity_taken" });
		expect(text()).toContain("That sign-in already belongs to another account here.");
		await press(named("Add Google"));
		expect(text()).not.toContain("already belongs");
	});
});

describe("signInMethodsText", () => {
	const methods = { password: true, identities: [google, { provider: "google", label: "" }, { provider: "acme", label: "" }], fresh: false };

	it("names each method once, in the kit's order and the page's language", () => {
		expect(signInMethodsText(methods)).toBe("Google, acme, Password");
		expect(signInMethodsText({ ...methods, identities: [{ provider: "apple", label: "" }] })).toBe("Apple, Password");
		expect(signInMethodsText({ ...methods, password: false })).toBe("Google, acme");
		setKitTable(zhCN);
		expect(signInMethodsText(methods)).toBe("Google、acme、密码");
	});
});

describe("accountErrorText", () => {
	it("has a sentence of its own for each refusal of an outside sign-in", () => {
		const codes = ["sign_in_first", "identity_unverified", "identity_conflict", "identity_taken", "wrong_account", "proof_needed", "last_method"];
		const sentences = codes.map((code) => accountErrorText({ code }));
		expect(new Set([...sentences, kitText("error_general")]).size).toBe(codes.length + 1);
		expect(sentences[0]).toContain("Sign in the way you did before");
	});
});
