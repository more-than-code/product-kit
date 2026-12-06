// The CSRF header every console sends on writes to its same-origin API.
// Each product's API refuses a cookie-authenticated write without its header
// (X-Deploybot-Console, X-DD-CSRF, X-SKF-Console), which another site cannot
// set without a CORS preflight the API never allows. Only the header is
// shared: each product reads its own response shape.

type Fetch = typeof fetch;

/** Methods that never carry the header: reads, which the APIs do not check. */
const SAFE_METHODS = new Set(["GET", "HEAD"]);

/**
 * Returns `init` with `header: 1` added when the request is a write (any method but GET and HEAD).
 * Headers already in `init` are kept; the result's `headers` is a `Headers` object. A read gets
 * `init` back unchanged.
 */
export function withCsrf(header: string, init?: RequestInit, input?: RequestInfo | URL): RequestInit | undefined {
	const method = (init?.method ?? (input instanceof Request ? input.method : "GET")).toUpperCase();
	if (SAFE_METHODS.has(method)) return init;
	const headers = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
	headers.set(header, "1");
	return { ...init, headers };
}

/**
 * Wraps `fetchFn` (the global `fetch` by default, or a SvelteKit load's `fetch`) so every write
 * carries `header: 1`.
 */
export function csrfFetch(header: string, fetchFn: Fetch = fetch): Fetch {
	return (input, init) => fetchFn(input, withCsrf(header, init, input));
}
