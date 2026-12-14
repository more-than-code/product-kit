// Layer 1 of the kit's Markdown view (DD's two layers, Product Kit qceh): marked, no DOM, so it
// runs on a server too. It is the security boundary: raw HTML never becomes markup, every link
// and image address passes one scheme check, and the kit writes every link, image and raw HTML
// tag itself. Layer 2 (`sanitizeMarkdown`) cleans the result again where there is a DOM.

import { Marked, Renderer, type MarkedExtension, type Tokens } from "marked";

export type MarkdownHeading = { depth: number; text: string; id: string };

/** How a link is shown: a new tab, this tab (`data-internal`), or its text only. */
export type LinkKind = "external" | "internal" | "text";

/** What `link(url)` answers: a kind, or a link left out as text with the reason as its hover title. */
export type LinkDecision = LinkKind | { kind: "text"; title?: string };

export type MarkdownOptions = {
	/** One newline is a line break. Default false. */
	breaks?: boolean;
	/** Raw HTML in the source: shown escaped (`text`, the default) or left out (`drop`). */
	rawHtml?: "text" | "drop";
	/** An image: a link to it (`link`, the default), its alt text (`omit`) or `<img loading="lazy">` (`allow`). */
	images?: "link" | "omit" | "allow";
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

/** A linked image (`[![shot](img)](page)`) is the outer link's label only, never a nested link. */
function imagesAsText(tokens: Tokens.Generic[]): Tokens.Generic[] {
	return tokens.map((t) => (t.type === "image" ? { type: "text", raw: t.raw, text: t.text || t.href, escaped: false } : t));
}

type Parser = { parser: { parseInline: (tokens: Tokens.Generic[]) => string } };

/** Markdown (GFM) as inert HTML, and the outline when `headingIds` is set. */
export function renderMarkdown(source: string, options: MarkdownOptions = {}): { html: string; headings: MarkdownHeading[] } {
	const { breaks = false, rawHtml = "text", images = "link", link = defaultLinkKind, showHost = false, headingIds = false, extensions = [] } = options;
	const headings: MarkdownHeading[] = [];
	const used = new Map<string, number>();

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

	const marked = new Marked({ gfm: true, breaks });
	// Product extensions first; the kit's renderers are applied last, so marked calls them first
	// and they never fall back to a product's.
	for (const ext of extensions) marked.use(ext);
	marked.use({
		renderer: {
			html(token: Tokens.HTML | Tokens.Tag) {
				return rawHtml === "drop" ? "" : escapeHtml(token.text);
			},
			link(this: Parser, token: Tokens.Link) {
				const inner = this.parser.parseInline(imagesAsText(token.tokens));
				const url = safeUrl(token.href);
				return url ? anchor(url, inner, token.title) : inner;
			},
			image(token: Tokens.Image) {
				const alt = token.text || "";
				const url = safeUrl(token.href);
				if (images === "omit" || !url) return escapeHtml(alt);
				if (images === "allow") {
					const t = token.title ? ` title="${escapeHtml(token.title)}"` : "";
					return `<img src="${escapeHtml(url)}" alt="${escapeHtml(alt)}"${t} loading="lazy">`;
				}
				return anchor(url, escapeHtml(alt || url), token.title);
			},
			heading(this: Parser, token: Tokens.Heading) {
				const inner = this.parser.parseInline(token.tokens);
				if (!headingIds) return `<h${token.depth}>${inner}</h${token.depth}>\n`;
				// Slugified from the escaped text, as Briefed's ids are, so saved anchors keep working.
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
