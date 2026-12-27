import type { Component } from "svelte";

/** A row of the account menu: a link with an icon, and an optional note at its end (a version). */
export type AccountLink = { href: string; label: string; icon: Component; meta?: string };

/** Stands for the app's own origin; `.invalid` never exists. */
const OWN = "https://own.invalid";

/**
 * The avatar URL to show, or null, which shows the initial. It takes an https address, and a path on
 * the app's own origin (`/api/users/7/picture?v=2`) for a picture the product keeps itself. A path
 * that a browser reads as another host (`//host`, `/\host`) is refused.
 */
export function avatarSrc(url: string | null | undefined): string | null {
	if (!url) return null;
	try {
		const own = url.startsWith("/");
		const { protocol, origin } = own ? new URL(url, OWN) : new URL(url);
		return (own ? origin === OWN : protocol === "https:") ? url : null;
	} catch {
		return null;
	}
}

/** The first letter of the name, upper-cased, for the avatar's fallback. An emoji stays whole. */
export function avatarInitial(name: string | null | undefined): string {
	const [first] = (name ?? "").trim();
	return first ? first.toLocaleUpperCase() : "?";
}
