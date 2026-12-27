// The sign-in methods on an account, and the refusals of an outside sign-in (Product Kit xi9a).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { kitText, setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import { AccountRefusal, accountErrorText } from "../lib/components/sign-in/index.js";
import { SignInMethodsCard, SignInMethodsHelp, signInMethodsText, type AccountMethods } from "../lib/components/sign-in-methods/index.js";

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

	describe("a second address with a password", () => {
		const emailRow = () => text().match(/Email and password (.*?) (Add|Change)/)?.[1];
		const address = () => dialog()?.querySelector<HTMLInputElement>("input[name=email]");
		const typeAddress = async (value: string) => {
			address()!.value = value;
			address()!.dispatchEvent(new Event("input", { bubbles: true }));
			await settle();
		};
		const outside = { password: false, identities: [google] };

		it("asks for an address, the account's own first, and says where the link went", async () => {
			const onaddemail = vi.fn(async () => {});
			const { onadd } = await show(outside, { onaddemail, passwordHref: "/set" });
			expect(emailRow()).toBe("Not added");
			expect(named("Set a password")).toBeUndefined();
			await press(named("Add email and password"));
			expect(address()!.value).toBe("ada@example.com");
			expect(dialog()!.textContent).toContain("The main email of your account stays the same.");
			await typeAddress("not an address");
			await press(inDialog("Send a link"));
			expect(onaddemail).not.toHaveBeenCalled();
			expect(dialog()!.textContent).toContain("Enter a valid email address.");
			expect(document.activeElement).toBe(address());
			await typeAddress(" ada@work.example ");
			await press(inDialog("Send a link"));
			expect(onaddemail.mock.calls).toEqual([["ada@work.example"]]);
			await vi.waitFor(() => expect(dialog()).toBeNull());
			expect(document.querySelector("[data-slot=notice]")!.textContent).toContain("We’re sending an email to ada@work.example.");
			await vi.waitFor(() => expect(document.activeElement).toBe(named("Add email and password")));
			expect(onadd).not.toHaveBeenCalled();
			await press(named("Add GitHub"));
			expect(text()).not.toContain("We’re sending");
		});

		it("keeps the dialog open with the reason, a daily limit's wait too", async () => {
			const onaddemail = vi.fn(async () => {}).mockRejectedValueOnce(refuse("invalid")).mockRejectedValueOnce(new AccountRefusal("rate_limited", 429, 14 * 3600));
			await show(outside, { onaddemail });
			await press(named("Add email and password"));
			await press(inDialog("Send a link"));
			expect(dialog()!.textContent).toContain("Enter a valid email address.");
			await press(inDialog("Send a link"));
			expect(dialog()!.textContent).toContain("Try again in 14 hours.");
			expect(dialog()!.textContent).not.toContain("Enter a valid email address.");
		});

		it("asks for a new sign-in when the session is older, also when only the server knows", async () => {
			const onaddemail = vi.fn().mockRejectedValue(refuse("proof_needed"));
			const { onsigninagain } = await show(outside, { onaddemail });
			await press(named("Add email and password"));
			await press(inDialog("Send a link"));
			expect(dialog()!.textContent).toContain("Sign in again first");
			expect(address()).toBeFalsy();
			await press(inDialog("Sign in"));
			expect(onsigninagain).toHaveBeenCalledOnce();
			expect(onaddemail).toHaveBeenCalledOnce();
		});

		it("shows the added address on a row of its own, and removes it", async () => {
			const props = await show({ identities: [google], added_email: "ada@work.example" }, { onaddemail: async () => {}, passwordHref: "/password" });
			expect(emailRow()).toBe("ada@example.com");
			expect(named("Add email and password")).toBeUndefined();
			expect(row("email")).toBe("Second email ada@work.example Remove");
			const titles: string[] = [];
			props.onremove = vi.fn(async () => {
				props.methods = { password: true, identities: [google], fresh: true };
				await settle();
				titles.push(dialog()!.textContent!);
			});
			await settle();
			await press(named("Remove ada@work.example"));
			expect(dialog()!.textContent).toContain("ada@work.example will no longer sign you in to this account.");
			expect(dialog()!.textContent).toContain("use “Forgot your password?” to choose a new one");
			await press(inDialog("Remove"));
			await vi.waitFor(() => expect(dialog()).toBeNull());
			expect(titles[0]).toContain("Remove ada@work.example?");
			expect(props.onremove).toHaveBeenCalledWith("email", "");
			expect(row("email")).toBeUndefined();
			expect(document.querySelector("[role=status].sr-only")!.textContent).toBe("ada@work.example removed");
		});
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

it("links to the product's help page, when it has one", async () => {
	const live = await show({});
	expect(document.querySelector("a[href='/help/sign-in']")).toBeNull();
	live.helpHref = "/help/sign-in";
	flushSync();
	expect(document.querySelector("a[href='/help/sign-in']")!.textContent).toContain("How more than one way in works");
});

describe("SignInMethodsHelp", () => {
	const show = async () => {
		app = mount(SignInMethodsHelp, { target: document.body, props: { providers: ["github", "google"] } });
		await settle();
		return [...document.querySelectorAll("h2, p")].map((el) => el.textContent!.trim());
	};

	it("names the product's ways in, the main email and the rule on two accounts", async () => {
		const words = await show();
		expect(document.querySelectorAll("section > h2")).toHaveLength(4);
		expect(words).toContain("You can sign in to the same account in more than one way: Google, GitHub, email and password. Each can have a different email address. The same button as before opens the account you have, on the sign-up page too.");
		expect(words.join(" ")).toContain("Your main email is the one you signed up with");
		expect(words.join(" ")).toContain("Two accounts can’t be merged.");
	});

	it("speaks the page's language", async () => {
		setKitTable(zhCN);
		expect(await show()).toContain("你可以用多种方式登录同一个账户：Google、GitHub、邮箱和密码。每种方式可以使用不同的邮箱。点击之前用过的登录按钮，会打开你已有的账户，在注册页面也一样。");
	});
});

describe("accountErrorText", () => {
	it("has a sentence of its own for each refusal of an outside sign-in", () => {
		const codes = ["sign_in_first", "identity_unverified", "identity_conflict", "identity_taken", "wrong_account", "proof_needed", "last_method", "has_password"];
		const sentences = codes.map((code) => accountErrorText({ code }));
		expect(new Set([...sentences, kitText("error_general")]).size).toBe(codes.length + 1);
		expect(sentences[0]).toContain("Sign in the way you did before");
	});
});
