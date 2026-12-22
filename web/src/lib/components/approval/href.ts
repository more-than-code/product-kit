import { consentRedirect } from "../consent/redirect.js";

/**
 * The address a record's link may use: a path on this site (one leading `/`) or an absolute
 * `https:` URL. Anything else is `undefined`, and the title is shown as text. Backslashes and
 * control characters are refused in a path, because browsers read `/\host` and `/<tab>/host`
 * as `//host`.
 */
export function recordHref(href: string | undefined): string | undefined {
	if (!href) return undefined;
	if (/^\/(?!\/)[^\\\u0000-\u001f\u007f-\u009f]*$/.test(href)) return href;
	return /^https:\/\//i.test(href) ? (consentRedirect(href) ?? undefined) : undefined;
}
