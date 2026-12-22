import { kitText } from "../i18n/kit-text.svelte.js";

/**
 * One row of the kit's notifications bell. The product builds it from its own notification: the
 * kit knows nothing of kinds, storage or how a row is marked read.
 */
export type BellRow = {
	/** Stable and unique in the list. */
	key: string;
	title: string;
	detail?: string;
	href: string;
	unread: boolean;
	/** Needs a person: its dot and icon are red, and it turns the bell's dot red while unread. */
	urgent?: boolean;
	/** Already worded by the product ("5 minutes ago", "open 25 min", "24 Nov"). */
	time?: string;
	/** The time's hover text. */
	timeTitle?: string;
	/** The machine time for `<time datetime>`. */
	at?: string;
};

/** The bell trigger's default accessible name: "Notifications, 3 unread, 1 need action". */
export function bellLabel(unread: number, urgent = 0): string {
	if (unread <= 0) return kitText("notifications");
	return urgent > 0 ? kitText("notifications_urgent", { unread, urgent }) : kitText("notifications_unread", { unread });
}
