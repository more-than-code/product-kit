import type { ITheme } from "@xterm/xterm";

/** The tokens the terminal's colours are made of; `terminal.svelte` has an element in each. */
export const TOKENS = ["background", "foreground", "muted-foreground", "primary", "destructive", "success", "warning", "info"] as const;
export type Token = (typeof TOKENS)[number];

/** A computed colour, in the old notation or as `color(srgb 0.1 0.2 0.3)`, as `#rrggbb`, which xterm.js reads without a canvas. */
export function toHex(color: string): string | undefined {
	const [, space, list] = /^(rgba?\(|color\(srgb )\s*([^)]+)\)$/.exec(color.trim()) ?? [];
	const parts = list?.split(/[\s,/]+/).slice(0, 3).map(Number);
	if (!space || parts?.length !== 3 || parts.some(Number.isNaN)) return undefined;
	const scale = space.startsWith("rgb") ? 1 : 255;
	return `#${parts.map((part) => Math.round(Math.min(255, Math.max(0, part * scale))).toString(16).padStart(2, "0")).join("")}`;
}

/**
 * xterm.js's colours from the page's theme. `probe` holds one element per token (`data-token`) that has it
 * as its text colour. The browser does the mixing, so a token may be written in any form CSS has.
 */
export function terminalTheme(probe: HTMLElement): ITheme {
	const colorOf = (token: Token) => {
		const element = probe.querySelector(`[data-token="${token}"]`);
		return element ? getComputedStyle(element).color : "";
	};
	const mixer = probe.appendChild(document.createElement("span"));
	const mix = (a: string, share = 100, b = a) => {
		mixer.style.color = "";
		mixer.style.color = `color-mix(in srgb, ${a} ${share}%, ${b})`;
		return mixer.style.color ? toHex(getComputedStyle(mixer).color) : undefined;
	};

	const background = colorOf("background");
	const foreground = colorOf("foreground");
	const isDark = luminance(mix(background)) < luminance(mix(foreground));
	const [dark, light] = isDark ? [background, foreground] : [foreground, background];
	const bright = (color: string) => mix(color, 75, foreground);
	const [red, green, yellow, blue] = (["destructive", "success", "warning", "info"] as const).map(colorOf) as [string, string, string, string];
	const magenta = `color-mix(in srgb, ${red}, ${blue})`;
	const cyan = `color-mix(in srgb, ${green}, ${blue})`;

	const theme: ITheme = {
		background: mix(background),
		foreground: mix(foreground),
		cursor: mix(foreground),
		cursorAccent: mix(background),
		selectionBackground: mix(colorOf("primary"), 30, background),
		black: mix(dark, 85, light),
		red: mix(red),
		green: mix(green),
		yellow: mix(yellow),
		blue: mix(blue),
		magenta: mix(magenta),
		cyan: mix(cyan),
		white: mix(light, 85, dark),
		brightBlack: mix(colorOf("muted-foreground")),
		brightRed: bright(red),
		brightGreen: bright(green),
		brightYellow: bright(yellow),
		brightBlue: bright(blue),
		brightMagenta: bright(magenta),
		brightCyan: bright(cyan),
		brightWhite: mix(light),
	};
	mixer.remove();
	// A colour that could not be read keeps xterm.js's own.
	return Object.fromEntries(Object.entries(theme).filter(([, color]) => color));
}

function luminance(hex: string | undefined): number {
	if (!hex) return 0;
	const [r, g, b] = [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16)) as [number, number, number];
	return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
