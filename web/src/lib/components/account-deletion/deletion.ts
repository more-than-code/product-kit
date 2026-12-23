import type { SwitchOrg } from "../org-switch/org-text.js";

/** The answer of `server/standing`'s `Service.Plan`: the organizations the person owns that the deletion touches. */
export type DeletionPlan = {
	/** Deleted with the account: nobody else is in them. */
	goes: SwitchOrg[];
	/** They have other people and no other owner, so the account cannot go yet. */
	need_owner: SwitchOrg[];
};

/** "31 December 2026 at 10:00", in the page's language and the person's time zone. */
export function dayAndTime(iso: string): string {
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return iso;
	return new Intl.DateTimeFormat(document.documentElement.lang || undefined, { dateStyle: "long", timeStyle: "short" }).format(date);
}
