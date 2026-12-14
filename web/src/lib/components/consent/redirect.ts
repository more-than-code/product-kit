// The one check before a consent page sends the browser on to an app (kit `server/oauth/redirect`
// registers the same addresses). A last check, not the rule: the server still decides the address.

const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;
const MAX_LENGTH = 8192;
const LOOPBACK = new Set(["localhost", "127.0.0.1", "[::1]"]);

/**
 * The redirect a consent API returned, as the original string, when it is an absolute `https:` URL,
 * or `http:` on `localhost`, `127.0.0.1` or `[::1]`, with no user or password, no control
 * characters, no surrounding spaces and at most 8192 characters. Anything else is `null`. No DOM:
 * server actions can call it.
 */
export function consentRedirect(value: unknown): string | null {
	if (typeof value !== "string" || value.length === 0 || value.length > MAX_LENGTH) return null;
	if (CONTROL.test(value) || value !== value.trim()) return null;
	let url: URL;
	try {
		url = new URL(value);
	} catch {
		return null;
	}
	if (url.username || url.password || url.hostname === "") return null;
	if (url.protocol === "https:") return value;
	if (url.protocol === "http:" && LOOPBACK.has(url.hostname)) return value;
	return null;
}
