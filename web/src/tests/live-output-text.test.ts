// What a server printed is shown as plain text only, with nothing that steers the page or hides.
import { describe, expect, it } from "vitest";
import { plainCommand, plainOutput } from "../lib/components/live-output/index.js";
import { shownOutput } from "../lib/components/live-output/output-text.js";

const ESC = "\u001B";

describe("plainOutput", () => {
	it.each([
		["a colour", `${ESC}[1;31mred${ESC}[0m`, "red"],
		["a colour with colons", `${ESC}[38:2::1:2:3mx`, "x"],
		["a cursor move", `a${ESC}[2K${ESC}[1Gb`, "ab"],
		["a window title", `${ESC}]0;title\u0007text`, "text"],
		["a link", `${ESC}]8;;https://example.com${ESC}\\here${ESC}]8;;${ESC}\\`, "here"],
		["a device string", `${ESC}Pq#0${ESC}\\after`, "after"],
		["a two-byte code", `${ESC}(Bplain${ESC}7`, "plain"],
		["one-byte introducers", "\u009B31mred \u009D0;title\u009Cx", "red x"],
		["a code cut at the end", `text${ESC}[3`, "text"],
		["a lone escape at the end", `text${ESC}`, "text"],
		["a code inside a code", `${ESC}${ESC}[0m[31mx`, "[31mx"],
		["a title left open, which ends with its line", `${ESC}]0;open\nstill here`, "\nstill here"],
		["bells, backspaces and nulls", "a\u0007b\u0008c\u0000d", "abcd"],
		["tabs and new lines", "a\tb\nc", "a\tb\nc"],
		["Windows line ends", "a\r\nb\r\n", "a\nb\n"],
		["a progress bar", "10%\r50%\r100%\ndone", "100%\ndone"],
		["a progress bar that goes on", "10%\r50%\r", "50%"],
		["text that turns the reading order", "a\u202Eb", "a⟨U+202E⟩b"],
		["an invisible space", "a\u200Bb", "a⟨U+200B⟩b"],
		["a line separator", "a\u2028b", "a⟨U+2028⟩b"],
		["an invisible tag character", "a\u{E0041}b", "a⟨U+E0041⟩b"],
		["emoji and joined scripts", "👩\u200D💻 ❤\uFE0F می\u200Cخواهم", "👩\u200D💻 ❤\uFE0F می\u200Cخواهم"],
	])("%s", (_, text, shown) => {
		expect(plainOutput(text)).toBe(shown);
	});

	it.each([
		["31;1mred", "red"],
		["[0mplain", "plain"],
		["[12:30:01] started", "[12:30:01] started"],
		["5 more items", "5 more items"],
	])("drops the rest of a code only where the text was cut: %s", (text, shown) => {
		expect(plainOutput(text, { cut: true })).toBe(shown);
		expect(plainOutput(text)).toBe(text);
	});

	it("takes a long hostile text in a moment", () => {
		const start = performance.now();
		for (const part of [`${ESC}]`, `${ESC}[`, `${ESC}[;`, "\r", `${ESC}P1`, "[1;", ";", "1", "\n", "\u009D", "\u009B1"]) {
			const text = `${part.repeat(100_000)}é`;
			shownOutput(text);
			shownOutput({ head: text, tail: text });
		}
		expect(performance.now() - start).toBeLessThan(2_000);
	});
});

describe("plainCommand", () => {
	it("removes nothing and shows what could not be seen", () => {
		expect(plainCommand(`rm a${ESC}[2K\r\u202Els\u200D`)).toBe("rm a⟨U+001B⟩[2K⟨U+000D⟩⟨U+202E⟩ls⟨U+200D⟩");
		expect(plainCommand("a\u00A0b\u3164c\u2800d")).toBe("a⟨U+00A0⟩b⟨U+3164⟩c⟨U+2800⟩d");
	});

	it("leaves an ordinary command as it is, also over several lines", () => {
		const command = "cat <<'EOF' > café.txt\n\tпривет 你好\nEOF";
		expect(plainCommand(command)).toBe(command);
	});
});
