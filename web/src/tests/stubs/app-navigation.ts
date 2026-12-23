// Vitest stand-in for SvelteKit's $app/navigation: records goto calls and moves the stub page.
import { onMount } from "svelte";
import { page } from "./app-state.svelte.js";

export const calls: Array<{ href: string; opts: unknown }> = [];
export const replaced: Array<{ href: string; state: unknown }> = [];

export async function goto(href: string, opts?: unknown): Promise<void> {
	calls.push({ href, opts });
}

/** Shallow routing, as SvelteKit does it: the address changes, `page.url` does not. The entry keeps `page.url` for Back. */
export function replaceState(href: string, state: Record<string, unknown>): void {
	replaced.push({ href, state });
	history.replaceState({ pageUrl: page.url.href }, "", href);
	page.state = state;
}

type Navigation = { type: string; from: { url: URL | null } | null; to: { url: URL } };
const listeners = new Set<(navigation: Navigation) => void>();
export function afterNavigate(run: (navigation: Navigation) => void): void {
	onMount(() => {
		listeners.add(run);
		return () => listeners.delete(run);
	});
}

/** The first page of a single-page app: SvelteKit gives a `from` without a url. */
export function enter(): void {
	for (const run of [...listeners]) run({ type: "enter", from: { url: null }, to: { url: page.url } });
}

/** The router's own copy of the url: what a component does to `page.url` does not reach it. */
let routerUrl: URL | null = null;
/** A page load: the address, `page.url` and the router's copy agree. */
export function load(href: string): void {
	history.replaceState(null, "", href);
	page.url = new URL(location.href);
	page.state = {};
	routerUrl = new URL(location.href);
}

/** Opens a page by a link or `goto`. */
export function visit(href: string): void {
	const from = { url: routerUrl };
	history.pushState(null, "", href);
	page.url = new URL(location.href);
	routerUrl = new URL(location.href);
	for (const run of [...listeners]) run({ type: "link", from, to: { url: page.url } });
}

/** Goes Back to an entry: SvelteKit takes the url that `replaceState` kept, restores the scroll, then tells `afterNavigate`. */
export function back(entry: { address: string; pageUrl?: string }, restoreScroll: () => void): void {
	const from = { url: routerUrl };
	history.replaceState(null, "", entry.address);
	page.url = new URL(entry.pageUrl ?? entry.address, location.href);
	routerUrl = new URL(page.url);
	restoreScroll();
	for (const run of [...listeners]) run({ type: "popstate", from, to: { url: page.url } });
}

/** Lands a recorded or external navigation on the stub page. */
export function land(href: string): void {
	page.url = new URL(href, page.url);
}
