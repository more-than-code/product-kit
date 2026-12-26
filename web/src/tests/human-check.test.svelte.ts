// The check that a person is there (Product Kit q203): Turnstile's box, and the sign-in cards that ask for it.
import { createRawSnippet, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HumanCheck } from "../lib/components/human-check/index.js";
import { turnstileLanguage } from "../lib/components/human-check/turnstile.js";
import { accountErrorText, AccountRefusal, ForgotPasswordCard, SetPasswordCard, SignInCard, SignUpCard } from "../lib/components/sign-in/index.js";

type Options = Record<string, unknown> & { callback: (token: string) => void };
let app: Record<string, unknown> | undefined;
/** Every box that Cloudflare's script was asked to draw. */
let boxes: Options[];
let removed: string[];

const settle = async () => {
	for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
};
const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const script = () => document.head.querySelector<HTMLScriptElement>("script[src*=turnstile]");
const box = () => q("[data-slot=human-check]");
const alert = () => q("[role=alert]")?.textContent?.trim() ?? "";
const view = () => q("[data-slot=account-card]")!.dataset.view;
const press = async (text: string) => {
	[...document.querySelectorAll<HTMLElement>("button, a")].find((b) => b.textContent?.trim() === text)!.click();
	await settle();
};
const refuse = (code: string) => Promise.reject(new AccountRefusal(code, 403));
const UNAVAILABLE = "We couldn’t check that you’re a person. Sign in another way, or try again tomorrow.";
const FAILED = "That check didn’t pass. Try again.";
const humanCheck = { siteKey: "site-key" };

/** Cloudflare's script arrives, once: later boxes use the one that is loaded. */
async function arrive() {
	if (script() && !(window as { turnstile?: unknown }).turnstile) {
		(window as { turnstile?: unknown }).turnstile = {
			render: (_: HTMLElement, options: Options) => `box-${boxes.push(options)}`,
			remove: (id: string) => removed.push(id),
		};
		script()!.onload!(new Event("load"));
	}
	await settle();
}
async function show(card: unknown, props: Record<string, unknown>) {
	app = mount(card as never, { target: document.body, props } as never);
	await settle();
}
async function send(email = "ann@b.co", name?: string) {
	for (const [field, value] of [["email", email], ["name", name]]) {
		if (!value) continue;
		const input = q<HTMLInputElement>(`input[name=${field}]:not([aria-hidden])`)!;
		input.value = value;
		input.dispatchEvent(new Event("input", { bubbles: true }));
	}
	q("form")!.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
	await settle();
}

beforeEach(() => {
	boxes = [];
	removed = [];
	history.replaceState(null, "", "/");
});
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	document.documentElement.className = "";
	document.documentElement.lang = "";
	vi.useRealTimers();
});

// Before the script has ever arrived: what happens when it does not.
describe("a script that does not load", () => {
	it("is a refusal that points to the other ways in, and the next try loads it again", async () => {
		const onsubmit = vi.fn(() => refuse("human_check_needed"));
		await show(SignUpCard, { humanCheck, onsubmit, onresend: vi.fn(), signInHref: "/signin" });
		await send();
		const first = script()!;
		expect(first.src).toBe("https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit");
		first.onerror!(new Event("error"));
		await settle();
		expect([alert(), box(), script(), q("button[type=submit]")!.hasAttribute("aria-busy")]).toEqual([UNAVAILABLE, null, null, false]);
		expect(q<HTMLInputElement>("input[name=email]")!.value).toBe("ann@b.co");
		await send();
		expect(onsubmit).toHaveBeenCalledTimes(1); // The server would only ask again.
		expect(script()).not.toBeNull();
		script()!.onload!(new Event("load")); // It ran, but something took its content out.
		await settle();
		expect(alert()).toBe(UNAVAILABLE);
	});

	it("is given up on after 20 seconds", async () => {
		vi.useFakeTimers();
		const onfail = vi.fn();
		app = mount(HumanCheck, { target: document.body, props: { siteKey: "k", action: "contact", onpass: vi.fn(), onfail } });
		await vi.advanceTimersByTimeAsync(19_000);
		expect(onfail).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(1_000);
		expect(onfail).toHaveBeenCalledTimes(1);
		expect(script()).toBeNull();
	});
});

describe("HumanCheck", () => {
	// First: the script has not arrived in any test before this one.
	it("draws nothing when the page was left before the script arrived", async () => {
		await show(HumanCheck, { siteKey: "k", action: "contact", onpass: vi.fn() });
		expect(script()).not.toBeNull();
		await unmount(app!);
		app = undefined;
		await arrive();
		expect(boxes).toEqual([]);
	});

	const props = (more = {}) => ({ siteKey: "site-key", action: "contact", onpass: vi.fn(), ...more });

	it("draws the box for its form, in the page's theme and language, and takes it away", async () => {
		document.documentElement.classList.add("dark");
		document.documentElement.lang = "zh-CN";
		const p = props();
		await show(HumanCheck, p);
		await arrive();
		expect(boxes[0]).toMatchObject({ sitekey: "site-key", action: "contact", theme: "dark", language: "zh-CN", "response-field": false });
		expect(document.getElementById(box()!.getAttribute("aria-labelledby")!)!.textContent).toBe("Confirm you’re a person");
		boxes[0].callback("t1");
		(boxes[0]["expired-callback"] as () => void)();
		expect(p.onpass.mock.calls).toEqual([["t1"], [null]]);
		await unmount(app!);
		app = undefined;
		expect(removed).toEqual(["box-1"]);
	});

	it("is the small box where the wide one does not fit", async () => {
		const width = vi.spyOn(Element.prototype, "clientWidth", "get");
		for (const [px, size] of [[299, "compact"], [300, "flexible"]] as const) {
			width.mockReturnValue(px);
			await show(HumanCheck, props());
			await arrive();
			expect(boxes.at(-1)!.size).toBe(size);
			await unmount(app!);
			app = undefined;
		}
		width.mockRestore();
	});

	it("lets Turnstile try again after a passing trouble, and gives up on one that stays", async () => {
		await show(HumanCheck, props());
		await arrive();
		const error = boxes[0]["error-callback"] as (code: string) => boolean;
		expect([error("300010"), error("200500")]).toEqual([true, true]);
		await settle();
		expect(alert()).toBe("");
		error("300010");
		await settle();
		expect([alert(), box(), removed]).toEqual([UNAVAILABLE, null, ["box-1"]]);
	});

	it.each(["110100", "110200", "200100", "400020"])("gives up at once on %s, which no retry mends", async (code) => {
		const onfail = vi.fn();
		await show(HumanCheck, props({ onfail }));
		await arrive();
		(boxes[0]["error-callback"] as (code: string) => boolean)(code);
		await settle();
		expect(onfail).toHaveBeenCalledTimes(1);
		expect(alert()).toBe(""); // The parent says it.
	});

	it("names Chinese by country", () => {
		expect(["zh-Hans", "zh", "zh-Hant", "zh-HK", "en", "de-AT", ""].map(turnstileLanguage)).toEqual(["zh-CN", "zh-CN", "zh-TW", "zh-TW", "en", "de-AT", "auto"]);
	});
});

describe("the refusals", () => {
	it("have a sentence each", () => {
		expect(accountErrorText({ error: "human_check_needed" })).toBe("Confirm you’re a person, then try again.");
		expect(accountErrorText({ error: "human_check_failed" })).toBe(FAILED);
		expect(accountErrorText({ error: "human_check_unavailable" })).toBe(UNAVAILABLE);
	});
});

/** A server on a busy day: it wants a token, and takes each one once. */
function busy(bad: string[] = []) {
	const used = new Set(bad);
	return (token?: string) => {
		if (!token) return refuse("human_check_needed");
		if (used.has(token)) return refuse("human_check_failed");
		used.add(token);
		return Promise.resolve();
	};
}

describe("SignUpCard on a busy day", () => {
	const props = (more = {}) => {
		const server = busy();
		return {
			humanCheck,
			onsubmit: vi.fn((v: { humanToken?: string }) => server(v.humanToken)),
			onresend: vi.fn((_: string, token?: string) => server(token)),
			signInHref: "/signin",
			...more,
		};
	};

	it("shows nothing of it on a quiet day", async () => {
		const p = props({ onsubmit: vi.fn(async () => {}), onresend: vi.fn(async () => {}) });
		await show(SignUpCard, p);
		await send();
		expect([view(), box()]).toEqual(["sent", null]);
		await press("Send again");
		expect(p.onsubmit.mock.calls).toEqual([[{ name: "", email: "ann@b.co" }]]);
		expect(p.onresend.mock.calls).toEqual([["ann@b.co"]]);
		expect(boxes).toEqual([]);
	});

	it("shows the box, keeps what was typed, and sends by itself once it passed", async () => {
		const p = props();
		await show(SignUpCard, p);
		await send("ann@b.co", "Ann");
		await arrive();
		expect([view(), alert(), boxes.length, boxes[0].action]).toEqual(["form", "", 1, "sign-up"]);
		expect(q("button[type=submit]")!.getAttribute("aria-busy")).toBe("true");
		expect(["name", "email"].map((n) => q<HTMLInputElement>(`input[name=${n}]`)!.value)).toEqual(["Ann", "ann@b.co"]);
		// Nothing goes out a second time while it waits.
		await send();
		expect(p.onsubmit).toHaveBeenCalledTimes(1);
		boxes[0].callback("t1");
		await settle();
		expect(p.onsubmit).toHaveBeenLastCalledWith({ name: "Ann", email: "ann@b.co", humanToken: "t1" });
		expect([view(), box(), removed]).toEqual(["sent", null, ["box-1"]]);

		// Send again asks at once, for a token of its own.
		await press("Send again");
		await arrive();
		expect(p.onresend).not.toHaveBeenCalled();
		boxes[1].callback("t2");
		await settle();
		expect(p.onresend.mock.calls).toEqual([["ann@b.co", "t2"]]);
		expect(q("[data-slot=mail-resent]")!.textContent).toContain("newest");
		expect(box()).toBeNull();
	});

	const type = (field: string, value: string) => {
		const input = q<HTMLInputElement>(`input[name=${field}]`)!;
		input.value = value;
		input.dispatchEvent(new Event("input", { bubbles: true }));
	};

	it("says to a screen reader that it waits, in an element that was there before", async () => {
		await show(SignUpCard, props());
		const status = q("[data-slot=human-status]")!;
		expect([status.getAttribute("role"), status.textContent]).toEqual(["status", ""]);
		await send();
		expect(q("[data-slot=human-status]")).toBe(status);
		expect(status.textContent).toBe("Confirm you’re a person");
	});

	it("sends the form as it stands when the check passes, not as it was at the press", async () => {
		const p = props();
		await show(SignUpCard, p);
		await send("typo@b.co", "Ann");
		await arrive();
		type("email", "right@b.co");
		type("name", "Bob");
		boxes[0].callback("t1");
		await settle();
		expect(p.onsubmit).toHaveBeenLastCalledWith({ name: "Bob", email: "right@b.co", humanToken: "t1" });
		expect(q("[data-slot=account-card]")!.textContent).toContain("right@b.co");
	});

	it("sends nothing for an address that is no longer one, and keeps the token for the next press", async () => {
		const p = props();
		await show(SignUpCard, p);
		await send("ann@b.co");
		await arrive();
		type("email", "ann@");
		boxes[0].callback("t1");
		await settle();
		const email = q<HTMLInputElement>("input[name=email]")!;
		expect([p.onsubmit.mock.calls.length, view(), email.getAttribute("aria-invalid"), document.activeElement === email]).toEqual([1, "form", "true", true]);
		expect(q("button[type=submit]")!.hasAttribute("aria-busy")).toBe(false);
		await send("ann@b.co");
		expect(p.onsubmit).toHaveBeenLastCalledWith({ name: "", email: "ann@b.co", humanToken: "t1" });
		expect([view(), boxes.length]).toEqual(["sent", 1]);
	});

	it("sends nothing once the agreement is no longer ticked", async () => {
		const p = props({ agreement: createRawSnippet(() => ({ render: () => "<span>I agree</span>" })) });
		await show(SignUpCard, p);
		const tick = () => q<HTMLElement>("[role=checkbox], input[type=checkbox]")!.click();
		tick();
		await send();
		await arrive();
		tick();
		await settle();
		boxes[0].callback("t1");
		await settle();
		expect([p.onsubmit.mock.calls.length, view()]).toEqual([1, "form"]);
		expect(document.body.textContent).toContain("Tick this box first.");
		tick();
		await send();
		expect(p.onsubmit).toHaveBeenLastCalledWith({ name: "", email: "ann@b.co", humanToken: "t1" });
		expect(view()).toBe("sent");
	});

	it("leaves the other ways in open while it waits, and drops its call when one is taken", async () => {
		const onsubmit = vi.fn(() => refuse("human_check_needed"));
		const ongoogle = vi.fn(() => new Promise<void>(() => {}));
		await show(SignUpCard, { humanCheck, methods: { email: true, google: true, github: true }, ongoogle, githubHref: "/github", onsubmit, onresend: vi.fn(), signInHref: "/signin" });
		await send();
		await arrive();
		const off = (text: string) => [...document.querySelectorAll("button, a")].find((b) => b.textContent?.trim() === text)!.hasAttribute("aria-disabled");
		expect([off("Continue with Google"), off("Continue with GitHub"), off("Continue")]).toEqual([false, false, true]);
		await press("Continue with Google");
		boxes[0].callback("late");
		await settle();
		expect([ongoogle.mock.calls.length, onsubmit.mock.calls.length, box()]).toEqual([1, 1, null]);
		expect(off("Continue with GitHub")).toBe(true);
	});

	it("shows a fresh box when the token did not pass", async () => {
		const server = busy(["bad"]);
		const p = props({ onsubmit: vi.fn((v: { humanToken?: string }) => server(v.humanToken)) });
		await show(SignUpCard, p);
		await send();
		await arrive();
		boxes[0].callback("bad");
		await settle();
		expect([alert(), boxes.length, removed, view()]).toEqual([FAILED, 2, ["box-1"], "form"]);
		boxes[1].callback("good"); // It passes before the person presses again.
		await settle();
		expect(p.onsubmit).toHaveBeenCalledTimes(2);
		await send();
		expect(p.onsubmit).toHaveBeenLastCalledWith({ name: "", email: "ann@b.co", humanToken: "good" });
		expect(view()).toBe("sent");
	});

	it("does not send a token that expired while the person was away", async () => {
		const server = busy(["bad"]);
		await show(SignUpCard, props({ onsubmit: vi.fn((v: { humanToken?: string }) => server(v.humanToken)) }));
		await send();
		await arrive();
		boxes[0].callback("bad");
		await settle();
		boxes[1].callback("old");
		(boxes[1]["expired-callback"] as () => void)();
		await send();
		expect(view()).toBe("form"); // Waits for the box, which starts again by itself.
		boxes[1].callback("new");
		await settle();
		expect(view()).toBe("sent");
	});

	it("says another refusal as before, and has a new box for the next try", async () => {
		const p = props({ onsubmit: vi.fn((v: { humanToken?: string }) => refuse(v.humanToken ? "rate_limited" : "human_check_needed")) });
		await show(SignUpCard, p);
		await send();
		await arrive();
		boxes[0].callback("t1");
		await settle();
		expect([alert(), box()]).toEqual(["Too many tries. Wait a few minutes and try again.", null]);
		await send();
		await arrive();
		expect([boxes.length, p.onsubmit.mock.calls.length]).toEqual([2, 2]);
	});

	it("says the server's refusal when Cloudflare did not answer it", async () => {
		await show(SignUpCard, props({ onsubmit: vi.fn((v: { humanToken?: string }) => refuse(v.humanToken ? "human_check_unavailable" : "human_check_needed")) }));
		await send();
		await arrive();
		boxes[0].callback("t1");
		await settle();
		expect([alert(), box()]).toEqual([UNAVAILABLE, null]);
	});

	it("drops the box and its call when the person goes back to the form", async () => {
		const p = props({ onsubmit: vi.fn(async () => {}) });
		await show(SignUpCard, p);
		await send();
		await press("Send again");
		await arrive();
		expect(box()).not.toBeNull();
		await press("Use another address");
		expect([view(), box(), removed]).toEqual(["form", null, ["box-1"]]);
		boxes[0].callback("late");
		await settle();
		expect(p.onresend).toHaveBeenCalledTimes(1);
	});

	it("without a site key only says the refusal", async () => {
		await show(SignUpCard, props({ humanCheck: undefined }));
		await send();
		expect([alert(), box()]).toEqual(["Confirm you’re a person, then try again.", null]);
	});
});

describe("the other cards on a busy day", () => {
	it("ForgotPasswordCard asks for its own form, first and again", async () => {
		const server = busy();
		const onsubmit = vi.fn((_: string, token?: string) => server(token));
		await show(ForgotPasswordCard, { humanCheck, onsubmit, signInHref: "/signin" });
		await send();
		await arrive();
		expect(boxes[0].action).toBe("reset");
		boxes[0].callback("t1");
		await settle();
		expect(view()).toBe("sent");
		await press("Send again");
		await arrive();
		boxes[1].callback("t2");
		await settle();
		expect(onsubmit.mock.calls).toEqual([["ann@b.co"], ["ann@b.co", "t1"], ["ann@b.co", "t2"]]);
	});

	it("SignInCard asks before it sends the confirmation link again", async () => {
		const server = busy();
		const onresend = vi.fn((_: string, token?: string) => server(token));
		await show(SignInCard, { humanCheck, methods: { email: true, google: false }, onsubmit: () => refuse("email_unverified"), onresend });
		q<HTMLInputElement>("input[name=password]")!.value = "right";
		q("input[name=password]")!.dispatchEvent(new Event("input", { bubbles: true }));
		await send();
		await press("Send again");
		await arrive();
		expect(boxes[0].action).toBe("sign-up");
		boxes[0].callback("t1");
		await settle();
		expect(onresend.mock.calls).toEqual([["ann@b.co"], ["ann@b.co", "t1"]]);
	});

	it("SetPasswordCard asks before it sends a new link", async () => {
		const server = busy();
		const onresend = vi.fn((_: string, token?: string) => server(token));
		await show(SetPasswordCard, { humanCheck, purpose: "verify", oninspect: vi.fn(), onsubmit: vi.fn(), onresend, signInHref: "/signin" });
		await send();
		await arrive();
		expect(boxes[0].action).toBe("sign-up");
		boxes[0].callback("t1");
		await settle();
		expect([view(), onresend.mock.calls.at(-1)]).toEqual(["sent", ["ann@b.co", "t1"]]);
	});
});
