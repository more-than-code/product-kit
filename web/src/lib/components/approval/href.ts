import { consentRedirect } from "../consent/redirect.js";

/**
 * A path on this site (one leading `/`), or `undefined`. Backslashes and control characters are
 * refused, because browsers read `/\host` and `/<tab>/host` as `//host`.
 */
export function sitePath(href: string | undefined): string | undefined {
	return typeof href === "string" && /^\/(?!\/)[^\\\u0000-\u001f\u007f-\u009f]*$/.test(href) ? href : undefined;
}

/**
 * The address a record's link may use: a path on this site or an absolute `https:` URL.
 * Anything else is `undefined`, and the title is shown as text.
 */
export function recordHref(href: string | undefined): string | undefined {
	if (!href) return undefined;
	if (sitePath(href)) return href;
	return /^https:\/\//i.test(href) ? (consentRedirect(href) ?? undefined) : undefined;
}
