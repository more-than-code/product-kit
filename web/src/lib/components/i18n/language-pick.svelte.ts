import type { LanguageChoice } from "./i18n.svelte.js";

/** One language control's state: the language being loaded shows as chosen, and goes back if it fails. */
export function createLanguagePick(i18n: () => LanguageChoice) {
	let pending = $state<string | null>(null);
	let failed = $state(false);
	return {
		get value(): string {
			return pending ?? i18n().locale;
		},
		get busy(): boolean {
			return pending !== null;
		},
		/** The last choice could not be loaded. */
		get failed(): boolean {
			return failed;
		},
		async choose(id: string): Promise<void> {
			pending = id;
			failed = false;
			try {
				await i18n().setLocale(id);
			} catch {
				if (pending === id) failed = true;
			}
			if (pending === id) pending = null;
		},
	};
}
