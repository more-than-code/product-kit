import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { createRawSnippet, type Component, type ComponentProps } from "svelte";
import { render } from "svelte/server";
import { afterAll, describe, expect, test } from "vitest";
// @ts-expect-error Plain JavaScript; its types stand beside it.
import { checkSite } from "../../../site-check/index.mjs";
import type { Settings } from "../../../site-check/index.js";
import { DocsNav, PitchVideo, SiteChat, SiteFooter, SiteHead, SiteHeader, WayBack, type SiteHeaderLink } from "../lib/index.js";
import { siteChatScript } from "../lib/chat.js";
import { docsNavScript } from "../lib/docs-nav.js";
import { icons } from "../lib/icons.js";
import { PLAYER_STYLE_HASH, playerPage, videoCountScript } from "../lib/player.js";

const logo = createRawSnippet(() => ({ render: () => '<img src="/mark.svg" alt="">' }));
const html = <C extends Component<any>>(component: C, props: ComponentProps<C>) => render(component as Component<any>, { props }).body;
/** The markup as a reader meets it: Svelte's own comments and scoping classes left out. */
const plain = (body: string) => body.replace(/<!--.*?-->/g, "").replace(/ ?svelte-\w+/g, "").replace(/ class=""/g, "");
const hrefs = (body: string) => [...body.matchAll(/href="([^"]*)"/g)].map((match) => match[1]);

const links: SiteHeaderLink[] = [
	{ href: "/#how-it-works", label: "How it works", icon: "steps" },
	{ href: "/docs", label: "Docs", icon: "docs" },
];
const languages = [
	{ id: "en", label: "English", href: "/" },
	{ id: "zh-CN", label: "简体中文", href: "/zh-cn" },
];

describe("SiteHeader", () => {
	test("has the brand, the links, GitHub, the languages, Sign in, then the same in Menu", () => {
		const body = html(SiteHeader, { name: "Example", logo, links, github: { href: "https://github.com/acme/app", label: "Example on GitHub" }, signIn: { href: "https://app.example.com/signin" }, languages, language: "en" });
		const page = ["/#how-it-works", "/docs", "https://github.com/acme/app", "/", "/zh-cn"];
		expect(hrefs(body)).toEqual(["/", ...page, "https://app.example.com/signin", ...page]);
		expect(plain(body)).toContain('<a class="brand" href="/" aria-label="Example"');
		expect(body.match(/aria-current="page"/g)).toHaveLength(2);
	});

	test("a page link has the same icon in the row and in Menu; Sign in, Menu and a link without one have none", () => {
		const body = plain(html(SiteHeader, { name: "Example", logo, links: [{ href: "/docs", label: "Docs", icon: "docs" }, { href: "/new", label: "New" }], signIn: { href: "/in" } }));
		const icon = `<svg class="icon"[^>]*aria-hidden="true"[^>]*><path d="${icons.docs}"></path></svg>`;
		for (const mark of ["link", "menu-link"]) {
			expect(body).toMatch(new RegExp(`data-site-${mark}="Docs"[^>]*>${icon}Docs</a>`));
			expect(body).toMatch(new RegExp(`data-site-${mark}="New"[^>]*>New</a>`));
		}
		expect(body.match(/<svg/g)).toHaveLength(2);
	});

	test("the languages start with the same globe in the row and in Menu", () => {
		const body = plain(html(SiteHeader, { name: "Example", logo, links: [], languages, language: "en" }));
		const [row, menu] = [...body.matchAll(/<svg.*?<\/svg>/gs)].map((match) => match[0]);
		expect(menu).toBe(row);
		expect(body).toMatch(/<div class="menu-languages">\s*<svg/);
	});

	test("leaves out what a site does not have", () => {
		const body = html(SiteHeader, { name: "Example", logo, links, languages: languages.slice(0, 1), language: "en" });
		expect(hrefs(body)).toEqual(["/", "/#how-it-works", "/docs", "/#how-it-works", "/docs"]);
		expect(body.match(/<details/g)).toHaveLength(1);
	});

	test("speaks the page's language, and offers buttons where languages have no address", () => {
		const body = plain(html(SiteHeader, { name: "Example", logo, links, signIn: { href: "/in", label: "登录" }, languages: [{ id: "en", label: "English" }, { id: "zh-CN", label: "简体中文" }], language: "zh-CN", labels: { main: "主导航", menu: "菜单", language: "语言" } }));
		for (const words of ['aria-label="主导航"', ">菜单<", ">语言<", ">登录<"]) expect(body).toContain(words);
		expect(body.match(/<button type="button" lang="zh-CN" aria-current="true"/g)).toHaveLength(2);
	});

	test("writes a name beside the picture, and a shorter one for narrow phones", () => {
		const body = plain(html(SiteHeader, { name: "Example Cloud", text: "Example Cloud", shortText: "Example", logo, links }));
		expect(body).toContain('<span class="text long">Example Cloud</span>');
		expect(body).toContain('<span class="text short">Example</span>');
	});
});

describe("SiteFooter", () => {
	test("keeps one order, whatever order it is asked in", () => {
		const body = html(SiteFooter, { email: "hi@example.com", source: "https://github.com/acme/site", terms: "/terms", privacy: "/privacy", extra: [{ href: "/docs/security", label: "Security" }], updated: "2026-12-27" });
		expect(hrefs(body)).toEqual(["/docs", "/docs/security", "/llms.txt", "/privacy", "/terms", "https://github.com/acme/site", "mailto:hi@example.com"]);
		expect(plain(body)).toMatch(/Updated\s<time datetime="2026-12-27" data-site-updated="">27 Dec 2026<\/time>/);
	});

	test("writes the date in the page's language, on the same day everywhere", () => {
		expect(html(SiteFooter, { email: "hi@example.com", updated: "2026-01-01T23:59:59+13:00", locale: "zh-CN", labels: { updated: "更新于" } })).toMatch(/更新于.*datetime="2026-01-01".*2026年1月1日/s);
	});

	test("shows the sister products and a line of the site's own only when given", () => {
		const base = { email: "hi@example.com", updated: "2026-12-27" };
		expect(html(SiteFooter, base)).not.toContain("<h2");
		const body = html(SiteFooter, { ...base, docs: null, llms: null, family: [{ name: "Sister", href: "https://sister.example/", line: "Does the rest." }], children: createRawSnippet(() => ({ render: () => "<p>Apache-2.0</p>" })) });
		expect(hrefs(body)).toEqual(["mailto:hi@example.com", "https://sister.example/"]);
		expect(body).toMatch(/Apache-2\.0.*More from the family.*Sister.*Does the rest\./s);
	});
});

describe("DocsNav", () => {
	const children = createRawSnippet(() => ({ render: () => '<section id="start"></section>' }));
	const sections = [
		{ id: "start", label: "Get started" },
		{ id: "safety", label: "Safety" },
	];
	const pages = [
		{ href: "/docs", label: "Overview" },
		{ href: "/docs/security", label: "Security" },
	];

	test("lists the page's sections for a phone, then for a computer, before the page itself", () => {
		const body = plain(html(DocsNav, { sections, children }));
		expect(hrefs(body)).toEqual(["#on-this-page", "#on-this-page-closed", "#start", "#safety", "#start", "#safety"]);
		expect(body).toContain('<nav aria-label="On this page" data-site-docs-nav');
		expect(body.indexOf("</nav>")).toBeLessThan(body.indexOf('<section id="start">'));
	});

	test("opens and closes without JavaScript: each link leads to a mark that comes before the list and is never shown", () => {
		const body = plain(html(DocsNav, { sections, children }));
		for (const [id, expanded] of [["on-this-page", "false"], ["on-this-page-closed", "true"]]) {
			expect(body).toMatch(new RegExp(`<a class="toggle \\w+" href="#${id}" aria-expanded="${expanded}">`));
			const mark = body.match(new RegExp(`<span id="${id}" hidden(="")?>`));
			expect(mark?.index).toBeLessThan(body.indexOf('class="toggle'));
		}
	});

	test("opens the list on the mark that the opening link leads to", () => {
		const css = readFileSync(new URL("../lib/DocsNav.svelte", import.meta.url), "utf8").split("<style>")[1];
		expect([...css.matchAll(/(\S+):target ~ (\S+)/g)].map((rule) => rule.slice(1))).toEqual([
			["#on-this-page", ".open"],
			["#on-this-page", ".close"],
			["#on-this-page", ".drop"],
		]);
	});

	test("with several docs pages, has this page's sections under it, and on a phone the others after them", () => {
		const body = plain(html(DocsNav, { sections, pages, path: "/docs/security", children }));
		expect(hrefs(body).slice(2)).toEqual(["#start", "#safety", "/docs", "/docs", "/docs/security", "#start", "#safety"]);
		expect(body).toContain('<a href="/docs/security" aria-current="page">Security</a>');
		expect(body.match(/aria-current/g)).toHaveLength(1);
		expect(body).toMatch(/<nav aria-label="Docs".*>More docs</s);
	});

	test("fails the build when the page is not among the pages", () => {
		expect(() => html(DocsNav, { sections, pages, path: "/docs/", children })).toThrow(/no page in "pages" has the "path" \/docs\//);
	});

	test("speaks the page's language", () => {
		const body = plain(html(DocsNav, { sections, pages, path: "/docs", labels: { page: "本页内容", docs: "文档", more: "更多文档" }, children }));
		expect(body).toContain('aria-label="文档"');
		for (const words of ["本页内容", ">文档<", ">更多文档<"]) expect(body).toContain(words);
		expect(body).not.toMatch(/On this page|More docs/);
	});
});

test("PitchVideo loads the film's page only when opened, and lets it play", () => {
	const body = html(PitchVideo, { player: "/video/player", cover: "/cover.webp", title: "Example", length: "1:00", words: ["Hello."] });
	const frame = body.match(/<iframe[^>]*>/)?.[0];
	expect(frame).toContain('src="/video/player"');
	expect(frame).toContain('loading="lazy"');
	expect(frame).toMatch(/allow="[^"]*autoplay/);
	expect(body.indexOf("<iframe")).toBeLessThan(body.indexOf("</details>"));
});

describe("SiteChat", () => {
	const chat = { page: "https://ask.example.com/ask?lang=en&theme=dark", title: "Ask about Example" };

	test("has the button, the plain link and the panel with the frame, and no script of its own", () => {
		const body = plain(html(SiteChat, chat));
		const address = "https://ask.example.com/ask?lang=en&amp;theme=dark";
		expect(body).toMatch(/<button type="button" class="open" popovertarget="kit-site-chat">.*Ask a question.*<\/button>/s);
		expect(body).toContain(`href="${address}" target="_blank" rel="noopener"`);
		expect(body).toMatch(/id="kit-site-chat" popover="auto" role="dialog" aria-labelledby="kit-site-chat-title"/);
		expect(body).toMatch(/popovertarget="kit-site-chat" popovertargetaction="hide" aria-label="Close"/);
		// Without the script it could do nothing, so it is not shown.
		expect(body).toMatch(/<button type="button" class="size" aria-pressed="false" aria-label="Enlarge" hidden="">/);
		expect(body).toContain(' allow="" ');
		expect(html(SiteChat, { ...chat, microphone: true })).toContain(' allow="microphone" ');
		const frame = body.match(/<iframe[^>]*>/)?.[0];
		for (const part of [`src="${address}"`, 'title="Ask about Example"', 'loading="lazy"', 'allow=""', 'referrerpolicy="strict-origin"']) expect(frame).toContain(part);
		expect(frame).not.toContain("allow-top-navigation");
		expect(body).not.toMatch(/<script|\sstyle=|\son\w+=/);
	});

	test("speaks the page's language, and names the script when the site serves one", () => {
		const body = plain(html(SiteChat, { ...chat, title: "关于 Example", labels: { open: "提问", close: "关闭", wait: "正在打开…" }, script: "/site-chat.js" }));
		for (const words of [">提问<", 'aria-label="关闭"', ">正在打开…<", ">关于 Example<"]) expect(body).toContain(words);
		expect(body).toContain('<script src="/site-chat.js" defer=""></script>');
	});
});

test("SiteHead links the page in every language", () => {
	const { head } = render(SiteHead, { props: { site: { origin: "https://example.com", name: "Example", image: "/og.png", imageAlt: "The logo" }, title: "Hi", description: "Hello", path: "/", alternates: [{ lang: "en", path: "/" }, { lang: "zh-CN", path: "/zh-cn" }] } });
	expect(head).toContain('<link rel="alternate" hreflang="en" href="https://example.com/"');
	expect(head).toContain('<link rel="alternate" hreflang="zh-CN" href="https://example.com/zh-cn"');
});

describe("playerPage", () => {
	test("escapes what it is given", async () => {
		const response = playerPage({ film: "/a.mp4", cover: '/a".webp', title: "<b>A & B</b>", tracks: [{ src: "/a.vtt", lang: "ja", label: "字幕", kind: "subtitles", default: true }] });
		expect(response.headers.get("content-type")).toBe("text/html");
		const page = await response.text();
		expect(page).toContain("<title>&lt;b&gt;A &amp; B&lt;/b&gt;</title>");
		expect(page).toContain('poster="/a&quot;.webp"');
		expect(page).toContain('<track kind="subtitles" src="/a.vtt" srclang="ja" label="字幕" default>');
	});

	test("has a script only when the site names one", async () => {
		const film = { film: "/a.mp4", cover: "/a.webp", title: "Example" };
		expect(await playerPage(film).text()).not.toContain("<script");
		expect(await playerPage({ ...film, script: "/video-count.js" }).text()).toContain('<script src="/video-count.js" defer=""></script>');
	});
});

// The components write the marks that site-check reads: a site made of them must pass, under the strictest headers.
describe("with site-check", () => {
	const origin = "https://example.com";
	const site = { origin, name: "Example", image: "/og.png", imageAlt: "The logo" };
	const github = "https://github.com/acme/app";
	const source = "https://github.com/acme/site";
	const signIn = "https://app.example.com/signin";
	const settings: Settings = {
		origin,
		urls: [signIn, github, source],
		scripts: [{ tag: '<script src="/docs-nav.js" defer=""></script>', pages: ["docs.html", "docs/security.html"] }, { tag: '<script src="/site-chat.js" defer=""></script>', pages: ["index.html"] }, { tag: '<script src="/video-count.js" defer=""></script>', pages: ["video/player.html"] }],
		chat: "https://ask.example.com/ask",
		frame: { name: "Example", links, github, signIn, email: "hi@example.com", source, sections: ["how-it-works"], languages: { "zh-CN": { home: "/zh-cn", links: [{ href: "/docs", label: "文档" }] } } },
	};
	const alternates = [
		{ lang: "en", path: "/" },
		{ lang: "zh-CN", path: "/zh-cn" },
	];

	function page(path: string, title: string, main: string, lang = "en") {
		const head = render(SiteHead, { props: { site, title, description: `About ${title}`, path, alternates: alternates.some((alternate) => alternate.path === path) ? alternates : [] } }).head;
		const own = lang === "en" ? { links } : { home: "/zh-cn", links: settings.frame!.languages!["zh-CN"].links };
		const header = html(SiteHeader, { name: "Example", logo, github: { href: github, label: "Example on GitHub" }, signIn: { href: signIn }, languages, language: lang, ...own });
		return `<!doctype html><html lang="${lang}"><head>${head}</head><body>${header}<main>${main}</main>${html(SiteFooter, { source, email: "hi@example.com", updated: "2026-12-27" })}</body></html>`;
	}

	const dir = mkdtempSync(join(tmpdir(), "kit-site-"));
	afterAll(() => rmSync(dir, { recursive: true }));

	test("a site made of the components passes", async () => {
		const png = Buffer.alloc(32);
		png.writeUInt32BE(0x89504e47, 0);
		png.writeUInt32BE(1200, 16);
		png.writeUInt32BE(630, 20);
		const video = html(PitchVideo, { player: "/video/player", cover: "/cover.webp", title: "Example in a minute", length: "1:00", words: ["Hello."], note: "Made up." });
		const chat = html(SiteChat, { page: "https://ask.example.com/ask?lang=en", title: "Ask about Example", script: "/site-chat.js" });
		const docs = (path: string, title: string) =>
			html(DocsNav, { sections: [{ id: "start", label: "Start" }], pages: [{ href: "/docs", label: "Overview" }, { href: "/docs/security", label: "Security" }], path, script: "/docs-nav.js", children: createRawSnippet(() => ({ render: () => `<div><h1>${title}</h1><h2 id="start">Start</h2></div>` })) });
		const files = {
			"index.html": page("/", "Example", `<h1>Hi</h1>${video}<section id="how-it-works"></section>`).replace("</body>", `${chat}</body>`),
			"docs.html": page("/docs", "Docs", docs("/docs", "Docs")),
			"docs/security.html": page("/docs/security", "Security", docs("/docs/security", "Security")),
			"news/launch.html": page("/news/launch", "Launch", `${html(WayBack, { href: "/", label: "Example" })}<h1>Launch</h1>`),
			"zh-cn.html": page("/zh-cn", "例子", "<h1>你好</h1>", "zh-CN"),
			"404.html": "<!doctype html><title>Not found</title>",
			"video/player.html": await playerPage({ film: "/film.mp4", cover: "/cover.webp", title: "Example in a minute", script: "/video-count.js", tracks: [{ src: "/film.vtt", lang: "en", label: "English" }] }).text(),
			"docs-nav.js": await docsNavScript().text(),
			"site-chat.js": await siteChatScript().text(),
			"video-count.js": await videoCountScript().text(),
			"film.mp4": "x",
			"film.vtt": "WEBVTT\n",
			"cover.webp": "x",
			"mark.svg": "<svg></svg>",
			"og.png": png,
			"llms.txt": "# Example\n",
			"robots.txt": `User-agent: *\nAllow: /\n\nSitemap: ${origin}/sitemap.xml\n`,
			"sitemap.xml": `<urlset>${["/", "/docs", "/docs/security", "/news/launch", "/zh-cn"].map((path) => `<url><loc>${origin}${path}</loc></url>`).join("")}</urlset>`,
			_headers: `/*
  X-Frame-Options: DENY
  Content-Security-Policy: default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'; frame-src 'self' https://ask.example.com/ask; frame-ancestors 'none'

/video/player
  ! X-Frame-Options
  ! Content-Security-Policy
  X-Frame-Options: SAMEORIGIN
  Content-Security-Policy: default-src 'none'; img-src 'self'; media-src 'self'; script-src 'self'; style-src '${PLAYER_STYLE_HASH}'; frame-ancestors 'self'
`,
		};
		for (const [file, content] of Object.entries(files)) {
			mkdirSync(dirname(join(dir, file)), { recursive: true });
			writeFileSync(join(dir, file), content);
		}
		expect(checkSite(dir, settings).problems).toEqual([]);
		// The check finds the video by its mark: without the player's own headers it must complain.
		writeFileSync(join(dir, "_headers"), files._headers.split("\n\n")[0]);
		expect(checkSite(dir, settings).problems.join("\n")).toContain("/video/player needs X-Frame-Options: SAMEORIGIN");
		// And the chat: its frame needs its address in the policy.
		writeFileSync(join(dir, "_headers"), files._headers.replace(" https://ask.example.com/ask", ""));
		expect(checkSite(dir, settings).problems).toEqual([expect.stringContaining("needs frame-src https://ask.example.com/ask")]);
		// Strict headers hold only while no component writes an inline style.
		expect(files["index.html"] + files["docs.html"]).not.toMatch(/\sstyle=/);
	});
});
