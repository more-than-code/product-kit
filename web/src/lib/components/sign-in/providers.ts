/** The sign-in methods the server has on. */
export type SignInMethods = { email: boolean; google: boolean; github?: boolean; apple?: boolean };

/**
 * Apple's logo for a button with text, as two addresses: the black and the white file of its "Sign in with Apple Logo" download
 * (https://developer.apple.com/design/resources/). Apple allows no other artwork, and it is not the kit's to pass on.
 */
export type AppleLogo = { black: string; white: string };

/** Apple's button: its logo, and the route that sends the browser to Apple (a full page load) or the call that starts it. */
export type AppleSignIn = { logo: AppleLogo; href?: string; onstart?: () => Promise<unknown> | void };

/** Where each provider's button goes: a route that sends the browser on (a full page load), or the call that starts it. */
export type ProviderLinks = {
	methods: SignInMethods;
	githubHref?: string;
	ongithub?: () => Promise<unknown> | void;
	googleHref?: string;
	ongoogle?: () => Promise<unknown> | void;
	apple?: AppleSignIn;
};

const NAMES: Record<string, string> = { google: "Google", github: "GitHub", apple: "Apple" };

/** A provider's own name, the same in every language; "" for one the kit does not know. */
export function knownProvider(provider: string | null | undefined): string {
	return provider && Object.hasOwn(NAMES, provider) ? NAMES[provider] : "";
}

/** What a sign-in refused with `sign_in_first` says beside "sign in the way you did before". */
export type SignInFirst = {
	/** The way in that was refused: `google`, `github` or `apple`. Any other value, from an address bar say, is not shown. */
	provider?: string | null;
	/** The product opens its Sign-in methods page after this sign-in, so the sentence promises it. */
	opensMethods?: boolean;
};

/** The one order of the outside sign-ins, in every product; email comes after them. `ProviderButtons` draws its buttons in it. */
const ORDER = ["google", "apple", "github"];

/** `providers` in the kit's order, each once. One the kit does not know comes after the others. */
export function inOrder(providers: readonly string[]): string[] {
	const place = (provider: string) => (ORDER.includes(provider) ? ORDER.indexOf(provider) : ORDER.length);
	return [...new Set(providers)].sort((a, b) => place(a) - place(b));
}

/** Which provider buttons show: on at the server, and the page can start them. */
export function offered({ methods, githubHref, ongithub, googleHref, ongoogle, apple }: ProviderLinks): { github: boolean; google: boolean; apple: boolean } {
	return { github: !!methods.github && !!(githubHref || ongithub), google: methods.google && !!(googleHref || ongoogle), apple: !!methods.apple && !!(apple?.href || apple?.onstart) };
}
