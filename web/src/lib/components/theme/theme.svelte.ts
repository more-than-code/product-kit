import { DARK_QUERY, applyTheme, parseTheme, type ThemeChoice } from "./theme.js";

export type Theme = {
	/** The saved choice; reactive. */
	readonly choice: ThemeChoice;
	/** Applies a choice at once and saves it. */
	set(choice: ThemeChoice): void;
};

function storage(): Storage | null {
	try {
		return typeof localStorage === "undefined" ? null : localStorage;
	} catch {
		return null; // Storage turned off: the choice lasts for this page only.
	}
}

/**
 * The console's theme. Call it once, in the root layout, with the product's `localStorage` key
 * (the same key as the `data-key` of the `theme-init.js` tag). It reads the saved choice, applies
 * it to `<html>`, follows the system while the choice is system, and saves each change. Outside the
 * browser it only holds the choice.
 */
export function createTheme({ key }: { key: string }): Theme {
	const store = storage();
	let choice = $state<ThemeChoice>(parseTheme(store?.getItem(key)));
	const media =
		typeof window !== "undefined" && typeof window.matchMedia === "function" ? window.matchMedia(DARK_QUERY) : null;

	function apply() {
		if (typeof document === "undefined") return;
		applyTheme(document.documentElement, choice, media?.matches ?? false);
	}

	apply();
	media?.addEventListener("change", () => {
		if (choice === "system") apply();
	});

	return {
		get choice() {
			return choice;
		},
		set(next: ThemeChoice) {
			choice = parseTheme(next);
			try {
				store?.setItem(key, choice);
			} catch {
				// Full or refused: the choice still applies to this page.
			}
			apply();
		},
	};
}
