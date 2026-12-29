// Layer 1 of the kit's Markdown view: marked, no DOM, so it
// runs on a server too. It is the security boundary: raw HTML never becomes markup, every link
// and image address passes one scheme check, and the kit writes every link, image and raw HTML
// tag itself. Layer 2 (`sanitizeMarkdown`) cleans the result again where there is a DOM.

import { Marked, Renderer, Tokenizer, type MarkedExtension, type Tokens } from "marked";

export type MarkdownHeading = { depth: number; text: string; id: string };

/** How a link is shown: a new tab, this tab (`data-internal`), or its text only. */
export type LinkKind = "external" | "internal" | "text";

/** What `link(url)` answers: a kind, or a link left out as text with the reason as its hover title. */
export type LinkDecision = LinkKind | { kind: "text"; title?: string };

/**
 * What `images(url, alt)` answers for one image: shown, a link to it, or text. `src` shows it from
 * another address; without a `src` key it is the image's own, and a `src` that is undefined or
 * refused leaves the alt text. `label` replaces the alt text.
 */
export type ImageDecision =
	| "show"
	| "link"
	| "text"
	| { kind: "show"; src?: string }
	| { kind: "link"; label?: string }
	| { kind: "text"; label?: string };

export type MarkdownOptions = {
	/** One newline is a line break. Default false. */
	breaks?: boolean;
	/** Raw HTML in the source: shown escaped (`text`, the default) or left out (`drop`). */
	rawHtml?: "text" | "drop";
	/**
	 * An image: a link to it (`link`, the default), its alt text (`omit`) or `<img loading="lazy">` (`allow`).
	 * A function decides each image instead. It is asked about every address that passed the scheme
	 * check, and about PNG, JPEG, WebP and GIF images written in the text (`data:image/…;base64,`),
	 * which are shown only when it answers `show`.
	 */
	images?: "link" | "omit" | "allow" | ((url: string, alt: string) => ImageDecision);
	/**
	 * Decides each link that passed the scheme check. Default: `defaultLinkKind`. Answer
	 * `{ kind: "text", title }` to leave the link out with a reason: its label in a `<span title>`.
	 */
	link?: (url: string) => LinkDecision;
	/** The host in brackets after an outside link's label. Default false. */
	showHost?: boolean;
	/** Ids on headings and the outline in `headings`. Default false. */
	headingIds?: boolean;
	/** Product syntax (marked extensions). The kit's html, link, image and heading renderers win. */
	extensions?: MarkedExtension[];
};

const ESC: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };

/** Escapes text for HTML content and quoted attributes. */
export function escapeHtml(text: string): string {
	return text.replace(/[&<>"']/g, (c) => ESC[c]!);
}

const ALLOWED_SCHEMES = new Set(["http", "https", "mailto", "tel"]);

/**
 * The address with control characters and spaces stripped, when it is `http`, `https`, `mailto`,
 * `tel` or has no scheme (a path, `#` or `?`); otherwise `null`.
 */
export function safeUrl(href: string | null | undefined): string | null {
	if (!href) return null;
	const cleaned = href.replace(/[\u0000- \u007f-\u009f]+/g, "");
	if (cleaned === "") return null;
	const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(cleaned);
	if (!scheme) return cleaned;
	return ALLOWED_SCHEMES.has(scheme[1]!.toLowerCase()) ? cleaned : null;
}

/** An image written in the text itself, which loads nothing. Never SVG, which can hold script. */
function inlineImage(href: string | null | undefined): string | null {
	const cleaned = (href ?? "").replace(/[\u0000- \u007f-\u009f]+/g, "");
	return /^data:image\/(?:png|jpeg|webp|gif);base64,[a-z0-9+/]+=*$/i.test(cleaned) ? cleaned : null;
}

/** An address with a scheme, or one that names a host (`//host`, `\host`), is external; a path, `#` or `?` is internal. */
export function defaultLinkKind(url: string): LinkKind {
	if (/^[a-z][a-z0-9+.-]*:/i.test(url) || /^[/\\]{2}/.test(url) || url.startsWith("\\")) return "external";
	return "internal";
}

/**
 * The host the browser would open. A protocol-relative address (`//host`, `\\host`, `/\host`)
 * is resolved against a placeholder https base, as the page's own scheme would be; a single `\`
 * or `/` is a path on this site and names no host.
 */
function linkHost(url: string): string {
	try {
		return /^[/\\]{2}/.test(url) ? new URL(url, "https://base.invalid").host : new URL(url).host;
	} catch {
		return "";
	}
}

function slugify(text: string): string {
	const slug = text
		.toLowerCase()
		.trim()
		.replace(/[^\p{L}\p{N}]+/gu, "-")
		.replace(/^-+|-+$/g, "");
	return slug || "section";
}

function decodeEntities(text: string): string {
	return text
		.replace(/&#39;/g, "'")
		.replace(/&quot;/g, '"')
		.replace(/&lt;/g, "<")
		.replace(/&gt;/g, ">")
		.replace(/&amp;/g, "&");
}

/**
 * What ends a bare address: a space or `<`, as in GFM, and the full-width and typographic marks that
 * Chinese and Japanese put no space after. Letters stay in: `/wiki/中文` is one
 * address, and so does `・`, which is common inside Japanese page names.
 */
const ENDS_ADDRESS = /[\s<‘’“”…—、。〈-】〔-〟！＂＇（），．：；？［］｛｝～｟-､]/;

type Parser = { parser: { parseInline: (tokens: Tokens.Generic[]) => string } };

/** Markdown (GFM) as inert HTML, and the outline when `headingIds` is set. */
export function renderMarkdown(source: string, options: MarkdownOptions = {}): { html: string; headings: MarkdownHeading[] } {
	const { breaks = false, rawHtml = "text", images = "link", link = defaultLinkKind, showHost = false, headingIds = false, extensions = [] } = options;
	const headings: MarkdownHeading[] = [];
	const used = new Map<string, number>();
	/** Inside a link's label, where an image is never a link of its own. */
	let inLink = false;

	function anchor(url: string, inner: string, title: string | null | undefined): string {
		const decision = link(url);
		const kind = typeof decision === "string" ? decision : decision.kind;
		if (kind === "text") {
			const reason = typeof decision === "string" ? undefined : decision.title;
			return reason ? `<span title="${escapeHtml(reason)}">${inner}</span>` : inner;
		}
		const t = title ? ` title="${escapeHtml(title)}"` : "";
		if (kind === "internal") return `<a href="${escapeHtml(url)}"${t} data-internal>${inner}</a>`;
		const host = showHost ? linkHost(url) : "";
		const note = host ? ` <span class="link-host">(${escapeHtml(host)})</span>` : "";
		return `<a href="${escapeHtml(url)}"${t} target="_blank" rel="noopener noreferrer nofollow">${inner}</a>${note}`;
	}

	function img(src: string, alt: string, title: string | null | undefined): string {
		const t = title ? ` title="${escapeHtml(title)}"` : "";
		return `<img src="${escapeHtml(src)}" alt="${escapeHtml(alt)}"${t} loading="lazy">`;
	}

	/** One image as the product's function decided it. */
	function decided(decide: (url: string, alt: string) => ImageDecision, token: Tokens.Image): string {
		const alt = token.text || "";
		const url = safeUrl(token.href);
		const asked = url ?? inlineImage(token.href);
		if (!asked) return escapeHtml(alt);
		const answer = decide(asked, alt);
		const decision = typeof answer === "string" ? ({ kind: answer } as Exclude<ImageDecision, string>) : answer;
		if (decision.kind === "show") {
			// The product's own address passes the same check as the text's. A missing one (`src: undefined`)
			// is refused too: the product meant its own, never the text's.
			const wanted = "src" in decision ? decision.src : asked;
			const src = safeUrl(wanted) ?? inlineImage(wanted);
			return src ? img(src, alt, token.title) : escapeHtml(alt);
		}
		if (decision.kind === "text") return escapeHtml(decision.label ?? alt);
		// An image written in the text has no address to open, so it is its label.
		const label = escapeHtml(decision.label || alt || url || "");
		return url && !inLink ? anchor(url, label, token.title) : label;
	}

	const marked = new Marked({ gfm: true, breaks });
	// Before the product's extensions, so a product's own address syntax is asked first.
	marked.use({
		tokenizer: {
			url(this: Tokenizer, src: string) {
				// marked asks at every step through the text: search only where an address starts, and cut
				// before reading, or a long text takes time that grows with the square of its length.
				const end = /^(?:(?:https?|ftp):\/\/|www\.)/i.test(src) ? src.search(ENDS_ADDRESS) : -1;
				return Tokenizer.prototype.url.call(this, end < 0 ? src : src.slice(0, end));
			},
		},
	});
	// Product extensions first; the kit's renderers are applied last, so marked calls them first
	// and they never fall back to a product's.
	for (const ext of extensions) marked.use(ext);
	marked.use({
		renderer: {
			html(token: Tokens.HTML | Tokens.Tag) {
				return rawHtml === "drop" ? "" : escapeHtml(token.text);
			},
			link(this: Parser, token: Tokens.Link) {
				inLink = true;
				const inner = this.parser.parseInline(token.tokens);
				inLink = false;
				const url = safeUrl(token.href);
				return url ? anchor(url, inner, token.title) : inner;
			},
			image(token: Tokens.Image) {
				if (typeof images === "function") return decided(images, token);
				// A linked image (`[![shot](img)](page)`) is the outer link's label only.
				if (inLink) return escapeHtml(token.text || token.href);
				const alt = token.text || "";
				const url = safeUrl(token.href);
				if (images === "omit" || !url) return escapeHtml(alt);
				if (images === "allow") return img(url, alt, token.title);
				return anchor(url, escapeHtml(alt || url), token.title);
			},
			heading(this: Parser, token: Tokens.Heading) {
				const inner = this.parser.parseInline(token.tokens);
				if (!headingIds) return `<h${token.depth}>${inner}</h${token.depth}>\n`;
				// Slugified from the escaped text, so saved anchors keep working.
				const plain = inner.replace(/<[^>]+>/g, "").trim();
				const base = slugify(plain);
				const n = used.get(base) ?? 0;
				used.set(base, n + 1);
				const id = n === 0 ? base : `${base}-${n + 1}`;
				headings.push({ depth: token.depth, text: decodeEntities(plain), id });
				return `<h${token.depth} id="${escapeHtml(id)}">${inner}</h${token.depth}>\n`;
			},
			// A task list's box is a mark, not a form field (layer 2 removes inputs).
			checkbox(token: Tokens.Checkbox) {
				return token.checked ? '<span data-task="done">☑</span> ' : '<span data-task="todo">☐</span> ';
			},
			table(this: Renderer, token: Tokens.Table) {
				return `<div class="md-table">${Renderer.prototype.table.call(this, token)}</div>\n`;
			},
		},
	});
	const html = marked.parse(source ?? "", { async: false }) as string;
	return { html, headings };
}
