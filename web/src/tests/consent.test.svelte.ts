// Consent card (Product Kit doeo): ConsentCard, ConsentScopes, ConsentUnavailable, consentRedirect.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { ConsentUnavailable, consentRedirect } from "../lib/components/consent/index.js";
import type { Who } from "../lib/components/approval/index.js";
import ConsentFixture from "./ConsentFixture.svelte";

beforeAll(() => {
	window.matchMedia ??= ((media: string) => ({
		matches: false,
		media,
		addEventListener() {},
		removeEventListener() {},
		addListener() {},
		removeListener() {},
	})) as unknown as typeof window.matchMedia;
});

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const allow = () => q<HTMLButtonElement>("[data-consent=allow]")!;
const deny = () => q<HTMLButtonElement>("[data-consent=deny]")!;
const form = () => q<HTMLFormElement>("[data-slot=consent-card] form")!;

const scopes = [
	{ value: "read", label: "Read defects", locked: true },
	{ value: "report", label: "Report defects" },
	{ value: "work", label: "Work on defects" },
];

describe("consentRedirect", () => {
	const good = [
		"https://claude.ai/api/mcp/auth_callback?code=abc&state=x",
		"http://localhost:5173/callback",
		"http://127.0.0.1:33418/cb?code=1",
		"http://[::1]:8080/cb",
	];
	const bad: unknown[] = [
		"javascript:alert(1)",
		"JavaScript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"//evil.example/cb",
		"/relative/path",
		"https://user:pass@claude.ai/cb",
		"https://user@claude.ai/cb",
		"http://evil.example/cb",
		"http://localhost.evil.example/cb",
		"http://127.0.0.2/cb",
		" https://claude.ai/cb",
		"https://claude.ai/cb\n",
		"https://claude.ai/c\tb",
		"https://claude.ai/\u0085cb",
		"https://claude.ai/" + "a".repeat(8192),
		"",
		"not a url",
		"ftp://claude.ai/cb",
		"file:///etc/passwd",
		null,
		undefined,
		42,
		{ href: "https://claude.ai/" },
	];

	it("returns a good address as given, never re-serialised", () => {
		for (const url of good) expect(consentRedirect(url)).toBe(url);
		expect(consentRedirect("https://Claude.AI/cb?x=%7E")).toBe("https://Claude.AI/cb?x=%7E");
	});

	it("refuses every other address", () => {
		for (const url of bad) expect(consentRedirect(url), String(url)).toBeNull();
	});

	it("accepts 8192 characters and no more", () => {
		const base = "https://claude.ai/";
		expect(consentRedirect(base + "a".repeat(8192 - base.length))).not.toBeNull();
		expect(consentRedirect(base + "a".repeat(8193 - base.length))).toBeNull();
	});
});

describe("ConsentCard", () => {
	it("shows the title, lead, return address and who the answer is for, Allow first", () => {
		app = mount(ConsentFixture, { target: document.body, props: {} });
		flushSync();
		expect(q("h1#consent-title")!.textContent).toBe("Connect Claude");
		expect(q("#lead")!.textContent).toContain("Example");
		expect(q("[data-slot=consent-returns-to]")!.textContent).toBe("https://claude.ai/api/mcp/auth_callback");
		expect([...document.querySelectorAll("[data-slot=approval-who] dt")].map((d) => d.textContent)).toEqual(["Approving for", "Who it affects", "You approve as"]);
		expect(q("[data-slot=approval-who]")!.textContent).toContain("Signed in as ann@example.com");
		const buttons = [...document.querySelectorAll("[data-consent]")].map((b) => b.textContent?.trim());
		expect(buttons).toEqual(["Allow", "Deny"]);
	});

	it("follows what is picked on the card", () => {
		const props = $state({ who: { scope: "organization", owner: "Example", affects: "Its members.", role: "Owner of Example", account: "ann" } as Who });
		app = mount(ConsentFixture, { target: document.body, props });
		flushSync();
		props.who = { ...props.who, scope: "project", owner: "Web in Acme", role: "Admin of Acme" };
		flushSync();
		const lines = [...document.querySelectorAll("[data-slot=approval-who] dd")].map((d) => d.textContent?.replace(/\s+/g, " ").trim());
		expect(lines).toEqual(["Web in Acme Project", "Its members.", "Admin of Acme Signed in as ann"]);
	});

	it("shows the warning only for an unverified app", () => {
		app = mount(ConsentFixture, { target: document.body, props: { unverified: false } });
		flushSync();
		expect(q("[data-slot=consent-unverified]")).toBeNull();
		unmount(app);
		app = mount(ConsentFixture, { target: document.body, props: { unverified: true } });
		flushSync();
		expect(q("[data-slot=consent-unverified]")!.textContent).toContain("Unverified app");
	});

	it("in callback mode runs onallow or ondeny and never posts the page", () => {
		const onallow = vi.fn();
		const ondeny = vi.fn();
		app = mount(ConsentFixture, { target: document.body, props: { onallow, ondeny } });
		flushSync();
		let posted = true;
		document.addEventListener("submit", (e) => (posted = !e.defaultPrevented));
		form().requestSubmit(allow());
		expect(onallow).toHaveBeenCalledOnce();
		expect(posted).toBe(false);
		form().requestSubmit(deny());
		expect(ondeny).toHaveBeenCalledOnce();
	});

	it("turns Allow off with a problem, described by it, and Enter submits nothing", () => {
		const onallow = vi.fn();
		app = mount(ConsentFixture, { target: document.body, props: { onallow, problem: "Pick at least one organisation." } });
		flushSync();
		expect(allow().disabled).toBe(true);
		expect(deny().disabled).toBe(false);
		const problem = q(`#${allow().getAttribute("aria-describedby")}`)!;
		expect(problem.textContent).toBe("Pick at least one organisation.");
		expect(problem.getAttribute("role")).toBe("status");
		form().requestSubmit();
		expect(onallow).not.toHaveBeenCalled();
	});

	it("has no description link without a problem", () => {
		app = mount(ConsentFixture, { target: document.body, props: {} });
		flushSync();
		expect(allow().disabled).toBe(false);
		expect(allow().hasAttribute("aria-describedby")).toBe(false);
	});

	it("disables both buttons while busy and ignores a submit then", () => {
		const onallow = vi.fn();
		app = mount(ConsentFixture, { target: document.body, props: { onallow, busy: true } });
		flushSync();
		expect(allow().disabled).toBe(true);
		expect(deny().disabled).toBe(true);
		form().dispatchEvent(new SubmitEvent("submit", { cancelable: true, submitter: allow() }));
		expect(onallow).not.toHaveBeenCalled();
	});

	it("shows an error as an alert", () => {
		app = mount(ConsentFixture, { target: document.body, props: { error: "The request expired." } });
		flushSync();
		const notice = q("[data-slot=notice]")!;
		expect(notice.getAttribute("role")).toBe("alert");
		expect(notice.textContent).toContain("The request expired.");
	});

	it("in form mode posts to each action with the choices and sets busy", () => {
		const props = $state({ allowAction: "?/allow", denyAction: "?/deny", items: scopes, name: "scope", ticked: ["report"], busy: false });
		app = mount(ConsentFixture, { target: document.body, props });
		flushSync();
		expect(form().method).toBe("post");
		expect(allow().getAttribute("formaction")).toBe("?/allow");
		expect(deny().getAttribute("formaction")).toBe("?/deny");
		let data: FormData | undefined;
		document.addEventListener(
			"submit",
			(e) => {
				e.preventDefault();
				data = new FormData(e.target as HTMLFormElement, e.submitter);
			},
			{ capture: true },
		);
		form().requestSubmit(allow());
		flushSync();
		expect(data!.getAll("scope")).toEqual(["report"]);
		expect(allow().disabled).toBe(true);
		expect(deny().disabled).toBe(true);
	});
});

describe("ConsentScopes", () => {
	it("shows locked items with a check mark and the rest as boxes, in items order", () => {
		app = mount(ConsentFixture, { target: document.body, props: { items: scopes, ticked: [] } });
		flushSync();
		const rows = [...document.querySelectorAll<HTMLElement>("[data-scope]")];
		expect(rows.map((r) => r.dataset.scope)).toEqual(["read", "report", "work"]);
		expect(rows[0].querySelector("[data-slot=checkbox]")).toBeNull();
		expect(rows[1].querySelector("[data-slot=checkbox]")).not.toBeNull();
		expect(q("fieldset legend")!.textContent).toBe("It will be able to");
	});

	it("keeps the ticked values in items order, locked ones never among them", () => {
		app = mount(ConsentFixture, { target: document.body, props: { items: scopes, ticked: [] } });
		flushSync();
		q<HTMLButtonElement>("[data-scope=work] [data-slot=checkbox]")!.click();
		flushSync();
		q<HTMLButtonElement>("[data-scope=report] [data-slot=checkbox]")!.click();
		flushSync();
		expect(q("#ticked")!.textContent).toBe("report,work");
		q<HTMLButtonElement>("[data-scope=work] [data-slot=checkbox]")!.click();
		flushSync();
		expect(q("#ticked")!.textContent).toBe("report");
	});

	it("posts nothing without a name", () => {
		app = mount(ConsentFixture, { target: document.body, props: { items: scopes, ticked: ["report", "work"] } });
		flushSync();
		const data = new FormData(form());
		expect([...data.keys()].filter((k) => k !== "note")).toEqual([]);
	});
});

describe("ConsentUnavailable", () => {
	it("shows the message, Try again only with a retry link, and the home link", () => {
		app = mount(ConsentUnavailable, {
			target: document.body,
			props: { title: "Link expired", message: "Start connecting again from Claude.", homeHref: "/", homeLabel: "Go home" },
		});
		flushSync();
		expect(q("h1")!.textContent).toBe("Link expired");
		let links = [...document.querySelectorAll("a")].map((a) => [a.textContent?.trim(), a.getAttribute("href")]);
		expect(links).toEqual([["Go home", "/"]]);
		unmount(app);
		app = mount(ConsentUnavailable, {
			target: document.body,
			props: { title: "Failed", message: "Something went wrong.", retryHref: "?retry", homeHref: "/", homeLabel: "Go home" },
		});
		flushSync();
		links = [...document.querySelectorAll("a")].map((a) => [a.textContent?.trim(), a.getAttribute("href")]);
		expect(links).toEqual([
			["Try again", "?retry"],
			["Go home", "/"],
		]);
	});
});
