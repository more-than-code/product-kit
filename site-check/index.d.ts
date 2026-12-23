/** A site's settings, the default export of its `site-check.config.mjs`. */
export interface Settings {
	/** Where the site is served, such as `https://deploybot.dev`: https, no path. */
	origin: string;
	/**
	 * `none` (the default): pages ship no JavaScript but `scripts`. `sveltekit`: the pages also start
	 * SvelteKit's own bundle from `/_app/`.
	 */
	javascript?: 'none' | 'sveltekit';
	/** Every other script the pages may carry. Each must be on its pages exactly once. */
	scripts?: Script[];
	/**
	 * Addresses the built files may name beside the site's own. A string allows that address and
	 * everything below it (`https://github.com/more-than-code`); a RegExp must match the whole address.
	 */
	urls?: (string | RegExp)[];
	/** `false` when the site has no `llms.txt`. */
	llms?: boolean;
}

export type Script = {
	/** The files that carry it, such as `['skills.html']`. Default: every page and `404.html`. */
	pages?: string[];
} & (
	| {
			/** The whole tag as built: `<script async src="…" integrity="…"></script>`. */
			tag: string;
	  }
	| {
			/** An inline script's hash, `sha256-…`, over the text between its tags, as in a CSP. */
			inline: string;
	  }
);

export interface Result {
	/** One line per problem; empty when the site passed. */
	problems: string[];
	/** The pages meant for visitors and search: every HTML file but `404.html` and `noindex` ones. */
	pages: string[];
}

/** Checks the built site in `dir`. Throws when the settings are wrong or `dir` holds no built site. */
export function checkSite(dir: string, settings: Settings): Result;

/**
 * Deletes what SvelteKit builds for the browser and a site with no JavaScript never loads: `.js` files
 * that `scripts` does not name, `__data.json`, `version.json` and folders left empty. Returns the
 * deleted files. Throws when `settings.javascript` is `sveltekit`.
 */
export function pruneSite(dir: string, settings: Settings): string[];
