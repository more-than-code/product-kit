// Section navigation of a long page. jsdom has no layout: tests set each section's top.
import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SectionNav, type SectionNavGroup, type SectionNavItem } from "../lib/components/section-nav/index.js";
import { activeSection, idFromHash, toGroups } from "../lib/components/section-nav/section-nav.js";
import { back, calls, enter, load, replaced, visit } from "./stubs/app-navigation.js";
import { page } from "./stubs/app-state.svelte.js";

const NAMES = ["Usage", "Skills", "Rules", "Repositories", "People"];
const five: SectionNavItem[] = NAMES.map((label) => ({ id: label.toLowerCase(), label }));

let app: Record<string, unknown> | undefined;
let resized: () => void = () => {};
let tops: Record<string, number>;
let scrolled: { id: string; behavior?: string }[];
let reduced = false;

beforeEach(() => {
	load("/projects/abc?tab=1");
	calls.length = replaced.length = 0;
	tops = { usage: 100, skills: 700, rules: 1300, repositories: 1900, people: 2500 };
	scrolled = [];
	reduced = false;
	vi.stubGlobal("matchMedia", () => ({ matches: reduced }));
	vi.stubGlobal("requestAnimationFrame", (run: () => void) => (run(), 1));
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(run: () => void) {
				resized = run;
			}
			observe() {}
			unobserve() {}
			disconnect() {}
		}
	);
	Element.prototype.getClientRects = function () {
		return { length: this.closest("[hidden]") ? 0 : 1 } as DOMRectList;
	};
	Element.prototype.scrollIntoView = function (opts) {
		scrolled.push({ id: this.id, behavior: (opts as ScrollIntoViewOptions).behavior });
	};
	vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
		return { top: tops[this.id] ?? 0 } as DOMRect;
	});
});

afterEach(() => {
	if (app) void unmount(app);
	app = undefined;
	document.body.replaceChildren();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

const html = (ids: string[]) => `<div>${ids.map((id) => `<section id="${id}"></section>`).join("")}</div>`;

function show(sections: readonly SectionNavItem[] | readonly SectionNavGroup[] = five, more: Record<string, unknown> = {}, drawn = Object.keys(tops)) {
	const children = createRawSnippet(() => ({ render: () => html(drawn) }));
	app = mount(SectionNav as never, { target: document.body, props: { sections, children, ...more } } as never);
	flushSync();
}
const slot = (name: string) => document.querySelector<HTMLElement>(`[data-slot=section-nav-${name}]`);
const links = () => [...slot("sidebar")!.querySelectorAll("a")];
const current = () => links().filter((a) => a.ariaCurrent ?? a.getAttribute("aria-current")).map((a) => a.textContent);
const menu = () => slot("menu")!.querySelector("select")!;
function scrollBy(px: number) {
	for (const id in tops) tops[id] -= px;
	window.dispatchEvent(new Event("scroll"));
	flushSync();
}
function press(link: HTMLElement, init: MouseEventInit = {}) {
	link.dispatchEvent(new Event("pointerdown", { bubbles: true }));
	const event = new MouseEvent("click", { bubbles: true, cancelable: true, ...init });
	link.dispatchEvent(event);
	flushSync();
	return event;
}
function choose(value: string) {
	menu().value = value;
	menu().dispatchEvent(new Event("change", { bubbles: true }));
	flushSync();
}

describe("SectionNav", () => {
	it("lists the sections as links, in the sidebar and in the menu", () => {
		show();
		expect(links().map((a) => [a.textContent, a.getAttribute("href")])).toEqual(NAMES.map((n) => [n, `#${n.toLowerCase()}`]));
		expect([...menu().options].map((o) => o.text)).toEqual(NAMES);
		expect(slot("sidebar")!.getAttribute("aria-label")).toBe("On this page");
		expect(menu().labels![0].textContent).toBe("Jump to:");
		expect(current()).toEqual(["Usage"]);
	});

	it("draws nothing under five items, and keeps the content when the fifth arrives", () => {
		const props = $state({ sections: five.slice(0, 4), children: createRawSnippet(() => ({ render: () => html(["usage"]) })) });
		app = mount(SectionNav as never, { target: document.body, props } as never);
		flushSync();
		expect(document.querySelector("nav")).toBeNull();
		const section = document.getElementById("usage");
		props.sections = five;
		flushSync();
		expect(document.querySelectorAll("nav")).toHaveLength(2);
		expect(document.getElementById("usage")).toBe(section);
	});

	it("follows the scroll and keeps the address on the section, with no step in Back", () => {
		show();
		scrollBy(700);
		expect(current()).toEqual(["Skills"]);
		expect(menu().value).toBe("#skills");
		expect(replaced.map((r) => r.href)).toEqual(["#skills"]);
		expect(location.pathname + location.search + location.hash).toBe("/projects/abc?tab=1#skills");
		scrollBy(10);
		expect(replaced).toHaveLength(1);
		scrollBy(-710);
		expect(current()).toEqual(["Usage"]);
		expect(calls).toEqual([]);
	});

	it("leaves the address alone where it draws nothing", () => {
		show(five.slice(0, 4));
		scrollBy(700);
		expect(replaced).toEqual([]);
	});

	it("jumps on a click and stays on that section until the person moves", () => {
		show();
		expect(press(links()[4]).defaultPrevented).toBe(true);
		expect(scrolled).toEqual([{ id: "people", behavior: "smooth" }]);
		expect(location.hash).toBe("#people");
		expect(document.activeElement!.id).toBe("people");
		scrollBy(1950); // the end of the page: People never reaches the top
		expect(current()).toEqual(["People"]);
		window.dispatchEvent(new Event("wheel"));
		scrollBy(0);
		expect(current()).toEqual(["Repositories"]);
	});

	it("gives the section back as it was once focus leaves it", () => {
		show();
		press(links()[1]);
		const section = document.getElementById("skills")!;
		expect(section.tabIndex).toBe(-1);
		section.blur();
		expect(section.hasAttribute("tabindex")).toBe(false);
	});

	it("leaves a click for a new tab to the browser", () => {
		show();
		expect(press(links()[1], { ctrlKey: true }).defaultPrevented).toBe(false);
		expect(scrolled).toEqual([]);
	});

	it("does not animate for people who turned motion off", () => {
		reduced = true;
		show();
		press(links()[1]);
		expect(scrolled[0].behavior).toBe("instant");
	});

	it("jumps from the menu, and keeps focus there for the arrow keys", () => {
		show();
		menu().focus();
		choose("#rules");
		expect(scrolled.map((s) => s.id)).toEqual(["rules"]);
		expect(current()).toEqual(["Rules"]);
		expect(document.activeElement).toBe(menu());
	});

	it("lands on the section in the address, also when it is drawn later", () => {
		load("/projects/abc#people");
		show(five, {}, []);
		expect(scrolled).toEqual([]);
		expect(current()).toEqual(["People"]);
		slot("content")!.innerHTML = html(Object.keys(tops));
		resized();
		resized(); // data above it grows: still in place
		expect(scrolled.map((s) => s.id)).toEqual(["people", "people"]);
		window.dispatchEvent(new Event("touchmove"));
		resized();
		expect(scrolled).toHaveLength(2);
		expect(replaced).toEqual([]);
	});

	it("starts at the top without a section in the address, or with one it does not have", () => {
		load("/projects/abc#other");
		show();
		expect(current()).toEqual(["Usage"]);
		expect(scrolled).toEqual([]);
	});

	it("follows a link on the page to a section", () => {
		show();
		location.hash = "#rules";
		window.dispatchEvent(new HashChangeEvent("hashchange"));
		flushSync();
		expect(scrolled.map((s) => s.id)).toEqual(["rules"]);
		expect(current()).toEqual(["Rules"]);
	});

	it("keeps the address right when the person scrolls back to the section the page was opened on", () => {
		load("/projects/abc#rules");
		show();
		window.dispatchEvent(new Event("wheel"));
		scrollBy(1900);
		expect([current(), location.hash]).toEqual([["Repositories"], "#repositories"]);
		scrollBy(-600);
		expect([current(), location.hash]).toEqual([["Rules"], "#rules"]);
	});

	it("leaves the person where they were on Back, not on the section the page was opened on", () => {
		load("/projects/abc#rules");
		show();
		window.dispatchEvent(new Event("wheel"));
		scrollBy(2700);
		const entry = { address: location.href, pageUrl: history.state.pageUrl as string };
		void unmount(app!);
		document.body.replaceChildren();
		visit("/skills");
		tops = { usage: 100, skills: 700, rules: 1300, repositories: 1900, people: 2500 };

		// The page is mounted with the entry's url, then SvelteKit restores the scroll.
		history.replaceState(null, "", entry.pageUrl);
		page.url = new URL(entry.pageUrl);
		show();
		scrolled = [];
		back(entry, () => scrollBy(2700));
		resized();
		expect(scrolled).toEqual([]);
		expect([current(), location.hash]).toEqual([["People"], "#people"]);
	});

	it("goes to the section on Back when the sections are drawn later", () => {
		show(five, {}, []);
		back({ address: "/projects/abc#people" }, () => {});
		slot("content")!.innerHTML = html(Object.keys(tops));
		resized();
		expect(scrolled.map((s) => s.id)).toEqual(["people"]);
	});

	it("starts again when the same page opens for another record", () => {
		show();
		press(links()[4]);
		visit("/projects/def");
		flushSync();
		expect(current()).toEqual(["Usage"]);
		resized();
		expect(scrolled).toHaveLength(1);
		visit("/projects/ghi#rules");
		flushSync();
		expect(current()).toEqual(["Rules"]);
		expect(scrolled.at(-1)!.id).toBe("rules");
	});

	it("lands on the first page of a single-page app", () => {
		load("/projects/abc#rules");
		show();
		enter();
		expect(current()).toEqual(["Rules"]);
		expect(scrolled.at(-1)!.id).toBe("rules");
	});

	it("stays put when only the page's filters change", () => {
		load("/projects/abc#rules");
		show();
		window.dispatchEvent(new Event("wheel"));
		scrollBy(700); // some way into Skills
		expect(location.hash).toBe("#skills");
		scrolled = [];
		visit("/projects/abc?days=7#skills");
		visit("/projects/abc?days=30"); // a filter that drops the hash
		flushSync();
		expect(scrolled).toEqual([]);
		expect(current()).toEqual(["Skills"]);
	});

	it("takes groups with headings, and links to other pages", () => {
		const groups: SectionNavGroup[] = [
			{ heading: "Harbor", items: five.slice(0, 3) },
			{ heading: "Org", items: [{ href: "/org/members", label: "Members" }, { href: "/org/github", label: "GitHub" }] },
			{ heading: "Empty", items: [] },
		];
		show(groups);
		expect([...slot("sidebar")!.querySelectorAll("p")].map((p) => p.textContent)).toEqual(["Harbor", "Org"]);
		expect([...menu().querySelectorAll("optgroup")].map((g) => g.label)).toEqual(["Harbor", "Org"]);
		choose("/org/github");
		expect(calls.map((c) => c.href)).toEqual(["/org/github"]);
		expect(menu().value).toBe("#usage"); // until that page opens
	});

	it("indents the entries under a heading of their own, and leaves other lists level with their name", () => {
		const items = [{ id: "usage", label: "Usage" }, { href: "/org", label: "Organization" }];
		show([{ heading: "This project", items }, { items: five.slice(1) }]);
		const indented = () => links().map((a) => a.classList.contains("pl-5"));
		expect(indented()).toEqual([true, true, false, false, false, false]);
		void unmount(app!);
		show();
		expect(indented()).toEqual([false, false, false, false, false]);
	});

	describe("a sidebar taller than the window", () => {
		/** Two groups; the sidebar shows 0 to 100, a heading is 20 high and an entry 30. */
		const long = () => {
			show([
				{ heading: "First", items: five.slice(0, 2) },
				{ heading: "Second", items: five.slice(2) },
			]);
			const sidebar = slot("sidebar")!;
			vi.mocked(Element.prototype.getBoundingClientRect).mockImplementation(function (this: Element) {
				const box = (top: number, height: number) => ({ top: top - sidebar.scrollTop, bottom: top - sidebar.scrollTop + height }) as DOMRect;
				if (this === sidebar) return { top: 0, bottom: 100 } as DOMRect;
				if (this.tagName === "A") {
					const i = links().indexOf(this as HTMLAnchorElement);
					return box(20 + i * 30 + (i > 1 ? 20 : 0), 30);
				}
				if (this.parentElement === sidebar) return this === sidebar.firstElementChild ? box(0, 80) : box(80, 110);
				return { top: tops[this.id] ?? 0 } as DOMRect;
			});
			return sidebar;
		};

		it("scrolls itself just enough to show the current entry, and its heading above the first", () => {
			const sidebar = long();
			scrollBy(1900);
			expect(current()).toEqual(["Repositories"]);
			expect(sidebar.scrollTop).toBe(60); // its bottom is at 160
			scrollBy(-1200);
			expect(current()).toEqual(["Skills"]);
			expect(sidebar.scrollTop).toBe(50);
			scrollBy(-700);
			expect(current()).toEqual(["Usage"]);
			expect(sidebar.scrollTop).toBe(0);
			expect(scrolled).toEqual([]);
			expect(document.activeElement).toBe(document.body);
		});

		it("stays where the person scrolled it while the current entry is the same", () => {
			const sidebar = long();
			sidebar.scrollTop = 60;
			scrollBy(10);
			expect(sidebar.scrollTop).toBe(60);
		});
	});

	it("lists a tab's sections from three on, and a page's from five", () => {
		show(five.slice(0, 3), { inTab: true });
		expect(links()).toHaveLength(3);
		expect(menu().options).toHaveLength(3);
		scrollBy(700);
		expect(current()).toEqual(["Skills"]);
		void unmount(app!);
		show(five.slice(0, 2), { inTab: true });
		expect(document.querySelector("nav")).toBeNull();
	});

	it("leaves the address to the tab that shows, while its own tab is hidden", () => {
		document.body.hidden = true;
		show();
		scrollBy(700);
		expect(replaced).toEqual([]);
		document.body.hidden = false;
		scrollBy(10);
		expect(replaced.map((r) => r.href)).toEqual(["#skills"]);
	});

	it("marks a link as current on its own page", () => {
		load("/org/github");
		const sections = [...five.map((s) => ({ href: `/settings#${s.id}`, label: s.label })), { href: "/org/github", label: "GitHub" }];
		show(sections);
		expect(current()).toEqual(["GitHub"]);
		expect(links().at(-1)!.getAttribute("aria-current")).toBe("page");
		expect(menu().value).toBe("/org/github");
	});

	it("knows a header of the product's own", () => {
		show(five, { stickyTop: "3rem", class: "flex gap-6" });
		expect(document.querySelector<HTMLElement>("[data-slot=section-nav]")!.style.getPropertyValue("--section-nav-top")).toBe("3rem");
		expect(slot("content")!.className).toContain("gap-6");
	});
});

describe("section helpers", () => {
	const at = [{ id: "a", top: -500 }, { id: "b", top: 90 }, { id: "c", top: 600 }];
	it("finds the section in view", () => {
		expect(activeSection(at, 96, false)).toBe("b");
		expect(activeSection(at.map((s) => ({ ...s, top: s.top + 2000 })), 96, false)).toBe("a");
		expect(activeSection(at, 96, true)).toBe("c");
		expect(activeSection([], 96, false)).toBe("");
	});
	it("reads a hash", () => {
		expect(idFromHash("#test-accounts")).toBe("test-accounts");
		expect(idFromHash("#%E6%8A%80")).toBe("技");
		expect(idFromHash("#50%")).toBe("50%");
		expect(idFromHash("")).toBe("");
	});
	it("puts a plain list in one group", () => {
		expect(toGroups(five)).toEqual([{ items: five }]);
	});
});
