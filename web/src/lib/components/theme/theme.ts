/**
 * The three-state theme (system, light, dark) of every product console, as plain functions.
 * Lifted from Deploybot's console (`console/src/lib/theme.ts`, `static/theme-init.js`), with the
 * choice kept in `localStorage` under a key each product names. `theme-init.js` in this entry is
 * the same rule for the first paint and must stay in step with `parseTheme` and `applyTheme`.
 */

export const THEME_CHOICES = ["system", "light", "dark"] as const;
export type ThemeChoice = (typeof THEME_CHOICES)[number];

/** The media query "system" follows. */
export const DARK_QUERY = "(prefers-color-scheme: dark)";

/** A saved value, trimmed and in any case; anything else, or nothing, is system. */
export function parseTheme(value: string | null | undefined): ThemeChoice {
	const choice = (value ?? "").trim().toLowerCase();
	return choice === "light" || choice === "dark" ? choice : "system";
}

/** Whether a choice shows dark, given whether the system prefers dark. */
export function resolveDark(choice: ThemeChoice, systemDark: boolean): boolean {
	return choice === "dark" || (choice === "system" && systemDark);
}

/** Sets `class="dark"` and `color-scheme` on the root element (`<html>`). */
export function applyTheme(root: HTMLElement, choice: ThemeChoice, systemDark: boolean): void {
	const dark = resolveDark(choice, systemDark);
	root.classList.toggle("dark", dark);
	root.style.colorScheme = dark ? "dark" : "light";
}
