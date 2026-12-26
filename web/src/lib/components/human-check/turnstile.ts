/** What the kit uses of Cloudflare's script (developers.cloudflare.com/turnstile). */
export type Turnstile = {
	render: (box: HTMLElement, options: Record<string, unknown>) => string | undefined;
	remove: (id: string) => void;
};

const SCRIPT = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
/** A blocked request can hang for minutes before the browser gives up. */
const TIMEOUT = 20_000;

let loading: Promise<Turnstile> | undefined;

/** Loads Cloudflare's script, once for the page. After a failure the next call tries again. */
export function loadTurnstile(): Promise<Turnstile> {
	loading ??= new Promise<Turnstile>((resolve, reject) => {
		const script = document.createElement("script");
		const fail = () => {
			clearTimeout(timer);
			loading = undefined;
			script.remove();
			reject(new Error("Turnstile did not load"));
		};
		const timer = setTimeout(fail, TIMEOUT);
		script.src = SCRIPT;
		script.async = true;
		script.onload = () => {
			const api = (window as { turnstile?: Turnstile }).turnstile;
			if (!api) return fail();
			clearTimeout(timer);
			resolve(api);
		};
		script.onerror = fail;
		document.head.append(script);
	});
	return loading;
}

/** The page's language as Turnstile names it: it knows Chinese by country, and shows English for a name it does not know. */
export function turnstileLanguage(lang: string): string {
	if (/^zh-(hant|tw|hk|mo)/i.test(lang)) return "zh-TW";
	if (/^zh/i.test(lang)) return "zh-CN";
	return lang || "auto";
}
