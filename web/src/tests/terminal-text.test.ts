// What a paste keeps, what a key sends with Ctrl, and a theme's colour as xterm.js reads it.
import { describe, expect, it } from "vitest";
import { arrowKey, cleanPaste, hasLineBreak, isHiddenPaste, isInsertedPaste, pasteSequence, withCtrl } from "../lib/components/terminal/typed-text.js";
import { toHex } from "../lib/components/terminal/theme-colors.js";

const all = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => String.fromCharCode(from + i)).join("");

describe("pasted text", () => {
	it("keeps tabs and line breaks of every control character", () => {
		expect(cleanPaste(all(0x00, 0x1f))).toBe("\t\n\n");
		expect(cleanPaste(all(0x7f, 0x9f))).toBe("");
		expect(cleanPaste("a\r\nb\rc\nd")).toBe("a\nb\nc\nd");
		expect(cleanPaste("grüße 你好 👩‍💻 שלום")).toBe("grüße 你好 👩‍💻 שלום");
	});

	it("drops what turns the direction of text, so it reads as it runs", () => {
		expect(cleanPaste("ls \u202Etxt\u202C \u2066x\u2069")).toBe("ls txt x");
	});

	it("can't end the paste marks or press a key", () => {
		expect(pasteSequence("a\x1b[201~\x03b\x9b201~\n", true)).toBe("\x1b[200~a[201~b201~\r\x1b[201~");
		expect(pasteSequence("one\r\ntwo", false)).toBe("one\rtwo");
	});

	it("knows a line break, and text that no key typed", () => {
		expect(["a\nb", "a\n", "a\rb"].every(hasLineBreak)).toBe(true);
		expect(hasLineBreak("a\tb")).toBe(false);
		expect(["ab\rcd", "a\x03", "\r\n", "a\x9bb", "\x1b[201~rm x\r", "\x1brm x", "\x1b[A\r", "\x1b[Ma\rb", "\x1b\r\r", "\x1b]10;a\rb\x1b\\"].every(isHiddenPaste)).toBe(true);
		expect(["\r", "\x03", "\x1b[A", "\x1bb", "\x1b\r", "\x1b😀", "\x1b[1;5C", "\x1bOP", "\x1b\x1b[A", "\x1bOA\x1bOA\x1bOA", "\x1b[3~", "\x1b[<64;26;20M", "hello", "你好"].some(isHiddenPaste)).toBe(false);
		expect(["\x1b[A\x1bOM", "\x1b\r", "\x1b[201~", "\x1b", "\x03", "a\tb", "\r\n", "\x9b"].every(isInsertedPaste)).toBe(true);
		expect(["\r", "\n", "a", "hello", "你好"].some(isInsertedPaste)).toBe(false);
	});
});

describe("keys", () => {
	it("sends what Ctrl makes of a key, and any other key as it is", () => {
		expect(["c", "C", "[", "\\", "]", "^", "_", "@", " ", "?"].map(withCtrl)).toEqual(["\x03", "\x03", "\x1b", "\x1c", "\x1d", "\x1e", "\x1f", "\x00", "\x00", "\x7f"]);
		expect(["\x1b[A", "\x1bOD"].map(withCtrl)).toEqual(["\x1b[1;5A", "\x1b[1;5D"]);
		expect(["5", "\r", "你", "ab", "\x1b[I", "\x1b[3;4R"].map(withCtrl)).toEqual(["5", "\r", "你", "ab", "\x1b[I", "\x1b[3;4R"]);
	});

	it("sends an arrow in the form the program asked for", () => {
		expect([arrowKey("up", false), arrowKey("left", true)]).toEqual(["\x1b[A", "\x1bOD"]);
	});
});

describe("colours", () => {
	it("reads what a browser gives, and nothing else", () => {
		expect(toHex("rgb(1, 20, 255)")).toBe("#0114ff");
		expect(toHex("rgba(1, 20, 255, 0.5)")).toBe("#0114ff");
		expect(toHex("color(srgb 0 0.5 1)")).toBe("#0080ff");
		expect(toHex("color(srgb -0.1 0.5 1.2 / 1)")).toBe("#0080ff");
		for (const other of ["", "red", "oklch(0.5 0.1 200)", "color(display-p3 1 0 0)", "rgb(none 0 0)"]) expect(toHex(other)).toBeUndefined();
	});
});
