// Help and feedback, and the person's own chats.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { ChatsPage, type PastChat } from "../lib/components/help-page/index.js";
import HelpPageFixture from "./HelpPageFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});
beforeAll(() => {
	window.matchMedia ??= (() => ({ matches: false, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia;
});

const one = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector);

describe("HelpPage", () => {
	const chats = { href: "/chats", label: "My chats" };
	const reports = { href: "/reports", label: "My reports" };

	it("has the title, the ways to the reports and the chats, and the form, in that order", () => {
		app = mount(HelpPageFixture, { target: document.body, props: { chats, reports } });
		const parts = [...document.querySelectorAll("nav, h1, a, form")];
		expect(parts.map((el) => el.tagName)).toEqual(["NAV", "H1", "A", "A", "FORM"]);
		expect(parts.slice(2, 4).map((el) => [el.getAttribute("href"), el.textContent])).toEqual([
			["/reports", "My reports"],
			["/chats", "My chats"],
		]);
	});

	it.each([
		["reports", { reports }, ["My reports"]],
		["chats", { chats }, ["My chats"]],
		["neither", {}, []],
	])("shows only the ways it is given: %s", (_, props, labels) => {
		app = mount(HelpPageFixture, { target: document.body, props });
		expect([...document.querySelectorAll("a")].map((a) => a.textContent)).toEqual(labels);
		expect(one("form")).not.toBeNull();
	});
});

describe("ChatsPage", () => {
	const two: PastChat[] = [
		{ id: "a", title: "Why is my <b>host</b> offline?", updatedAt: "2026-12-29T03:00:00Z" },
		{ id: "b", title: "How do I connect?", updatedAt: "2026-12-28T03:00:00Z" },
	];
	const show = (over: Record<string, unknown> = {}) => {
		const props = $state({
			title: "My chats",
			chats: two as PastChat[] | null,
			failed: false,
			formatDate: (iso: string) => iso.slice(0, 10),
			onretry: vi.fn(),
			onopen: vi.fn(),
			ondelete: vi.fn(async (_: PastChat) => {}),
			...over,
		});
		app = mount(ChatsPage, { target: document.body, props });
		flushSync();
		return props;
	};
	const button = (text: string, within: ParentNode = document) => [...within.querySelectorAll("button")].find((b) => b.textContent!.trim() === text)!;
	const row = (id: string) => one(`[data-chat-id=${id}]`)!;
	const dialog = () => one('[role="alertdialog"]');
	const ask = async (id: string) => {
		button("Delete", row(id)).focus();
		button("Delete", row(id)).click();
		await vi.waitFor(() => expect(dialog()).not.toBeNull());
	};

	it("lists each chat with its date, its title as text, and buttons that name it", () => {
		show();
		expect(row("a").textContent).toContain("Why is my <b>host</b> offline?");
		expect(row("a").querySelector("time")!.textContent).toBe("2026-12-29");
		const names = button("Delete", row("b")).getAttribute("aria-labelledby")!.split(" ").map((id) => document.getElementById(id)!.textContent!.trim());
		expect(names).toEqual(["Delete", "How do I connect?"]);
	});

	it("opens a chat, and says so when that failed", async () => {
		const props = show();
		button("Open", row("b")).click();
		await tick();
		expect(props.onopen).toHaveBeenCalledWith(two[1]);
		expect(document.body.textContent).not.toContain("could not be opened");
		props.onopen.mockRejectedValueOnce(new Error("gone"));
		button("Open", row("b")).click();
		await vi.waitFor(() => expect(row("b").textContent).toContain("The chat could not be opened."));
		expect(row("a").textContent).not.toContain("could not be opened");
	});

	it("asks before it deletes, and then puts the focus on the page, as the button is gone", async () => {
		const props = show();
		props.ondelete.mockImplementation(async (chat) => {
			props.chats = two.filter((c) => c.id !== chat.id);
		});
		await ask("a");
		expect(dialog()!.textContent).toContain("Why is my <b>host</b> offline?");
		expect(props.ondelete).not.toHaveBeenCalled();
		button("Delete", dialog()!).click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(props.ondelete).toHaveBeenCalledWith(two[0]);
		expect(row("a")).toBeNull();
		await vi.waitFor(() => expect(document.activeElement).toBe(one("[data-slot=chats-page]")));
	});

	it("keeps the question open when the delete failed, and gives the focus back on Cancel", async () => {
		const props = show();
		props.ondelete.mockRejectedValueOnce(new Error("offline"));
		await ask("a");
		button("Delete", dialog()!).click();
		await vi.waitFor(() => expect(dialog()!.textContent).toContain("The chat was not deleted."));
		button("Cancel", dialog()!).click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		await vi.waitFor(() => expect(document.activeElement).toBe(button("Delete", row("a"))));
	});

	it("tells loading, empty and failed apart, and keeps the last list when a later read fails", () => {
		const props = show({ chats: null });
		expect(one("[role=status]")).not.toBeNull();
		props.chats = [];
		flushSync();
		expect(one("[role=status]")).toBeNull();
		expect(document.body.textContent).toContain("You have no chats yet.");
		props.chats = null;
		props.failed = true;
		flushSync();
		expect(one("[role=status]")).toBeNull();
		button("Try again").click();
		expect(props.onretry).toHaveBeenCalledOnce();
		props.chats = two;
		flushSync();
		expect(row("a")).not.toBeNull();
		expect(document.body.textContent).toContain("Your chats could not be loaded.");
	});
});
