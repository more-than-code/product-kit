/** One language's page, for `LanguageLinks`. */
export interface LanguageLink {
	/** The language tag, for the link's `lang` and `hreflang`: `"zh-CN"`. */
	id: string;
	/** The language in its own name: `"简体中文"`. */
	label: string;
	/** This page in that language, or the nearest page the language has. */
	href: string;
}
