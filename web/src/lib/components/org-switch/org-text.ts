import { kitText } from "../i18n/kit-text.svelte.js";
import type { Verified } from "../verified-badge/index.js";

/** An organization the person is in, as the product's list answers it (`server/org`). */
export type SwitchOrg = {
	id: string;
	/**
	 * Its name, or empty for one that has none yet. For the person's own account: the email address or
	 * the username they signed up with.
	 */
	name?: string | null;
	/** The person's own account: the organization made at their sign-up. */
	personal?: boolean;
	/** Set for a verified organization: its badge shows beside the switch while it is the current one. */
	verified?: Verified | null;
};

/** An organization's name alone: for the switch, where the person knows their own address or username. */
export function orgName(org: SwitchOrg): string {
	return org.name || kitText(org.personal ? "org_account" : "org_unnamed");
}

/** The same for a sentence, which also says that the account is the person's own: "Your account (ann)". */
export function orgText(org: SwitchOrg): string {
	return org.personal && org.name ? kitText("org_account_named", { name: org.name }) : orgName(org);
}
