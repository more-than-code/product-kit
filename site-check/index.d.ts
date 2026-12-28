/** A site's settings, the default export of its `site-check.config.mjs`. */
export interface Settings {
	/** Where the site is served, such as `https://example.com`: https, no path. */
	origin: string;
	/**
	 * `none` (the default): pages ship no JavaScript but `scripts`. `sveltekit`: the pages also start
	 * SvelteKit's own bundle from `/_app/`.
	 */
	javascript?: 'none' | 'sveltekit';
	/** Every other script the pages may carry. Each must be on its pages exactly once. */
	scripts?: Script[];
	/**
	 * The site's GoatCounter code, such as `example` for `example.goatcounter.com`. `site-check count` puts
	 * GoatCounter's script on every page and `404.html`, and the check wants it there. Not in `scripts` too.
	 */
	goatcounter?: string;
	/**
	 * Addresses the built files may name beside the site's own. A string allows that address and
	 * everything below it (`https://github.com/more-than-code`); a RegExp must match the whole address.
	 */
	urls?: (string | RegExp)[];
	/** `false` when the site has no `llms.txt`. */
	llms?: boolean;
	/**
	 * What the shared frame shows, for a site that uses the kit's `site` package (`SiteHeader`, `SiteFooter`,
	 * `SiteHead`, `WayBack`, `PitchVideo`). With it the check also reads the frame on every page.
	 */
	frame?: Frame;
	/**
	 * The address of the visitors' chat page that the kit's `SiteChat` opens, such as
	 * `https://ask.example.com/ask`: https, no query, on another origin than the site. It is the only thing
	 * from another site that a frame may load, in `SiteChat` alone, with that address or one below it.
	 */
	chat?: string;
}

export interface Frame {
	/** The product's name: the header's brand and `og:site_name`. */
	name: string;
	/** The header's page links, in order. */
	links: FrameLink[];
	/** The product's public repository in the header. Without it the header may have no GitHub link. */
	github?: string;
	/** Where Sign in leads. Without it the header may have no Sign in. */
	signIn?: string;
	/** The contact address in the footer. */
	email: string;
	/** This site's own public repository in the footer. Without it the footer may have no Site source link. */
	source?: string;
	/** Pages whose header differs, by their `<html lang>`, such as `'zh-CN'`. */
	languages?: Record<string, { home: string; links: FrameLink[] }>;
	/** The home page's sections in the order of the site's ranking table: each `<section>`'s `id`, or its `aria-labelledby`. */
	sections?: string[];
}

export interface FrameLink {
	href: string;
	label: string;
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

/**
 * Puts GoatCounter's page view script, for the code in `settings.goatcounter`, before `</head>` on every
 * page and `404.html`; `noindex` pages get none, and a page that has it stays as it is. Returns the files
 * that carry it.
 */
export function countSite(dir: string, settings: Settings): string[];
