import type { RowMenuItem } from "../row-menu/index.js";

/** One item of a user's ⋯ menu. */
export type UserAction = RowMenuItem;

/**
 * One account, as the product's list route answers it. A product extends it with the values of its own
 * columns. Leave a field out where the product does not know it: nothing then shows.
 */
export type ListedUser = {
	id: string | number;
	/** Their name, or the login a product knows them by. Without one the email is the name, then the id. */
	name?: string | null;
	email?: string | null;
	/** ISO date and time. */
	joinedAt: string;
	/** ISO date and time of their latest live session; null when they are signed out everywhere. */
	lastUsedAt?: string | null;
	/** The product's owner (`server/owner`). */
	owner?: boolean;
	/** The person looking at the page. */
	you?: boolean;
	/** False when they have not confirmed their email. */
	verified?: boolean;
	blocked?: boolean;
	/** ISO date and time at which their account goes. */
	deletionAt?: string | null;
};

export function userName(user: ListedUser): string {
	return user.name || user.email || String(user.id);
}

/** "24 Dec 2026", in the page's language and the viewer's time zone. */
export function day(iso: string): string {
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return iso;
	return new Intl.DateTimeFormat(document.documentElement.lang || undefined, { dateStyle: "medium" }).format(date);
}

/** Milliseconds, with someone signed out before the oldest date. */
export const moment = (iso: string | null | undefined): number => (iso && Date.parse(iso)) || 0;
