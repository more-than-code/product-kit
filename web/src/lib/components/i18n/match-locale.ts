/** The language and script a tag means: `zh-TW` and `zh-HK` are Traditional Chinese, `zh` and `zh-SG` Simplified. */
function reading(tag: string): string | null {
	try {
		const { language, script } = new Intl.Locale(tag).maximize();
		return `${language}-${script}`;
	} catch {
		return null; // Not a language tag.
	}
}

/** The one of `ids` that reads as `tag` does (`en-US` finds `en`, `zh-HK` finds `zh-TW`), or undefined. */
export function matchLocale<Id extends string>(tag: string | null | undefined, ids: readonly Id[]): Id | undefined {
	if (!tag) return undefined;
	const exact = ids.find((id) => id.toLowerCase() === tag.toLowerCase());
	if (exact) return exact;
	const wanted = reading(tag);
	return wanted === null ? undefined : ids.find((id) => reading(id) === wanted);
}
