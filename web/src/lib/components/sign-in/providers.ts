/** The sign-in methods the server has on. */
export type SignInMethods = { email: boolean; google: boolean; github?: boolean };

/** Where each provider's button goes: a route that sends the browser on (a full page load), or the call that starts it. */
export type ProviderLinks = {
	methods: SignInMethods;
	githubHref?: string;
	ongithub?: () => Promise<unknown> | void;
	googleHref?: string;
	ongoogle?: () => Promise<unknown> | void;
};

/** Which provider buttons show: on at the server, and the page can start them. */
export function offered({ methods, githubHref, ongithub, googleHref, ongoogle }: ProviderLinks): { github: boolean; google: boolean } {
	return { github: !!methods.github && !!(githubHref || ongithub), google: methods.google && !!(googleHref || ongoogle) };
}
