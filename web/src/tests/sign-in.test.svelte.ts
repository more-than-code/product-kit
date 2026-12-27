// The account pages' cards (Product Kit 2ody): sign in, sign up, forgot, and the page a mailed link opens.
import { createRawSnippet, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createI18n } from "../lib/components/i18n/index.js";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import {
	AccountRefusal,
	accountErrorText,
	ForgotPasswordCard,
	PASSWORD_MIN,
	postAccount,
	SetPasswordCard,
	SignInCard,
	SignUpCard,
} from "../lib/components/sign-in/index.js";
import { csrfFetch } from "../lib/index.js";

let app: Record<string, unknown> | undefined;
beforeEach(() => history.replaceState(null, "", "/"));
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

const TOKEN = `dbl_${"a".repeat(43)}`;
const OTHER = `dbl_${"b".repeat(43)}`;
const GOOD = "correct horse battery";
const settle = async () => {
	for (let i = 0; i < 4; i++) await new Promise((r) => setTimeout(r, 0));
};
const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const input = (name: string) => q<HTMLInputElement>(`input[name=${name}]:not([aria-hidden])`)!;
const view = () => q("[data-slot=account-card]")!.dataset.view;
const heading = () => q("h1")!;
const alert = () => q("[role=alert]")?.textContent?.trim() ?? "";
const press = (text: string) => [...document.querySelectorAll<HTMLElement>("button, a")].find((b) => b.textContent?.trim() === text)!;
const refuse = (code: string, retryAfter?: number) => new AccountRefusal(code, 401, retryAfter);
function deferred<T = void>() {
	let resolve!: (value: T) => void, reject!: (error: unknown) => void;
	const promise = new Promise<T>((a, b) => ((resolve = a), (reject = b)));
	return { promise, resolve, reject };
}

async function show(card: unknown, props: Record<string, unknown>) {
	app = mount(card as never, { target: document.body, props } as never);
	await settle();
}
function type(name: string, value: string) {
	input(name).value = value;
	input(name).dispatchEvent(new Event("input", { bubbles: true }));
}
async function submit() {
	const event = new SubmitEvent("submit", { bubbles: true, cancelable: true });
	q("form")!.dispatchEvent(event);
	expect(event.defaultPrevented).toBe(true);
	await settle();
}

describe("postAccount", () => {
	const answer = (status: number, body: string, headers: Record<string, string> = {}) =>
		vi.fn<typeof fetch>(async () => new Response(body, { status, headers }));

	it("posts JSON with the session cookie and the product's write header, and gives the answer or an envelope's payload", async () => {
		const send = answer(200, '{"email":"a@b.co"}');
		expect(await postAccount("/x", { token: "t" }, csrfFetch("X-Test", send))).toEqual({ email: "a@b.co" });
		const [url, init] = send.mock.calls[0];
		expect([url, init!.method, init!.credentials, init!.body]).toEqual(["/x", "POST", "same-origin", '{"token":"t"}']);
		expect([...new Headers(init!.headers)]).toEqual([["content-type", "application/json"], ["x-test", "1"]]);
		expect(await postAccount("/x", {}, answer(200, '{"code":"ok","msg":"","payload":{"next":"/a"}}'))).toEqual({ next: "/a" });
	});

	it("rejects a 401 as a refusal and goes nowhere", async () => {
		const before = location.href;
		await expect(postAccount("/x", {}, answer(401, '{"error":"invalid_credentials"}'))).rejects.toMatchObject({ code: "invalid_credentials", status: 401 });
		await expect(postAccount("/x", {}, answer(401, '{"code":"invalid_token","msg":"used","payload":null}'))).rejects.toMatchObject({ code: "invalid_token" });
		expect(location.href).toBe(before);
	});

	it("reads how long to wait from the header, else the answer", async () => {
		await expect(postAccount("/x", {}, answer(429, '{"error":"rate_limited"}', { "Retry-After": "90" }))).rejects.toMatchObject({ retryAfter: 90 });
		await expect(postAccount("/x", {}, answer(429, '{"error":"rate_limited","retryAfter":30}'))).rejects.toMatchObject({ retryAfter: 30 });
		await expect(postAccount("/x", {}, answer(429, '{"error":"rate_limited"}'))).rejects.toMatchObject({ retryAfter: undefined });
	});

	it("tells no answer from an answer it can't read", async () => {
		await expect(postAccount("/x", {}, vi.fn(async () => Promise.reject(new TypeError("Failed to fetch"))))).rejects.toMatchObject({ code: "network", status: 0 });
		await expect(postAccount("/x", {}, answer(502, "<html>"))).rejects.toMatchObject({ code: "", status: 502 });
	});
});

describe("accountErrorText", () => {
	it("has a sentence for each refusal of these pages, from any shape of answer", () => {
		expect(accountErrorText({ error: "invalid_credentials" })).toBe("Wrong email or password.");
		expect(accountErrorText({ code: "weak_password", msg: "no", payload: null })).toBe("Use 10 to 1024 characters.");
		expect(accountErrorText(refuse("rate_limited", 61))).toBe("Too many tries. Try again in 2 min.");
		expect(accountErrorText(refuse("rate_limited", 90 * 60))).toBe("Too many tries. Try again in 90 min.");
		expect(accountErrorText(refuse("rate_limited", 90 * 60 + 1))).toBe("Too many tries. Try again in 2 hours.");
		expect(accountErrorText(refuse("rate_limited", 14 * 3600 - 5))).toBe("Too many tries. Try again in 14 hours.");
		expect(accountErrorText(refuse("sign_ups_full", 14 * 3600))).toBe("Too many sign-ups right now. Try again later.");
		expect(accountErrorText(refuse("rate_limited"))).toBe("Too many tries. Wait a few minutes and try again.");
		const general = accountErrorText(refuse("unheard_of"));
		expect(general).toBe("Something went wrong");
		for (const code of ["email_unverified", "email_taken", "invalid_token", "invalid", "bad_request", "network"]) expect(accountErrorText(refuse(code)), code).not.toBe(general);
	});
});

describe("SignInCard", () => {
	const both = { email: true, google: true };
	const props = (more: Record<string, unknown> = {}) => ({
		methods: both,
		ongoogle: vi.fn(),
		onsubmit: vi.fn(async () => {}),
		onresend: vi.fn(async () => {}),
		signUpHref: "/signup",
		forgotHref: "/forgot",
		...more,
	});

	it.each([
		[{ email: true, google: true }, true, true],
		[{ email: true, google: false }, true, false],
		[{ email: false, google: true }, false, true],
	])("shows what the server has on: %o", async (methods, email, google) => {
		await show(SignInCard, props({ methods }));
		expect(!!q("form")).toBe(email);
		expect(!!press("Create an account")).toBe(email);
		expect(!!press("Continue with Google")).toBe(google);
		expect(document.body.textContent!.includes("or")).toBe(email); // "or", and "Forgot"
	});

	it("has the fields a password manager and a phone need", async () => {
		await show(SignInCard, props());
		expect([input("email").type, input("email").autocomplete]).toEqual(["email", "username"]);
		expect([input("password").type, input("password").autocomplete]).toEqual(["password", "current-password"]);
		for (const name of ["email", "password"]) {
			expect(q(`label[for="${input(name).id}"]`), name).not.toBeNull();
			expect(input(name).className, name).toContain("text-base");
		}
		expect(q("form")!.getAttribute("method")).toBe("POST");
		expect(document.activeElement).toBe(document.body);
	});

	it("shows and hides the password, and hides it again to send it", async () => {
		await show(SignInCard, props());
		const eye = q("[aria-label='Show password']")!;
		type("password", "pw");
		eye.click();
		await settle();
		expect([input("password").type, input("password").value, eye.getAttribute("aria-pressed")]).toEqual(["text", "pw", "true"]);
		type("email", "a@b.co");
		await submit();
		expect(input("password").type).toBe("password");
	});

	it("sends a trimmed address, once, and stays busy while the product moves on", async () => {
		const p = props();
		await show(SignInCard, p);
		type("email", "a@b.co ");
		type("password", " pw ");
		await submit();
		await submit();
		expect(p.onsubmit).toHaveBeenCalledTimes(1);
		expect(p.onsubmit).toHaveBeenCalledWith({ email: "a@b.co", password: " pw " });
		expect(q("button[type=submit]")!.getAttribute("aria-busy")).toBe("true");
		// Back from the next page, out of the browser's cache.
		window.dispatchEvent(Object.assign(new Event("pageshow"), { persisted: true }));
		await settle();
		expect(q("button[type=submit]")!.hasAttribute("aria-busy")).toBe(false);
	});

	it("names a missing address or password at its field without a call", async () => {
		const p = props();
		await show(SignInCard, p);
		type("email", "ann");
		await submit();
		expect(p.onsubmit).not.toHaveBeenCalled();
		expect(document.activeElement).toBe(input("email"));
		for (const [name, text] of [["email", "Enter a valid email address."], ["password", "Enter your password."]]) {
			expect(input(name).getAttribute("aria-invalid")).toBe("true");
			expect(document.getElementById(input(name).getAttribute("aria-describedby")!)!.textContent).toBe(text);
		}
	});

	it("says a wrong password, keeps what was typed, and lets the person try again", async () => {
		const onsubmit = vi.fn(async () => Promise.reject(refuse("invalid_credentials")));
		await show(SignInCard, props({ onsubmit, error: "Google refused." }));
		expect(alert()).toBe("Google refused.");
		type("email", "a@b.co");
		type("password", "wrong");
		await submit();
		expect(alert()).toBe("Wrong email or password.");
		expect([input("email").value, input("password").value]).toEqual(["a@b.co", "wrong"]);
		expect(document.activeElement).toBe(input("password"));
		await submit();
		expect(onsubmit).toHaveBeenCalledTimes(2);
	});

	it("offers a new link when the address is not confirmed", async () => {
		const p = props({ onsubmit: vi.fn(async () => Promise.reject(refuse("email_unverified"))) });
		await show(SignInCard, p);
		type("email", "a@b.co");
		type("password", "right");
		await submit();
		expect([view(), heading().textContent]).toEqual(["unverified", "Confirm your email first"]);
		expect(document.activeElement).toBe(heading());
		expect(document.body.textContent).toContain("a@b.co");
		press("Send again").click();
		await settle();
		expect(p.onresend).toHaveBeenCalledWith("a@b.co");
		expect(q("[data-slot=mail-resent]")!.textContent).toContain("newest");
		press("Use another address").click();
		await settle();
		expect([view(), input("email").value, input("password").value]).toEqual(["form", "a@b.co", ""]);
	});

	it("starts Google by a link or by a call, whose refusal it shows", async () => {
		await show(SignInCard, props({ googleHref: "/auth/google", ongoogle: undefined }));
		expect(press("Continue with Google").getAttribute("href")).toBe("/auth/google");
		await unmount(app!);
		const ongoogle = vi.fn(async () => Promise.reject(refuse("network")));
		await show(SignInCard, props({ ongoogle }));
		press("Continue with Google").click();
		await settle();
		expect(ongoogle).toHaveBeenCalledTimes(1);
		expect(alert()).toContain("did not answer");
	});
});

describe("SignInCard for an address that has an account (Product Kit lhrg)", () => {
	afterEach(() => setKitTable(en));
	const notice = () => q("[data-slot=notice]")!;
	const open = (signInFirst: unknown, more: Record<string, unknown> = {}) =>
		show(SignInCard, { methods: { email: true, google: true, github: true }, googleHref: "/g", githubHref: "/h", onsubmit: vi.fn(async () => {}), refusal: "sign_in_first", signInFirst, ...more });

	it.each([
		[{ provider: "github" }, "Sign in below the way you did before, then add GitHub under “Sign-in methods”."],
		[{ provider: "google", opensMethods: true }, "Sign in below the way you did before. We then take you to “Sign-in methods”, where you can add Google."],
		// The address bar is anyone's to type in.
		[{ provider: "your bank", opensMethods: true }, "Sign in the way you did before, then add this sign-in under “Sign-in methods”."],
		[{ provider: "constructor" }, "Sign in the way you did before, then add this sign-in under “Sign-in methods”."],
		[{ provider: null }, "Sign in the way you did before, then add this sign-in under “Sign-in methods”."],
		[undefined, "Sign in the way you did before, then add this sign-in under “Sign-in methods”."],
	])("says what to do next: %j", async (signInFirst, sentence) => {
		await open(signInFirst);
		expect(notice().textContent!.trim()).toBe(`This email address already has an account. ${sentence}`);
		expect([notice().dataset.tone, notice().getAttribute("role")]).toEqual(["info", "status"]);
	});

	it("says it for a refused call too, in the page's language", async () => {
		setKitTable(zhCN);
		await open({ provider: "github", opensMethods: true }, { refusal: undefined, githubHref: undefined, ongithub: async () => Promise.reject(refuse("sign_in_first")) });
		expect(q("[data-slot=notice]")).toBeNull();
		press("使用 GitHub 继续").click();
		await settle();
		expect(notice().textContent).toContain("你可以在那里添加 GitHub");
	});

	it("changes no other refusal", async () => {
		await open({ provider: "github" }, { refusal: "account_blocked" });
		expect([notice().dataset.tone, notice().textContent!.trim()]).toEqual(["error", "This account is blocked."]);
	});
});

describe("the note for a person who has an account (Product Kit 801p)", () => {
	const hint = () => q("[data-slot=methods-hint]");
	const signIn = { methods: { email: true, google: true }, googleHref: "/g", onsubmit: vi.fn(async () => {}) };
	const signUp = { methods: { email: true, google: true }, googleHref: "/g", onsubmit: vi.fn(async () => {}), onresend: vi.fn(async () => {}), signInHref: "/signin" };

	it.each([["SignInCard", SignInCard, signIn], ["SignUpCard", SignUpCard, signUp]])("stands above every way in, only where the product has the page: %s", async (_, card, props) => {
		await show(card, props);
		expect(hint()).toBeNull();
		await unmount(app!);
		await show(card, { ...props, methodsHint: true });
		expect(hint()!.textContent).toContain("Sign in the way you did before, then add other ways under “Sign-in methods”. Signing up again makes a second, separate account, and two accounts can’t be merged.");
		expect(hint()!.compareDocumentPosition(press("Continue with Google")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
	});

	it("has sign-up's one link to sign in", async () => {
		await show(SignUpCard, { ...signUp, methodsHint: true });
		expect(document.querySelectorAll("a[href='/signin']")).toHaveLength(1);
		expect(hint()!.querySelector("a")!.getAttribute("href")).toBe("/signin");
	});

	it.each([["SignInCard", SignInCard, signIn], ["SignUpCard", SignUpCard, signUp]])("links to the product's help page, when it has one: %s", async (_, card, props) => {
		await show(card, { ...props, methodsHint: true, methodsHelpHref: "/help/sign-in" });
		expect(press("How this works").getAttribute("href")).toBe("/help/sign-in");
		await unmount(app!);
		await show(card, { ...props, methodsHint: true });
		expect(press("How this works")).toBeUndefined();
	});

	it("gives way to the notice on sign-up too, which keeps its link", async () => {
		await show(SignUpCard, { ...signUp, methodsHint: true, refusal: "sign_in_first" });
		expect(hint()).toBeNull();
		expect(document.querySelectorAll("a[href='/signin']")).toHaveLength(1);
	});

	it("gives way to the notice that says the same", async () => {
		await show(SignInCard, { ...signIn, methodsHint: true, refusal: "sign_in_first" });
		expect(hint()).toBeNull();
		await unmount(app!);
		await show(SignInCard, { ...signIn, methodsHint: true, refusal: "account_blocked" });
		expect(hint()).not.toBeNull();
	});
});

describe("SignUpCard", () => {
	it("promises an email to every address only when the product sends one", async () => {
		const props = { onsubmit: async () => {}, onresend: async () => {}, signInHref: "/signin" };
		for (const [tellsOwner, promised] of [[undefined, false], [true, true]] as const) {
			await show(SignUpCard, { ...props, tellsOwner });
			type("email", "ann@b.co");
			await submit();
			expect(view()).toBe("sent");
			expect(document.body.textContent!.includes("We’re sending an email to ann@b.co. If the address is new here")).toBe(promised);
			expect(document.body.textContent!.includes("we sent it a link")).toBe(!promised);
			await unmount(app!);
			app = undefined;
		}
	});

	it("asks for a name and an address and no password, then says to check the mail", async () => {
		const onsubmit = vi.fn(async () => {});
		const onresend = vi.fn(async () => Promise.reject(refuse("rate_limited", 600)));
		await show(SignUpCard, { onsubmit, onresend, signInHref: "/signin", forgotHref: "/forgot" });
		expect([...document.querySelectorAll("input")].map((i) => [i.name, i.autocomplete])).toEqual([["name", "name"], ["email", "email"]]);
		type("name", " Ann ");
		type("email", "ann@b.co");
		await submit();
		expect(onsubmit).toHaveBeenCalledWith({ name: "Ann", email: "ann@b.co" });
		expect([view(), heading().textContent]).toEqual(["sent", "Check your email"]);
		expect(document.activeElement).toBe(heading());
		// The same words for a taken address, so nothing says who has an account.
		expect(document.body.textContent).toContain("If ann@b.co is new here");
		expect(press("Forgot your password?").getAttribute("href")).toBe("/forgot");
		press("Send again").click();
		await settle();
		expect(alert()).toBe("Too many tries. Try again in 10 min.");
		press("Use another address").click();
		await settle();
		expect([input("name").value, input("email").value]).toEqual([" Ann ", "ann@b.co"]);
	});

	it("stays on the form when it is refused", async () => {
		await show(SignUpCard, { onsubmit: async () => Promise.reject(refuse("bad_request")), onresend: vi.fn(), signInHref: "/signin" });
		type("email", "nobody");
		await submit();
		expect(document.activeElement).toBe(input("email"));
		type("email", "ann@b.co");
		await submit();
		expect([view(), alert()]).toEqual(["form", "Check what you typed and try again."]);
	});
});

describe("SignUpCard with an agreement and other ways in", () => {
	const agreement = createRawSnippet(() => ({ render: () => '<span>I am 16 or older and agree to the <a href="/terms">Terms</a></span>' }));
	const props = (more: Record<string, unknown> = {}) => ({
		methods: { email: true, google: true, github: true },
		agreement,
		agreementError: "Confirm you are 16 or older.",
		googleHref: "/auth/google?age=1",
		ongithub: vi.fn(),
		onsubmit: vi.fn(async () => {}),
		onresend: vi.fn(async () => {}),
		signInHref: "/signin",
		...more,
	});
	const box = () => q("[role=checkbox]")!;
	const note = () => document.getElementById(box().getAttribute("aria-describedby") ?? "")?.textContent;
	const enter = () => {
		type("name", "Ann");
		type("email", "ann@b.co");
	};

	it("holds the form and every button until the box is ticked, and says why", async () => {
		const p = props();
		await show(SignUpCard, p);
		expect([box().getAttribute("aria-checked"), box().getAttribute("aria-required"), box().hasAttribute("aria-invalid")]).toEqual(["false", "true", false]);
		const ways = () => [press("Continue with Google"), press("Continue with GitHub"), press("Continue")];
		for (const way of ways()) {
			expect(way.getAttribute("aria-disabled")).toBe("true");
			expect(way.hasAttribute("aria-busy")).toBe(false);
			expect(document.getElementById(way.getAttribute("aria-describedby")!)!.textContent).toContain("16 or older");
			expect(way.hasAttribute("href")).toBe(false);
		}
		for (const attempt of [() => press("Continue with Google").click(), () => press("Continue with GitHub").click(), submit]) {
			(document.activeElement as HTMLElement).blur();
			await attempt();
			await settle();
			expect([document.activeElement, note(), box().getAttribute("aria-invalid")]).toEqual([box(), "Confirm you are 16 or older.", "true"]);
		}
		expect(input("email").getAttribute("aria-invalid")).toBe("true"); // Marked at the same time.
		expect(p.ongithub).not.toHaveBeenCalled();
		expect(p.onsubmit).not.toHaveBeenCalled();

		box().click();
		await settle();
		expect([box().getAttribute("aria-checked"), box().hasAttribute("aria-invalid"), note()]).toEqual(["true", false, undefined]);
		for (const way of ways()) expect([way.hasAttribute("aria-disabled"), way.hasAttribute("aria-describedby")]).toEqual([false, false]);
		expect(press("Continue with Google").getAttribute("href")).toBe("/auth/google?age=1");
		enter();
		await submit();
		expect(p.onsubmit).toHaveBeenCalledWith({ name: "Ann", email: "ann@b.co" });
	});

	it("holds them again when the box is unticked, and is named by its words", async () => {
		const p = props();
		await show(SignUpCard, p);
		expect(document.getElementById(box().getAttribute("aria-labelledby")!)!.textContent).toContain("agree to the Terms");
		q("label:has(a)")!.click();
		await settle();
		expect(box().getAttribute("aria-checked")).toBe("true");
		box().click();
		await settle();
		enter();
		await submit();
		expect(p.onsubmit).not.toHaveBeenCalled();
	});

	it("opens with the box marked when the server turned an account back without it", async () => {
		await show(SignUpCard, props({ agreementMissing: true, agreementError: undefined }));
		expect(note()).toBe("Tick this box first.");
	});

	it("shows a refusal once, from the page, a button or the form, and is busy as one", async () => {
		const ongithub = vi.fn(async () => Promise.reject(refuse("network")));
		await show(SignUpCard, props({ agreement: undefined, ongithub, refusal: "signup_full" }));
		expect(q("[data-slot=notice]")!.dataset.tone).toBe("info");
		press("Continue with GitHub").click();
		await settle();
		expect(document.querySelectorAll("[data-slot=notice]")).toHaveLength(1);
		expect(alert()).toContain("did not answer");
		await unmount(app!);

		const sending = deferred();
		const p = props({ agreement: undefined, onsubmit: vi.fn(() => sending.promise) });
		await show(SignUpCard, p);
		enter();
		await submit();
		press("Continue with GitHub").click();
		expect(p.ongithub).not.toHaveBeenCalled();
		sending.reject(refuse("bad_request"));
		await settle();
		expect(document.querySelectorAll("[data-slot=notice]")).toHaveLength(1);
		expect(alert()).toBe("Check what you typed and try again.");
	});

	it("shows only what the server has on, and email alone when nothing is said", async () => {
		await show(SignUpCard, props({ methods: { email: false, google: true } }));
		expect([!!q("form"), !!press("Continue with GitHub"), !!press("I already have an account")]).toEqual([false, false, true]);
		await unmount(app!);
		await show(SignUpCard, props({ methods: undefined, agreement: undefined }));
		expect([!!q("form"), !!press("Continue with Google"), !!box()]).toEqual([true, false, false]);
	});
});

describe("the ways to sign in", () => {
	const base = { onsubmit: async () => {}, onresend: async () => {}, googleHref: "/g", githubHref: "/h", apple: { logo: { black: "/b.svg", white: "/w.svg" }, href: "/a" } };
	const cards = [
		["sign in", SignInCard, base],
		["sign up", SignUpCard, { ...base, signInHref: "/signin" }],
	] as const;
	const order = () => [...document.querySelectorAll("a, button, form")].map((e) => (e.tagName === "FORM" ? "email" : e.textContent!.trim())).filter((name) => name === "email" || name.startsWith("Continue with"));

	it.each(cards)("are Google, Apple, GitHub, then email, in every product: %s", async (_, card, props) => {
		await show(card, { ...props, methods: { github: true, apple: true, email: true, google: true } });
		expect(order()).toEqual(["Continue with Google", "Continue with Apple", "Continue with GitHub", "email"]);
		await unmount(app!);
		await show(card, { ...props, methods: { github: true, email: true, google: true } });
		expect(order()).toEqual(["Continue with Google", "Continue with GitHub", "email"]);
	});

	it.each(cards)("give GitHub's button its logo, hidden from screen readers: %s", async (_, card, props) => {
		await show(card, { ...props, methods: { github: true, email: true, google: false } });
		const logo = press("Continue with GitHub").querySelector("svg[data-logo=github]")!;
		expect(logo.getAttribute("aria-hidden")).toBe("true");
		expect([...logo.classList]).toEqual(expect.arrayContaining(["size-5", "text-black", "dark:text-white"]));
		await unmount(app!);
		// The only way in is the product's main button, whose text colour the logo takes.
		await show(card, { ...props, methods: { github: true, email: false, google: false } });
		expect(press("Continue with GitHub").querySelector("svg[data-logo=github]")!.classList.contains("text-black")).toBe(false);
	});
});

describe("Google's button", () => {
	it.each([
		[SignInCard, { methods: { email: false, google: true } }],
		[SignUpCard, { methods: { email: true, google: true }, onresend: async () => {}, signInHref: "/signin" }],
	])("has Google's logo, and Google's colours in place of the product's", async (card, props) => {
		await show(card, { googleHref: "/g", onsubmit: async () => {}, ...props });
		const button = press("Continue with Google");
		const logo = button.querySelector("img")!;
		expect([logo.alt, logo.src.startsWith("data:image/webp;base64,")]).toEqual(["", true]);
		const classes = button.className.split(" ");
		expect(classes).toEqual(expect.arrayContaining(["border-[#747775]", "bg-white", "text-[#1F1F1F]", "dark:border-[#8E918F]", "dark:bg-[#131314]", "dark:text-[#E3E3E3]"]));
		expect(classes.filter((c) => /(^|:)(bg|border)-(primary|background|border|muted|input)\b/.test(c) && !c.startsWith("aria-") && !c.startsWith("focus"))).toEqual([]);
	});
});

describe("Apple's button", () => {
	const logo = { black: "/apple-black.svg", white: "/apple-white.svg" };
	const base = { methods: { email: true, google: false, apple: true }, onsubmit: async () => {}, onresend: async () => {} };
	const cards = [
		["sign in", SignInCard, base],
		["sign up", SignUpCard, { ...base, signInHref: "/signin" }],
	] as const;

	it.each(cards)("goes to Apple by a link, in Apple's colours and with the product's logo files: %s", async (_, card, props) => {
		await show(card, { ...props, apple: { logo, href: "/auth/apple" } });
		const button = press("Continue with Apple");
		expect(button.getAttribute("href")).toBe("/auth/apple");
		// The white logo shows on the black button of a light page, the black one on the white button of a dark page.
		expect([...button.querySelectorAll("img")].map((i) => [i.getAttribute("src"), i.alt, i.classList.contains("dark:hidden"), i.classList.contains("dark:block")])).toEqual([
			["/apple-white.svg", "", true, false],
			["/apple-black.svg", "", false, true],
		]);
		const classes = button.className.split(" ");
		expect(classes).toEqual(expect.arrayContaining(["bg-black", "text-white", "dark:bg-white", "dark:text-black", "border-0"]));
		expect(classes.filter((c) => /(^|:)bg-(primary|background|muted|input)\b/.test(c) && !c.startsWith("aria-") && !c.startsWith("focus"))).toEqual([]);
		expect(document.body.textContent).toContain("or");
	});

	it.each(cards)("starts Apple by a call, whose refusal it shows: %s", async (_, card, props) => {
		const onstart = vi.fn(async () => Promise.reject(refuse("network")));
		await show(card, { ...props, apple: { logo, onstart } });
		press("Continue with Apple").click();
		await settle();
		expect(onstart).toHaveBeenCalledTimes(1);
		expect(alert()).toBe(accountErrorText(refuse("network")));
	});

	it.each([
		["the server has it off", { methods: { ...base.methods, apple: false }, apple: { logo, href: "/a" } }],
		["the product gives nothing to start it with", { apple: { logo } }],
		["the product gives no logo", {}],
	])("is not there when %s", async (_, props) => {
		await show(SignInCard, { ...base, ...props });
		expect(press("Continue with Apple")).toBeUndefined();
	});

	it("waits for the agreement like the other buttons", async () => {
		const agreement = createRawSnippet(() => ({ render: () => "<span>I am 16 or older</span>" }));
		await show(SignUpCard, { ...base, signInHref: "/signin", agreement, agreementError: "Confirm.", apple: { logo, href: "/auth/apple" } });
		const button = () => press("Continue with Apple");
		expect([button().hasAttribute("href"), button().getAttribute("aria-disabled")]).toEqual([false, "true"]);
		button().click();
		await settle();
		expect(document.activeElement).toBe(q("[role=checkbox]"));
		q("[role=checkbox]")!.click();
		await settle();
		expect(button().getAttribute("href")).toBe("/auth/apple");
	});
});

describe("ForgotPasswordCard", () => {
	it("asks for the mail, and again with the same call, without saying whether there is an account", async () => {
		const onsubmit = vi.fn(async () => {});
		await show(ForgotPasswordCard, { onsubmit, signInHref: "/signin" });
		type("email", "ann@b.co");
		await submit();
		expect(document.body.textContent).toContain("If ann@b.co has an account");
		press("Send again").click();
		await settle();
		expect(onsubmit.mock.calls).toEqual([["ann@b.co"], ["ann@b.co"]]);
	});
});

describe("SetPasswordCard", () => {
	const props = (purpose: "verify" | "reset" | "add", more: Record<string, unknown> = {}) => ({
		purpose,
		oninspect: vi.fn(async () => ({ email: "ann@b.co" })),
		onsubmit: vi.fn(async () => {}),
		signInHref: "/signin",
		...(purpose === "verify" ? { onresend: vi.fn(async () => {}) } : purpose === "reset" ? { forgotHref: "/forgot" } : { methodsHref: "/methods" }),
		...more,
	});
	const openAt = (hash: string) => history.replaceState({ router: 1 }, "", `/verify?a=1#${hash}`);

	it.each(["verify", "reset"] as const)("%s: takes the token out of the address, shows whose link it is, and uses it only on the button", async (purpose) => {
		openAt(TOKEN);
		const p = props(purpose);
		await show(SetPasswordCard, p);
		expect(location.href).toMatch(/\/verify\?a=1$/);
		expect(history.state).toEqual({ router: 1 });
		expect(p.oninspect).toHaveBeenCalledWith(TOKEN);
		expect(p.onsubmit).not.toHaveBeenCalled();
		expect(heading().textContent).toBe(purpose === "verify" ? "Choose your password" : "Choose a new password");
		expect(document.body.textContent).toContain("For ann@b.co");
		expect(q<HTMLInputElement>("input[autocomplete=username]")!.value).toBe("ann@b.co");
		expect(input("password").autocomplete).toBe("new-password");
		type("password", GOOD);
		await submit();
		expect(p.onsubmit).toHaveBeenCalledWith({ token: TOKEN, password: GOOD });
		if (purpose === "verify") expect([view(), q("button[type=submit]")!.getAttribute("aria-busy")]).toEqual(["ready", "true"]);
		else {
			expect([view(), heading().textContent]).toEqual(["done", "Password changed"]);
			expect(press("Sign in").getAttribute("href")).toBe("/signin");
		}
	});

	it("holds a short password back, and shows the server's own refusal the same way", async () => {
		openAt(TOKEN);
		const p = props("verify", { onsubmit: vi.fn(async () => Promise.reject(refuse("weak_password"))) });
		await show(SetPasswordCard, p);
		type("password", "x".repeat(PASSWORD_MIN - 1));
		await submit();
		expect(p.onsubmit).not.toHaveBeenCalled();
		const note = () => document.getElementById(input("password").getAttribute("aria-describedby")!)!.textContent;
		expect(note()).toBe("Use 10 to 1024 characters.");
		type("password", GOOD);
		await submit();
		expect([view(), note(), input("password").value]).toEqual(["ready", "Use 10 to 1024 characters.", GOOD]);
		expect(document.activeElement).toBe(input("password"));
	});

	it("verify: a used link offers a new one, with the address filled in when it is known", async () => {
		openAt(TOKEN);
		const p = props("verify", { onsubmit: vi.fn(async () => Promise.reject(refuse("invalid_token"))) });
		await show(SetPasswordCard, p);
		type("password", GOOD);
		await submit();
		expect([view(), heading().textContent, input("email").value]).toEqual(["dead", "This link does not work", "ann@b.co"]);
		expect(press("Back to sign in").getAttribute("href")).toBe("/signin");
		await submit();
		expect((p as unknown as { onresend: unknown }).onresend).toHaveBeenCalledWith("ann@b.co");
		expect(view()).toBe("sent");
	});

	it("reset: a used link leads to the forgot page", async () => {
		openAt(TOKEN);
		await show(SetPasswordCard, props("reset", { oninspect: async () => Promise.reject(refuse("invalid_token")) }));
		expect(view()).toBe("dead");
		expect(press("Get a new link").getAttribute("href")).toBe("/forgot");
	});

	it("add: sets the password for the signed-in person, and stays busy while the product goes on", async () => {
		openAt(TOKEN);
		const p = props("add");
		await show(SetPasswordCard, p);
		expect(heading().textContent).toBe("Choose your password");
		expect(document.body.textContent).toContain("For ann@b.co");
		type("password", GOOD);
		await submit();
		expect(p.onsubmit).toHaveBeenCalledWith({ token: TOKEN, password: GOOD });
		expect([view(), q("button[type=submit]")!.textContent!.trim(), q("button[type=submit]")!.getAttribute("aria-busy")]).toEqual(["ready", "Save password", "true"]);
	});

	it.each([
		["invalid_token", "It was used, has expired or was not copied in full.", "Get a new link"],
		["has_password", "This account already has a password.", "Go back"],
		["email_taken", "Another account has this address, so it was not added.", "Go back"],
	])("add: %s ends the link and leads back to the methods", async (code, lead, button) => {
		openAt(TOKEN);
		await show(SetPasswordCard, props("add", { onsubmit: async () => Promise.reject(refuse(code)) }));
		type("password", GOOD);
		await submit();
		expect(view()).toBe("dead");
		expect(document.body.textContent).toContain(lead);
		expect(press(button).getAttribute("href")).toBe("/methods");
		expect(press("Back to sign in")).toBeUndefined();
	});

	it("add: asks a signed-out person to sign in first, and says when it is another account", async () => {
		openAt(TOKEN);
		const oninspect = vi.fn().mockRejectedValueOnce(refuse("unauthorized")).mockRejectedValueOnce(new AccountRefusal("wrong_account", 403));
		await show(SetPasswordCard, props("add", { oninspect }));
		expect([view(), heading().textContent]).toEqual(["signed-out", "Sign in first"]);
		expect(document.body.textContent).toContain("Then open the link in the email again.");
		expect(press("Sign in").getAttribute("href")).toBe("/signin");
		openAt(TOKEN);
		window.dispatchEvent(new HashChangeEvent("hashchange"));
		await settle();
		expect(view()).toBe("retry");
		expect(alert()).toContain("started from another account");
	});

	it("keeps the link through a lost connection", async () => {
		openAt(TOKEN);
		const oninspect = vi.fn(async (): Promise<{ email: string }> => ({ email: "ann@b.co" })).mockRejectedValueOnce(refuse("network"));
		await show(SetPasswordCard, props("reset", { oninspect }));
		expect(view()).toBe("retry");
		expect(alert()).toContain("did not answer");
		press("Try again").click();
		await settle();
		expect(oninspect.mock.calls).toEqual([[TOKEN], [TOKEN]]);
		expect(view()).toBe("ready");
	});

	it("without a token makes no call, and leaves a skip link's fragment alone", async () => {
		openAt("main");
		const p = props("verify");
		await show(SetPasswordCard, p);
		expect(view()).toBe("dead");
		expect(p.oninspect).not.toHaveBeenCalled();
		expect(location.hash).toBe("#main");
	});

	it("a second link opened in the same tab replaces the first, also while that one is checked", async () => {
		openAt(TOKEN);
		const slow = deferred<{ email: string }>();
		const oninspect = vi.fn((token: string) => (token === TOKEN ? slow.promise : Promise.resolve({ email: "two@b.co" })));
		await show(SetPasswordCard, props("reset", { oninspect }));
		expect(document.body.textContent).toContain("Checking your link…");
		openAt(OTHER);
		window.dispatchEvent(new HashChangeEvent("hashchange"));
		await settle();
		slow.reject(refuse("invalid_token"));
		await settle();
		expect(view()).toBe("ready");
		expect(document.body.textContent).toContain("For two@b.co");
		expect([alert(), location.hash]).toEqual(["", ""]);
		openAt("main");
		window.dispatchEvent(new HashChangeEvent("hashchange"));
		await settle();
		expect(view()).toBe("ready");
	});
});

describe("the product's languages", () => {
	it("follows the language, a shown refusal too, with the product's own text where it gives one", async () => {
		const i18n = createI18n({
			key: "signin.locale",
			base: { a: "A" },
			locales: { "zh-CN": {}, "zh-TW": {} },
			kit: { "zh-TW": { signin_title: "登入", signin_error_credentials: "信箱或密碼不正確。" } },
		});
		await show(SignInCard, { methods: { email: true, google: false }, onsubmit: async () => Promise.reject(refuse("invalid_credentials")) });
		type("email", "a@b.co");
		type("password", "wrong");
		await submit();
		const typing = document.activeElement;
		await i18n.setLocale("zh-CN");
		await settle();
		expect([heading().textContent, alert()]).toEqual(["登录", "邮箱或密码不正确。"]);
		await i18n.setLocale("zh-TW");
		await settle();
		expect([heading().textContent, alert()]).toEqual(["登入", "信箱或密碼不正確。"]);
		expect(document.activeElement).toBe(typing);
		await i18n.setLocale("en");
	});
});
