/** A kit token (`server/token`): a prefix and 43 URL-safe characters. A `#main` a skip link sets is not one. */
const TOKEN = /^[A-Za-z0-9_-]{32,}$/;

/**
 * The one-time token a mailed link carries in its fragment (`/verify#<token>`), or null. It leaves the
 * address bar at once, so it is not in the history, a copied address or a screenshot.
 */
export function takeLinkToken(): string | null {
	const token = location.hash.slice(1);
	if (!TOKEN.test(token)) return null;
	// The history entry keeps its state, which SvelteKit's router needs. Its own `replaceState` can't
	// run while the first page starts.
	history.replaceState(history.state, "", location.pathname + location.search);
	return token;
}
