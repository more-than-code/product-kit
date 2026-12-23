// Vitest stand-in for SvelteKit's $app/navigation: records goto calls and moves the stub page.
import { page } from "./app-state.svelte.js";

export const calls: Array<{ href: string; opts: unknown }> = [];
export const replaced: Array<{ href: string; state: unknown }> = [];

export async function goto(href: string, opts?: unknown): Promise<void> {
	calls.push({ href, opts });
}

/** Shallow routing: the address changes in place, and is recorded. */
export function replaceState(href: string, state: unknown): void {
	replaced.push({ href, state });
	page.url = new URL(href, page.url);
}

/** Lands a recorded or external navigation on the stub page. */
export function land(href: string): void {
	page.url = new URL(href, page.url);
}
