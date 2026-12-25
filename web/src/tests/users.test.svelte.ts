// The Users page's list (Product Kit axxt). Widths, themes and the 44 px were checked in a browser (the PR has the pictures).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forcePhone } from "../lib/index.js";
import UsersFixture, { type Account } from "./UsersFixture.svelte";

let app: Record<string, unknown> | undefined;

afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	forcePhone(null);
});

const people: Account[] = [
	{ id: 1, name: "Alex Owner", email: "owner@example.com", joinedAt: "2026-11-05T10:00:00Z", lastUsedAt: "2026-12-25T10:00:00Z", owner: true, you: true, verified: true, plan: "Pro" },
	{ id: 2, name: "Mira Okafor", email: "mira@example.com", joinedAt: "2026-12-24T10:00:00Z", lastUsedAt: "2026-12-20T10:00:00Z", verified: true, plan: "Free" },
	{ id: 3, name: "", email: "tane@example.org", joinedAt: "2026-12-23T10:00:00Z", lastUsedAt: null, verified: false, plan: "Free" },
	{ id: 4, name: "Sam Rivera", email: "sam@example.net", joinedAt: "2026-12-12T10:00:00Z", lastUsedAt: "2026-12-13T10:00:00Z", blocked: true, reason: "spam", plan: "Free" },
	{ id: 5, name: "Ana Costa", email: "ana@example.com", joinedAt: "2026-12-02T10:00:00Z", lastUsedAt: "2026-12-23T10:00:00Z", deletionAt: "2026-12-30T10:00:00Z", plan: "Free" },
];

const show = (props: Record<string, unknown> = {}) => {
	app = mount(UsersFixture, { target: document.body, props: { users: people, formatDate: (iso: string) => iso.slice(0, 10), ...props } } as never);
	flushSync();
};
const text = (el: Element | null | undefined) => el?.textContent?.replace(/\s+/g, " ").trim();
const headings = () => [...document.querySelectorAll("thead th")].map(text);
const rows = () => [...document.querySelectorAll("tbody tr")];
const cells = (name: string) => [...row(name).querySelectorAll("td")].map(text);
const names = () => rows().map((row) => text(row.querySelector("td span.font-medium")));
const row = (name: string) => rows().find((r) => text(r)!.includes(name))!;
const badges = (name: string) => [...row(name).querySelectorAll("[data-slot=badge]")].map(text);
const count = () => text(document.querySelector("[role=status]"));
const search = (query: string) => {
	const box = document.querySelector<HTMLInputElement>("input[type=search]")!;
	box.value = query;
	box.dispatchEvent(new Event("input", { bubbles: true }));
	flushSync();
};
const sortBy = (label: string) => {
	[...document.querySelectorAll<HTMLButtonElement>("thead button")].find((b) => text(b) === label)!.click();
	flushSync();
};

describe("UserList", () => {
	it("lists everyone, newest first, with who they are, when they joined and last used it", () => {
		show();
		expect(headings()).toEqual(["User", "Joined", "Last used"]);
		expect(names()).toEqual(["Mira Okafor", "tane@example.org", "Sam Rivera", "Ana Costa", "Alex Owner"]);
		expect(count()).toBe("5 of 5 users");
		expect(cells("Mira")).toEqual(["Mira Okafor mira@example.com", "2026-12-24", "2026-12-20"]);
		// Without a name the email stands once, as the name.
		expect(cells("tane")).toEqual(["tane@example.org not verified", "2026-12-23", "Signed out"]);
	});

	it("marks only what the product says", () => {
		show();
		expect(["Alex", "Mira", "tane", "Sam", "Ana"].map(badges)).toEqual([["owner", "you"], [], ["not verified"], ["blocked"], ["deleted on 2026-12-30"]]);
	});

	it("leaves out Last used where the product does not know it, and names an account with neither name nor email by its id", () => {
		show({ users: [{ id: "usr_1", name: null, joinedAt: "2026-12-01T00:00:00Z" }] });
		expect(headings()).toEqual(["User", "Joined"]);
		expect(names()).toEqual(["usr_1"]);
		expect(document.querySelector("input")!.getAttribute("aria-label")).toBe("Search by name");
	});

	it("sorts by the moment, not by the text shown, with people signed out before the oldest", () => {
		show({ formatDate: (iso: string) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}` });
		sortBy("Last used");
		expect(names()).toEqual(["Alex Owner", "Ana Costa", "Mira Okafor", "Sam Rivera", "tane@example.org"]);
		sortBy("Last used");
		expect(names()[0]).toBe("tane@example.org");
		sortBy("Joined");
		expect(names()[0]).toBe("Mira Okafor");
	});

	it("searches names and emails in the browser, and not a product's column unless it says so", () => {
		const fetching = vi.spyOn(globalThis, "fetch");
		const before = location.href;
		show({ own: true });
		search("example.com");
		expect(names()).toEqual(["Mira Okafor", "Ana Costa", "Alex Owner"]);
		expect(count()).toBe("3 of 5 users");
		search("free");
		expect(document.querySelector("[data-slot=data-table-empty]")!.textContent).toContain("No user matches.");
		search("seat-4");
		expect(names()).toEqual(["Sam Rivera"]);
		expect(fetching).not.toHaveBeenCalled();
		expect(location.href).toBe(before);
		fetching.mockRestore();
	});

	it("says when only the newest are here", () => {
		show({ total: 1200 });
		expect(count()).toBe("5 of 1200 users");
		expect(text(document.querySelector("[data-slot=notice]"))).toBe("Only the 5 newest users are listed and searched.");
	});

	it("has an empty list", () => {
		show({ users: [] });
		expect(text(document.querySelector("[data-slot=data-table-empty]"))).toBe("No users yet.");
		expect(document.querySelector("[data-slot=notice]")).toBeNull();
	});

	it("takes the product's columns, cells and note", () => {
		show({ own: true });
		expect(headings()).toEqual(["User", "Joined", "Last used", "Plan", "Seat"]);
		expect(document.querySelector("[data-plan='1']")!.textContent).toBe("Pro");
		expect(text(row("Sam"))).toContain("Blocked: spam");
		expect(text(row("Mira"))).not.toContain("Blocked");
	});

	it("shows a menu only where the product has something to do, and says for whom", async () => {
		forcePhone(true);
		const block = vi.fn();
		show({ actions: (user: Account) => (user.owner ? [] : [{ label: "Block", destructive: true, onselect: () => block(user.id) }]) });
		const menu = (name: string) => row(name).querySelector<HTMLButtonElement>("[data-slot=row-menu] button");
		expect(menu("Alex")).toBeNull();
		expect(menu("tane")!.getAttribute("aria-label")).toBe("More actions for tane@example.org");
		menu("tane")!.click();
		flushSync();
		document.querySelector<HTMLButtonElement>("[data-menu-key=Block]")!.click();
		await vi.waitFor(() => expect(block).toHaveBeenCalledExactlyOnceWith(3));
	});

	it("has no menu column in a product with no actions", () => {
		show();
		expect(document.querySelector("[data-slot=row-menu]")).toBeNull();
		expect(headings()).not.toContain("Actions");
	});

	it("shows names as text", () => {
		show({ users: [{ id: 1, name: "<img src=x onerror=alert(1)>", email: "<b>x</b>", joinedAt: "2026-12-01T00:00:00Z" }] });
		expect(document.querySelector("tbody img, tbody b")).toBeNull();
		expect(names()).toEqual(["<img src=x onerror=alert(1)>"]);
	});

	it("shows 50 at a time", () => {
		show({ users: Array.from({ length: 120 }, (_, i) => ({ id: i, name: `u${i}`, joinedAt: new Date(Date.UTC(2026, 0, 1 + i)).toISOString() })) });
		expect(rows()).toHaveLength(50);
		expect(names()[0]).toBe("u119");
	});
});
