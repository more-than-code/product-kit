// Layer 2 of the kit's Markdown view: DOMPurify over layer 1's output, where there is a DOM.
// Defence in depth; layer 1 (`renderMarkdown`) is the boundary.

import DOMPurify from "dompurify";

export type SanitizeOptions = {
	/** Extra tags and attributes a product's extension writes (Tutored's speak button). */
	allow?: { tags?: string[]; attrs?: string[] };
};

type Purifier = ReturnType<typeof DOMPurify>;

let purifier: Purifier | null | undefined;

/** The kit's own DOMPurify instance, so its hook never touches a product's. Null without a DOM. */
function instance(): Purifier | null {
	if (purifier !== undefined) return purifier;
	if (typeof window === "undefined") return (purifier = null);
	const p = DOMPurify(window);
	if (!p.isSupported) return (purifier = null);
	p.addHook("afterSanitizeAttributes", (node) => {
		if (node.tagName === "A" && node.getAttribute("target") === "_blank") node.setAttribute("rel", "noopener noreferrer nofollow");
	});
	// DOMPurify drops an id that is a property of `document` or a form ("images", "title"). A
	// heading's id is the kit's own slug (letters, digits and hyphens), so it is kept, or the
	// outline in `headings` would point at nothing. Not SANITIZE_NAMED_PROPS: it renames every id.
	p.addHook("uponSanitizeAttribute", (node, data) => {
		if (data.attrName === "id" && /^H[1-6]$/.test(node.tagName) && /^[\p{L}\p{N}-]+$/u.test(data.attrValue)) data.forceKeepAttr = true;
	});
	return (purifier = p);
}

const FORBID_TAGS = ["style", "form", "input", "textarea", "select", "option", "button"];

/**
 * DOMPurify with the html profile: no `style`, forms or form fields, no `style` attribute, and
 * a new-tab link always keeps `rel="noopener noreferrer nofollow"`. Without a DOM it returns its
 * input, which layer 1 already made inert.
 */
export function sanitizeMarkdown(html: string, options: SanitizeOptions = {}): string {
	const p = instance();
	if (!p) return html;
	const tags = options.allow?.tags ?? [];
	return p.sanitize(html, {
		USE_PROFILES: { html: true },
		FORBID_TAGS: FORBID_TAGS.filter((t) => !tags.includes(t)),
		FORBID_ATTR: ["style"],
		ADD_TAGS: tags,
		ADD_ATTR: ["target", ...(options.allow?.attrs ?? [])],
	}) as string;
}
