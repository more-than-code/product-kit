import { kitText } from "../i18n/kit-text.svelte.js";

/** How an organization proved that its name is its own (`server/handle`, `Kind`), as the badge says it. */
export type Verified =
	/** It owns the GitHub organization or account with this name. */
	| { kind: "github"; name: string }
	/** The product's own staff checked it. `by` is the product's name. */
	| { kind: "operator"; by: string };

export function verifiedText(verified: Verified): string {
	if (verified.kind === "github") return kitText("verified_github", { account: `github.com/${verified.name}` });
	return kitText("verified_by", { name: verified.by });
}
