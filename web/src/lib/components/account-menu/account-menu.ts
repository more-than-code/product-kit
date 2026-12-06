import type { Component } from "svelte";

/** A row of the account menu: a link with an icon, and an optional note at its end (a version). */
export type AccountLink = { href: string; label: string; icon: Component; meta?: string };

/** The avatar URL to show, or null: only https URLs are used; anything else shows the initial. From Deploybot. */
export function avatarSrc(url: string | null | undefined): string | null {
	if (!url) return null;
	try {
		return new URL(url).protocol === "https:" ? url : null;
	} catch {
		return null;
	}
}

/** The first letter of the name, upper-cased, for the avatar's fallback. From Deploybot. */
export function avatarInitial(name: string | null | undefined): string {
	const first = (name ?? "").trim().charAt(0);
	return first ? first.toLocaleUpperCase() : "?";
}
