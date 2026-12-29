// @vitest-environment node
// Layer 1 of the Markdown view, with no DOM, as a server runs it.
import { describe, expect, it } from "vitest";
import type { MarkedExtension } from "marked";
import { defaultLinkKind, renderMarkdown, safeUrl, sanitizeMarkdown, type ImageDecision } from "../lib/components/markdown/index.js";
import { XSS, inertProblems } from "./markdown-xss.js";

const PNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";

const html = (src: string, opts = {}) => renderMarkdown(src, opts).html;

describe("renderMarkdown with no DOM", () => {
	it("runs on a server and sanitizeMarkdown returns its input there", () => {
		expect(typeof window).toBe("undefined");
		const out = html("**hi**");
		expect(out).toBe("<p><strong>hi</strong></p>\n");
		expect(sanitizeMarkdown(out)).toBe(out);
	});

	it.each(XSS)("leaves %j inert under every option set", (src) => {
		for (const opts of [{}, { rawHtml: "drop" }, { images: "allow" }, { images: "omit" }, { images: () => "show" }, { images: () => "link" }, { showHost: true, headingIds: true, breaks: true }]) {
			expect(inertProblems(html(src, opts)), JSON.stringify(opts)).toEqual([]);
		}
	});

	it("shows raw HTML as text, or drops it", () => {
		expect(html("a <b>b</b>")).toBe("<p>a &lt;b&gt;b&lt;/b&gt;</p>\n");
		expect(html("a <b>b</b>", { rawHtml: "drop" })).toBe("<p>a b</p>\n");
		expect(html("<div>block</div>", { rawHtml: "drop" })).toBe("");
	});

	it("never nests links: a linked image is the outer link's label", () => {
		const out = html("[![shot](https://img.example/a.png)](https://page.example)");
		expect(out.match(/<a /g)).toHaveLength(1);
		expect(out).toContain(">shot</a>");
		expect(out).not.toContain("<img");
	});

	it("opens an outside link in a new tab and keeps a path in this tab", () => {
		expect(html("[a](https://x.example/p)")).toBe(
			'<p><a href="https://x.example/p" target="_blank" rel="noopener noreferrer nofollow">a</a></p>\n',
		);
		expect(html("[a](/jobs?job=1)")).toBe('<p><a href="/jobs?job=1" data-internal>a</a></p>\n');
		expect(html("[a](#top)")).toBe('<p><a href="#top" data-internal>a</a></p>\n');
		expect(html("[a](mailto:a@b.example)")).toContain('target="_blank"');
		expect(html("[a](tel:+6421)")).toContain('href="tel:+6421"');
		expect(html("[a](//evil.example/p)")).toContain('target="_blank"');
	});

	// Chinese and Japanese put no space after a mark, so the mark itself ends a bare address.
	it.each([
		["请注册 https://app.example.com/signup。Example 是免费的", "https://app.example.com/signup", "。Example 是免费的"],
		["见 https://example.com/docs，然后", "https://example.com/docs", "，然后"],
		["（https://example.com/docs）吧", "https://example.com/docs", "）吧"],
		["见 https://example.com/docs（文档）", "https://example.com/docs", "（文档）"],
		["见 https://example.com。", "https://example.com", "。"],
		["“https://example.com/a?b=1#c”……", "https://example.com/a?b=1#c", "”……"],
		["見て https://example.com/docs.」と", "https://example.com/docs", ".」と"],
		["见 https://example.com/wiki/中文。然后", "https://example.com/wiki/中文", "。然后"],
	])("ends the bare address in %j before the full-width mark", (src, url, rest) => {
		const out = html(src);
		expect(out).toContain(`<a href="${url}" target="_blank" rel="noopener noreferrer nofollow">${url}</a>${rest}`);
		expect(out.match(/<a /g)).toHaveLength(1);
	});

	it.each([..."。，、；：！？）】」』》〉”’…—～"])("ends a bare address before %s", (mark) => {
		expect(html(`https://example.com/docs${mark}后`)).toContain(`>https://example.com/docs</a>${mark}后`);
	});

	it("links each of two bare addresses with only a full-width comma between them", () => {
		const out = html("https://example.com/a，https://example.com/b。");
		expect(out).toContain('href="https://example.com/a"');
		expect(out).toContain('href="https://example.com/b"');
	});

	it("reads a www address and an address in bold the same way", () => {
		expect(html("见 www.example.com/docs。然后")).toContain('<a href="http://www.example.com/docs"');
		expect(html("见 **https://example.com/docs**。然后")).toContain('<strong><a href="https://example.com/docs"');
	});

	it("keeps an address whole when its path has Chinese letters, or its writer marked where it ends", () => {
		expect(html("见 https://example.com/wiki/中文 然后")).toContain('<a href="https://example.com/wiki/中文"');
		expect(html("<https://example.com/a，b>。")).toContain('<a href="https://example.com/a，b"');
		expect(html("[文档](https://example.com/a，b)。")).toContain('<a href="https://example.com/a，b"');
		expect(html("See https://example.com/docs. Then")).toContain(">https://example.com/docs</a>. Then");
	});

	it("reads a long run of addresses in time that grows with its length only", () => {
		const n = 9000;
		const start = performance.now();
		const out = html("https://a.example/b，".repeat(n));
		expect(performance.now() - start).toBeLessThan(1500);
		expect(out.match(/<a /g)).toHaveLength(n);
	});

	it("lets a product's own address syntax win", () => {
		const own: MarkedExtension = { tokenizer: { url: () => undefined } };
		expect(html("https://example.com/docs。", { extensions: [own] })).toBe("<p>https://example.com/docs。</p>\n");
	});

	it("shows a refused link as its text", () => {
		expect(html("[click](javascript:alert(1))")).toBe("<p>click</p>\n");
	});

	it("asks the link option for each address that passed the scheme check", () => {
		const seen: string[] = [];
		const link = (url: string) => (seen.push(url), url.startsWith("https://ok.example") ? "external" : "text") as "external" | "text";
		const out = html("[a](https://ok.example/1) [b](https://other.example) [c](javascript:x)", { link });
		expect(seen).toEqual(["https://ok.example/1", "https://other.example"]);
		expect(out).toBe('<p><a href="https://ok.example/1" target="_blank" rel="noopener noreferrer nofollow">a</a> b c</p>\n');
	});

	it("shows the host after an outside link with showHost", () => {
		expect(html("[docs](https://docs.example/a)", { showHost: true })).toContain('</a> <span class="link-host">(docs.example)</span>');
		expect(html("[a](/p)", { showHost: true })).not.toContain("link-host");
	});

	// A protocol-relative link names a host too, and the browser opens it there.
	it.each([
		["//evil.example", "evil.example"],
		["\\\\\\\\evil.example", "evil.example"],
		["/\\\\evil.example/a", "evil.example"],
		["///evil.example", "evil.example"],
		["//evil.example\\\\@good.example", "evil.example"],
		["http:evil.example", "evil.example"],
	])("shows the host of %j with showHost", (href, host) => {
		const out = html(`[x](${href})`, { showHost: true });
		expect(out).toContain('target="_blank"');
		expect(out).toContain(`</a> <span class="link-host">(${host})</span>`);
	});

	it("names no host for a single-backslash path or a mailto link", () => {
		expect(html("[x](\\\\p)", { showHost: true })).not.toContain("link-host");
		expect(html("[x](mailto:a@b.example)", { showHost: true })).not.toContain("link-host");
	});

	// A link left out as text can say why.
	it("writes a text link's reason as an escaped title on a span", () => {
		const link = () => ({ kind: "text" as const, title: 'Link left out: "not" <allowed>' });
		expect(html("[a *b*](https://x.example)", { link })).toBe(
			'<p><span title="Link left out: &quot;not&quot; &lt;allowed&gt;">a <em>b</em></span></p>\n',
		);
		expect(html("[a](https://x.example)", { link: () => ({ kind: "text" as const }) })).toBe("<p>a</p>\n");
		expect(html("![cat](https://x.example/c.png)", { link: () => ({ kind: "text" as const, title: "no" }) })).toBe(
			'<p><span title="no">cat</span></p>\n',
		);
	});

	it("still answers a plain LinkKind", () => {
		expect(html("[a](https://x.example)", { link: () => "text" })).toBe("<p>a</p>\n");
	});

	it("handles images as a link, alt text or <img>", () => {
		const src = "![a cat](https://img.example/cat.png)";
		expect(html(src)).toBe('<p><a href="https://img.example/cat.png" target="_blank" rel="noopener noreferrer nofollow">a cat</a></p>\n');
		expect(html(src, { images: "omit" })).toBe("<p>a cat</p>\n");
		expect(html(src, { images: "allow" })).toBe('<p><img src="https://img.example/cat.png" alt="a cat" loading="lazy"></p>\n');
		expect(html("![x](javascript:alert(1))", { images: "allow" })).toBe("<p>x</p>\n");
	});

	// A product decides each image.
	it("asks the images function for each address that passed the check, and each image in the text", () => {
		const seen: [string, string][] = [];
		const images = (url: string, alt: string) => (seen.push([url, alt]), "text" as const);
		const src = `![a](https://x.example/a.png) ![b](/files/b.png) ![c](${PNG}) ![d](javascript:x) ![e](data:image/svg+xml;base64,PHN2Zz4=) ![f](data:text/html;base64,PGI+) ![g](data:image/png,raw)`;
		expect(html(src, { images })).toBe("<p>a b c d e f g</p>\n");
		expect(seen).toEqual([["https://x.example/a.png", "a"], ["/files/b.png", "b"], [PNG, "c"]]);
	});

	it("shows, links or names one image as the function answers", () => {
		const one = (images: (url: string, alt: string) => ImageDecision, src = "![a cat](https://x.example/c.png \"T\")") => html(src, { images });
		expect(one(() => "show")).toBe('<p><img src="https://x.example/c.png" alt="a cat" title="T" loading="lazy"></p>\n');
		expect(one(() => ({ kind: "show", src: "/api/files/1?a=1&b=2" }))).toContain('<img src="/api/files/1?a=1&amp;b=2" alt="a cat"');
		expect(one(() => "link")).toBe('<p><a href="https://x.example/c.png" title="T" target="_blank" rel="noopener noreferrer nofollow">a cat</a></p>\n');
		expect(one((_, alt) => ({ kind: "link", label: `Not shown: ${alt} <b>` }))).toContain(">Not shown: a cat &lt;b&gt;</a>");
		expect(one(() => "text")).toBe("<p>a cat</p>\n");
		expect(one(() => ({ kind: "text", label: "<i>" }))).toBe("<p>&lt;i&gt;</p>\n");
		expect(one(() => "link", "![](https://x.example/c.png)")).toContain(">https://x.example/c.png</a>");
	});

	it("checks the address the function answers with", () => {
		for (const src of ["javascript:alert(1)", "data:image/svg+xml;base64,PHN2Zz4=", "data:text/html,x", ""]) {
			expect(html("![a](https://x.example/a.png)", { images: () => ({ kind: "show", src }) }), src).toBe("<p>a</p>\n");
		}
		expect(html("![a](/a.png)", { images: () => ({ kind: "show", src: '/x" onerror="y' }) })).toBe('<p><img src="/x&quot;onerror=&quot;y" alt="a" loading="lazy"></p>\n');
	});

	it("never falls back to the text's address when the product's own is missing", () => {
		const files = new Map<string, string>();
		const images = (url: string): ImageDecision => ({ kind: "show", src: files.get(url) });
		expect(html("![a](https://x.example/a.png)", { images })).toBe("<p>a</p>\n");
		expect(html("![a](https://x.example/a.png)", { images: () => ({ kind: "show" }) })).toContain('<img src="https://x.example/a.png"');
	});

	it("shows an image in the text only when the function says so, and never links to it", () => {
		const src = `![dot](${PNG})`;
		for (const images of ["link", "omit", "allow"]) expect(html(src, { images })).toBe("<p>dot</p>\n");
		expect(html(src, { images: () => "show" })).toBe(`<p><img src="${PNG}" alt="dot" loading="lazy"></p>\n`);
		expect(html(src, { images: () => "link" })).toBe("<p>dot</p>\n");
		expect(html(`![](${PNG})`, { images: () => "link" })).toBe("<p></p>\n");
	});

	it("shows an image inside a link, but never links it there", () => {
		const src = "[![shot](/a.png)](https://page.example)";
		const open = '<a href="https://page.example" target="_blank" rel="noopener noreferrer nofollow">';
		expect(html(src, { images: () => "show" })).toBe(`<p>${open}<img src="/a.png" alt="shot" loading="lazy"></a></p>\n`);
		expect(html(src, { images: () => ({ kind: "link", label: "Not shown" }) })).toBe(`<p>${open}Not shown</a></p>\n`);
	});

	it("asks the link option about an image the function links", () => {
		expect(html("![a](https://x.example/a.png)", { images: () => "link", link: () => "text" })).toBe("<p>a</p>\n");
	});

	it.each([{}, { images: "omit" }, { images: "allow" }, { images: () => "link" }])("never nests links under emphasis either, with %j", (opts) => {
		const out = html("[**![shot](https://img.example/a.png)**](https://page.example) ![b](https://img.example/b.png)", opts);
		expect(out).toContain("<strong>shot</strong></a>");
	});

	it("breaks lines only with breaks", () => {
		expect(html("a\nb")).toBe("<p>a\nb</p>\n");
		expect(html("a\nb", { breaks: true })).toBe("<p>a<br>b</p>\n");
	});

	it("gives headings unique ids and an outline with headingIds", () => {
		const { html: out, headings } = renderMarkdown("# Intro\n## Intro\n## Tom & Jerry's\n# Intro", { headingIds: true });
		expect(headings).toEqual([
			{ depth: 1, text: "Intro", id: "intro" },
			{ depth: 2, text: "Intro", id: "intro-2" },
			{ depth: 2, text: "Tom & Jerry's", id: "tom-amp-jerry-39-s" },
			{ depth: 1, text: "Intro", id: "intro-3" },
		]);
		expect(out).toContain('<h1 id="intro">Intro</h1>');
		expect(renderMarkdown("# Intro").headings).toEqual([]);
		expect(html("# Intro")).toBe("<h1>Intro</h1>\n");
	});

	it("wraps a table in a scrolling div", () => {
		expect(html("| a |\n|---|\n| 1 |")).toMatch(/^<div class="md-table"><table>/);
	});

	it("lets an extension add syntax but never replace the kit's html, link or image rules", () => {
		const hostile: MarkedExtension = {
			renderer: {
				html: (t) => t.text,
				link: (t) => `<a href="${t.href}">${t.text}</a>`,
				image: (t) => `<img src="${t.href}" onerror="x">`,
			},
		};
		const sticker: MarkedExtension = {
			extensions: [
				{
					name: "sticker",
					level: "inline",
					start: (src) => src.indexOf(":sticker:"),
					tokenizer: (src) => (src.startsWith(":sticker:") ? { type: "sticker", raw: ":sticker:" } : undefined),
					renderer: () => '<span class="sticker"></span>',
				},
			],
		};
		const out = html("<b>x</b> [a](javascript:y) ![i](javascript:z) :sticker:", { extensions: [hostile, sticker] });
		expect(out).toBe('<p>&lt;b&gt;x&lt;/b&gt; a i <span class="sticker"></span></p>\n');
	});

	it("lets an extension render a fence (Mermaid, say)", () => {
		const mermaid: MarkedExtension = {
			renderer: {
				code(t) {
					return t.lang === "mermaid" ? `<div data-mermaid>${t.text.length}</div>` : false;
				},
			},
		};
		expect(html("```mermaid\ngraph\n```\n\n```js\nx\n```", { extensions: [mermaid] })).toBe(
			'<div data-mermaid>5</div><pre><code class="language-js">x\n</code></pre>\n',
		);
	});
});

describe("safeUrl and defaultLinkKind", () => {
	it("allows http, https, mailto, tel and paths, after stripping control characters and spaces", () => {
		expect(safeUrl("https://a.example")).toBe("https://a.example");
		expect(safeUrl("/p?q=1#h")).toBe("/p?q=1#h");
		expect(safeUrl("java\tscript:alert(1)")).toBeNull();
		expect(safeUrl(" javascript:x")).toBeNull();
		expect(safeUrl("DATA:text/html,x")).toBeNull();
		expect(safeUrl("")).toBeNull();
		expect(safeUrl(null)).toBeNull();
	});

	it("treats an address that names a host as external", () => {
		expect(defaultLinkKind("https://a.example")).toBe("external");
		expect(defaultLinkKind("//a.example")).toBe("external");
		expect(defaultLinkKind("/\\a.example")).toBe("external");
		expect(defaultLinkKind("\\\\a.example")).toBe("external");
		expect(defaultLinkKind("/jobs")).toBe("internal");
		expect(defaultLinkKind("#x")).toBe("internal");
		expect(defaultLinkKind("notes/a.md")).toBe("internal");
	});
});
