import type { icons } from "./icons.js";

/** A link with its words. */
export interface SiteLink {
	href: string;
	label: string;
}

/** What a page link of the header leads to, which chooses its icon. */
export type SiteIcon = keyof typeof icons;

/** A page link of the header. */
export interface SiteHeaderLink extends SiteLink {
	icon?: SiteIcon;
}

/** A section of a docs page: the `id` it has on the page, and its words in the navigation. */
export interface DocsSection {
	id: string;
	label: string;
}

/** One language of the site. With `href` it is a link to this page in that language; without, a button. */
export interface SiteLanguage {
	/** The language's tag, such as `zh-CN`. */
	id: string;
	/** Its name in its own words, such as `简体中文`. */
	label: string;
	href?: string;
}

/** A sister product in the footer. */
export interface SisterProduct {
	name: string;
	href: string;
	/** What it does, in one short line. */
	line?: string;
}

/** What is the same in every page's head tags. */
export interface SiteIdentity {
	/** Where the site is served, such as `https://example.com`: no path. */
	origin: string;
	/** The product's name. */
	name: string;
	/** The link preview picture's path on the site: a 1200x630 PNG. */
	image: string;
	/** What the preview picture shows or says. */
	imageAlt: string;
}
