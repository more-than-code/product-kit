// The Markdown view in a browser (Product Kit qceh): both layers, and the component.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Markdown, renderMarkdown, sanitizeMarkdown } from "../lib/components/markdown/index.js";
import { XSS, inertProblems } from "./markdown-xss.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const both = (src: string, opts = {}) => sanitizeMarkdown(renderMarkdown(src, opts).html);

describe("both layers", () => {
	it.each(XSS)("leave %j inert", (src) => {
		for (const opts of [{}, { images: "allow" }, { images: () => "show" }, { headingIds: true, showHost: true }]) {
			const out = both(src, opts);
			expect(inertProblems(out), JSON.stringify(opts)).toEqual([]);
			const div = document.createElement("div");
			div.innerHTML = out;
			expect(div.querySelector("script, iframe, svg, style, form, input, [onerror], [onload], [onmouseover], [ontoggle]")).toBeNull();
		}
	});

	it("drops style, forms and style attributes that a product's extension wrote", () => {
		const out = sanitizeMarkdown('<p style="color:red">a</p><style>p{}</style><form><input><button>b</button></form><select><option>o</option></select>');
		expect(out).toBe("<p>a</p>bo");
	});

	it("keeps rel on a new-tab link, whatever rel it had", () => {
		expect(sanitizeMarkdown('<a href="https://a.example" target="_blank" rel="opener">a</a>')).toBe(
			'<a href="https://a.example" target="_blank" rel="noopener noreferrer nofollow">a</a>',
		);
		expect(sanitizeMarkdown('<a href="/p" data-internal="">a</a>')).toBe('<a href="/p" data-internal="">a</a>');
	});

	it("keeps a text link's reason (ir8d) and a protocol-relative link's host note (11u4)", () => {
		const link = () => ({ kind: "text" as const, title: "Link left out: not an allowed host" });
		expect(both("[a](https://x.example)", { link })).toBe('<p><span title="Link left out: not an allowed host">a</span></p>\n');
		expect(both("[x](//evil.example)", { showHost: true })).toContain('</a> <span class="link-host">(evil.example)</span>');
	});

	it("keeps an image written in the text when the product shows it (95iz)", () => {
		const src = "data:image/png;base64,iVBORw0KGgo=";
		const div = document.createElement("div");
		div.innerHTML = both(`![dot](${src})`, { images: () => "show" });
		expect(div.querySelector("img")!.getAttribute("src")).toBe(src);
		expect(div.querySelector("img")!.alt).toBe("dot");
		expect(both(`![dot](${src})`, { images: "allow" })).toBe("<p>dot</p>\n");
	});

	it("keeps tags and attributes a product allows", () => {
		const html = '<button type="button" data-speak="x" aria-label="Speak">s</button>';
		expect(sanitizeMarkdown(html)).toBe("s");
		expect(sanitizeMarkdown(html, { allow: { tags: ["button"] } })).toBe(html);
	});

	it("keeps heading ids that DOMPurify would take for document properties", () => {
		const src = "## Images\n## Title\n## Setup\n## Cookie\n## Location";
		const { html, headings } = renderMarkdown(src, { headingIds: true });
		const div = document.createElement("div");
		div.innerHTML = sanitizeMarkdown(html);
		expect([...div.querySelectorAll("h2")].map((h) => h.id)).toEqual(headings.map((h) => h.id));
		expect(headings.map((h) => h.id)).toEqual(["images", "title", "setup", "cookie", "location"]);
		div.innerHTML = sanitizeMarkdown('<img id="images" src="/a.png"><p id="title">x</p>');
		expect(div.querySelector("img")!.id).toBe("");
		expect(div.querySelector("p")!.id).toBe("");
	});

	it("shows a task list's boxes as marks", () => {
		expect(both("- [x] done\n- [ ] todo")).toBe(
			'<ul>\n<li><span data-task="done">☑</span> done</li>\n<li><span data-task="todo">☐</span> todo</li>\n</ul>\n',
		);
	});

	it("rewrites entities, which is why a server-rendered page cleans after mount", () => {
		const out = renderMarkdown("it's").html;
		expect(out).toBe("<p>it&#39;s</p>\n");
		expect(sanitizeMarkdown(out)).toBe("<p>it's</p>\n");
	});
});

describe("Markdown", () => {
	it("renders, cleans and styles the text, with headings and links", async () => {
		const onheadings = vi.fn();
		app = mount(Markdown, {
			target: document.body,
			props: { source: "# Hi\n\n[a](https://a.example) <b>x</b>", options: { headingIds: true }, onheadings },
		});
		flushSync();
		const root = document.querySelector<HTMLElement>("[data-slot=markdown]")!;
		expect(root.className).toContain("kit-markdown");
		expect(root.className).toContain("text-sm");
		expect(root.querySelector("h1")!.id).toBe("hi");
		expect(root.querySelector("a")!.rel).toBe("noopener noreferrer nofollow");
		expect(root.textContent).toContain("<b>x</b>");
		await tick();
		expect(onheadings).toHaveBeenLastCalledWith([{ depth: 1, text: "Hi", id: "hi" }]);
	});

	it("keeps heading ids in the component, with serverRendered too, after mount", async () => {
		const onheadings = vi.fn();
		app = mount(Markdown, { target: document.body, props: { source: "## Images\n## Title", options: { headingIds: true }, serverRendered: true, onheadings } });
		flushSync();
		await tick();
		const ids = [...document.querySelectorAll("[data-slot=markdown] h2")].map((h) => h.id);
		expect(ids).toEqual(["images", "title"]);
		expect(onheadings).toHaveBeenLastCalledWith([
			{ depth: 2, text: "Images", id: "images" },
			{ depth: 2, text: "Title", id: "title" },
		]);
	});

	it("takes breaks, dense, demoteHeadings and class", () => {
		app = mount(Markdown, { target: document.body, props: { source: "a\nb", breaks: true, dense: true, demoteHeadings: true, class: "mine" } });
		flushSync();
		const root = document.querySelector<HTMLElement>("[data-slot=markdown]")!;
		expect(root.querySelector("br")).not.toBeNull();
		expect(root.className).toContain("text-[13px]");
		expect(root.classList.contains("demote-headings")).toBe(true);
		expect(root.classList.contains("mine")).toBe(true);
	});

	it("adds a Copy button per code block that copies its exact text", async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
		app = mount(Markdown, { target: document.body, props: { source: "```\nrm -rf <x>\n```\n\n```\ntwo\n```", copiedLabel: "Kopiert" } });
		flushSync();
		const buttons = document.querySelectorAll<HTMLButtonElement>("pre > button[data-copy-code]");
		expect(buttons).toHaveLength(2);
		expect(buttons[0].textContent).toBe("Copy");
		buttons[0].click();
		await tick();
		await Promise.resolve();
		expect(writeText).toHaveBeenCalledWith("rm -rf <x>\n");
		expect(buttons[0].textContent).toBe("Kopiert");
	});

	it("adds no Copy button with copyCode off", () => {
		app = mount(Markdown, { target: document.body, props: { source: "```\nx\n```", copyCode: false } });
		flushSync();
		expect(document.querySelector("button[data-copy-code]")).toBeNull();
	});

	it("cleans before the first write without serverRendered, and after mount with it", async () => {
		app = mount(Markdown, { target: document.body, props: { source: "it's" } });
		expect(document.querySelector("[data-slot=markdown]")!.innerHTML).toContain("it's");
		unmount(app);
		document.body.innerHTML = "";
		const seen: string[] = [];
		app = mount(Markdown, { target: document.body, props: { source: "it's", serverRendered: true } });
		const root = () => document.querySelector("[data-slot=markdown]")!;
		seen.push(root().innerHTML);
		flushSync();
		await tick();
		seen.push(root().innerHTML);
		expect(seen[1]).toBe("<p>it's</p>\n");
	});
});
