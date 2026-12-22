import { kitText } from "../i18n/kit-text.svelte.js";

/** An organization the person is in, as the product's list answers it (`server/org`). */
export type SwitchOrg = {
	id: string;
	/** Its name, or empty for one that has none yet. */
	name?: string | null;
	/** The person's own account: the organization made at their sign-up. */
	personal?: boolean;
};

/** What the kit calls an organization: its name, or "Your account" for the person's own. */
export function orgText(org: SwitchOrg): string {
	if (!org.personal) return org.name || kitText("org_unnamed");
	return org.name ? kitText("org_account_named", { name: org.name }) : kitText("org_account");
}
