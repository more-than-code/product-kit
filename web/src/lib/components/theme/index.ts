import Root from "./theme-switch.svelte";

export { Root, Root as ThemeSwitch };
export { createTheme, type Theme } from "./theme.svelte.js";
export { DARK_QUERY, THEME_CHOICES, applyTheme, parseTheme, resolveDark, type ThemeChoice } from "./theme.js";
