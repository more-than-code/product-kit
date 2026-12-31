// What xterm.js needs of a browser that jsdom lacks: a screen's media query, an observer, and a font to measure.
import { vi } from "vitest";

export function browserParts() {
	vi.stubGlobal("matchMedia", (media: string) => ({ media, matches: false, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {} }));
	vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
	vi.stubGlobal("IntersectionObserver", class { observe() {} unobserve() {} disconnect() {} });
	vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
}
