import { kitText } from "../i18n/kit-text.svelte.js";
import { inOrder } from "../sign-in/providers.js";

/** An outside sign-in on the account: `server/account`'s `LinkedIdentity`. */
export type LinkedIdentity = {
	provider: string;
	/** The Google or Apple address, or the GitHub login; "" when the server does not know it. */
	label: string;
};

/** The ways to sign in to the account, as `server/account`'s `Methods` encodes them. */
export type AccountMethods = {
	password: boolean;
	identities: LinkedIdentity[];
	/** A second address that signs in with the password, beside the account's own. Not among the identities. */
	added_email?: string;
	/** The person signed in minutes ago, so a change needs no password. */
	fresh: boolean;
};

/** `server/account`'s `EmailProvider`: what `onremove` gets for the second address. */
export const EMAIL_PROVIDER = "email";

const NAMES: Record<string, string> = { google: "Google", github: "GitHub", apple: "Apple" };

export function providerName(provider: string): string {
	return NAMES[provider] ?? provider;
}

/** The providers on the account, each once and in the kit's order: an older account can have two identities of one. */
export function linkedProviders(methods: AccountMethods): string[] {
	return inOrder(methods.identities.map((identity) => identity.provider));
}

/** "Google, Password", for the second line of the Settings row that opens the page. */
export function signInMethodsText(methods: AccountMethods): string {
	const names = linkedProviders(methods).map(providerName);
	if (methods.password) names.push(kitText("signin_password"));
	return names.join(kitText("methods_comma"));
}
