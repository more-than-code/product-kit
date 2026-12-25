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

/** Which provider buttons show: on at the server, and the page can start them. */
export function offered({ methods, githubHref, ongithub, googleHref, ongoogle, apple }: ProviderLinks): { github: boolean; google: boolean; apple: boolean } {
	return { github: !!methods.github && !!(githubHref || ongithub), google: methods.google && !!(googleHref || ongoogle), apple: !!methods.apple && !!(apple?.href || apple?.onstart) };
}
