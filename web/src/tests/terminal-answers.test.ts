// Everything a program can ask the terminal, with the exact answer. An answer goes to the shell as if
// typed, so a new version of xterm.js that answers one more thing has to fail here.
import { readFileSync } from "node:fs";
import { Terminal } from "@xterm/xterm";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { guardAnswers, SAFE_OPTIONS } from "../lib/components/terminal/answers.js";
import { isHiddenPaste } from "../lib/components/terminal/typed-text.js";
import { browserParts } from "./terminal-dom.js";

let term: Terminal;
let old: boolean;
let sent: string[];
/** Answers that would be taken for a paste, and so cleaned or asked about. */
let mistaken: string[];

beforeEach(() => {
	browserParts();
	old = false;
	sent = [];
	mistaken = [];
	term = new Terminal({ ...SAFE_OPTIONS, cols: 80, rows: 24, theme: { foreground: "#112233", background: "#fedcba", cursor: "#445566" } });
	const answers = guardAnswers(term, () => old);
	term.onData((data) => {
		if (!answers.dropped(data)) sent.push(data);
		if (isHiddenPaste(data)) mistaken.push(data);
	});
	term.onBinary((data) => sent.push(data));
	term.open(document.body.appendChild(document.createElement("div")));
});
afterEach(() => {
	expect(mistaken).toEqual([]);
	term.dispose();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
	document.body.innerHTML = "";
});

const write = (data: string) => new Promise<void>((done) => term.write(data, done));
/** What the terminal answers to `data`. */
async function answerTo(data: string): Promise<string> {
	sent = [];
	await write(data);
	return sent.join("");
}
/** Every sequence of the list that gets an answer, with it. One write for each would take minutes, so each marks its place. */
async function answered(sequences: string[]): Promise<Record<string, string>> {
	const found: Record<string, string> = {};
	const home = "\x1b[?6l\x1b[r\x1b[H";
	for (let at = 0; at < sequences.length; at += 500) {
		await Promise.all(
			sequences.slice(at, at + 500).map((sequence) => {
				let before = 0;
				term.write(home, () => (before = sent.length));
				return new Promise<void>((done) =>
					// CAN ends a sequence that was left open.
					term.write(`${sequence}\x18`, () => {
						if (sent.length > before) found[sequence] = sent.slice(before).join("");
						done();
					}),
				);
			}),
		);
	}
	return found;
}
const range = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => from + i);
const chars = (from: number, to: number) => range(from, to).map((code) => String.fromCharCode(code));

const E = "\x1b";
const COLORS = { text: `${E}]10;rgb:1111/2222/3333${E}\\`, background: `${E}]11;rgb:fefe/dcdc/baba${E}\\` };

describe("the version", () => {
	it("is the one that these answers were read from, and no other fits", () => {
		const read = (path: string) => JSON.parse(readFileSync(path, "utf8"));
		const kit = read("package.json");
		expect(read("node_modules/@xterm/xterm/package.json").version).toBe("6.0.0");
		expect(kit.peerDependencies["@xterm/xterm"]).toBe("6.0.0");
		expect(kit.devDependencies["@xterm/xterm"]).toBe("6.0.0");
	});
});

describe("what a program is told", () => {
	it("answers these control sequences and no other", async () => {
		const sequences: string[] = [];
		for (const prefix of ["", "<", "=", ">", "?"])
			for (const between of ["", ...chars(0x20, 0x2f)])
				for (const final of chars(0x40, 0x7e))
					for (const params of ["", "0", "1", "2", "5", "6", "18", "1;2", "99999"]) sequences.push(`${E}[${prefix}${params}${between}${final}`);
		expect(await answered(sequences)).toEqual({
			// What it is.
			[`${E}[c`]: `${E}[?1;2c`,
			[`${E}[0c`]: `${E}[?1;2c`,
			[`${E}[>c`]: `${E}[>0;276;0c`,
			[`${E}[>0c`]: `${E}[>0;276;0c`,
			// That it works, and where the cursor is.
			[`${E}[5n`]: `${E}[0n`,
			[`${E}[6n`]: `${E}[1;1R`,
			[`${E}[?6n`]: `${E}[?1;1R`,
			// Its size.
			[`${E}[18t`]: `${E}[8;24;80t`,
			// Its modes, of those in the numbers above.
			[`${E}[2$p`]: `${E}[2;4$y`,
			[`${E}[?1$p`]: `${E}[?1;2$y`,
			[`${E}[?1;2$p`]: `${E}[?1;2$y`,
			[`${E}[?6$p`]: `${E}[?6;2$y`,
		});
	}, 60_000);

	it("answers these numbers in the sequences that take one", async () => {
		const numbers = [...range(0, 3000), 65535, 2147483647];
		const asked = await answered(["c", ">c", "n", "?n", "t", ">t", ">q", "$p", "?$p"].flatMap((kind) => {
			const [, prefix, rest] = /^([>?]?)(.*)$/.exec(kind)!;
			return numbers.map((n) => `${E}[${prefix}${n}${rest}`);
		}));
		const modes = Object.entries(asked).filter(([sequence]) => sequence.endsWith("$p"));
		expect(Object.keys(asked).filter((sequence) => !sequence.endsWith("$p"))).toEqual([`${E}[0c`, `${E}[>0c`, `${E}[5n`, `${E}[6n`, `${E}[?6n`, `${E}[18t`]);
		expect(modes.map(([sequence, answer]) => `${sequence.slice(2, -2)} ${answer.slice(2, -2).split(";")[1]}`)).toEqual([
			...["2 4", "4 2", "12 3", "20 2"],
			...["?1 2", "?3 0", "?6 2", "?7 1", "?8 3", "?9 2", "?12 2", "?25 1", "?45 2", "?47 2", "?66 2", "?67 4"],
			...["?1000 2", "?1002 2", "?1003 2", "?1004 2", "?1005 4", "?1006 2", "?1015 4", "?1016 2", "?1047 2", "?1048 1", "?1049 2"],
			...["?2004 2", "?2026 2"],
		]);
		for (const [sequence, answer] of modes) expect(answer.replace(/;\d\$y$/, "$p")).toBe(sequence);
	}, 60_000);

	it("sends where the focus is when a program turns that on, and nothing for any other mode", async () => {
		const on = range(0, 3000).flatMap((mode) => [`${E}[?${mode}h`, `${E}[?${mode}l`, `${E}[${mode}h`]);
		expect(await answered(on)).toEqual({ [`${E}[?1004h`]: `${E}[O` });
	}, 60_000);

	it("answers these operating system commands and no other: the theme's two colours", async () => {
		const texts = ["?", "?;?", "?;?;?", "0;?", "1;?", "c;?", "rgb:00/00/00", ";", "id=1;https://example.com", "x"];
		expect(await answered(range(0, 2100).flatMap((code) => texts.map((text) => `${E}]${code};${text}\x07`)))).toEqual({
			[`${E}]10;?\x07`]: COLORS.text,
			[`${E}]10;?;?\x07`]: COLORS.text + COLORS.background,
			[`${E}]11;?\x07`]: COLORS.background,
		});
	}, 60_000);

	it("answers a question about a setting with the setting, never with the question", async () => {
		const asked: string[] = [];
		for (const prefix of ["", "<", "=", ">", "?"])
			for (const between of ["", ...chars(0x20, 0x2f)])
				for (const final of chars(0x40, 0x7e)) asked.push(`${E}P${prefix}${between}${final}m${E}\\`);
		expect(Object.keys(await answered(asked))).toEqual([`${E}P$qm${E}\\`]);
		const setting = async (question: string) => answerTo(`${E}P$q${question}${E}\\`);
		expect(await setting("m")).toBe(`${E}P1$r0m${E}\\`);
		expect(await setting("r")).toBe(`${E}P1$r1;24r${E}\\`);
		expect(await setting(" q")).toBe(`${E}P1$r2 q${E}\\`);
		expect(await setting('"q')).toBe(`${E}P1$r0"q${E}\\`);
		expect(await setting('"p')).toBe(`${E}P1$r61;1"p${E}\\`);
		// A question that is a command (CVE-2019-0542).
		for (const other of ["", "x", "\nid\n", "; rm -r /tmp/x\r"]) expect(await setting(other)).toBe(`${E}P0$r${E}\\`);
	}, 60_000);

	it("answers no other string, escape or control character", async () => {
		const strings = ["_", "^", "X", "k"].flatMap((kind) => ["?", "Gi=1,a=q;AAAA", "id"].map((text) => `${E}${kind}${text}${E}\\`));
		const escapes = ["", ...chars(0x20, 0x2f)].flatMap((between) => chars(0x30, 0x7e).map((final) => `${E}${between}${final}`));
		expect(await answered([...strings, ...escapes, ...chars(0, 0x1f), ...chars(0x7f, 0x9f)])).toEqual({});
	}, 60_000);
});

describe("old output", () => {
	it("gets no answer to any of it, and what comes after it does", async () => {
		const questions = `${E}[c${E}[>c${E}[5n${E}[6n${E}[?6n${E}[18t${E}[4$p${E}[?25$p${E}P$qm${E}\\${E}]10;?;?\x07${E}]11;?\x07${E}[?1004h`;
		old = true;
		expect(await answerTo(questions)).toBe("");
		// The mode itself is on, so a real change of the focus is told.
		expect(term.modes.sendFocusMode).toBe(true);
		old = false;
		sent = [];
		term.focus();
		expect(sent).toEqual([`${E}[I`]);
		expect(await answerTo(`${E}[H${E}[6n`)).toBe(`${E}[1;1R`);
	});
});

describe("output is only drawn", () => {
	it("sets no title, no colour and no link", async () => {
		const titles: string[] = [];
		term.onTitleChange((title) => titles.push(title));
		await write(`${E}]0;a\x07${E}]1;b\x07${E}]2;c\x07${E}[22;0t${E}[23;0t`);
		expect(titles).toEqual([]);

		await write(`${E}]10;#000000\x07${E}]11;#000000\x07${E}]10;#000000;#000000\x07${E}]4;1;#000000\x07${E}]12;#000000\x07${E}]110\x07${E}]111\x07${E}]104\x07`);
		expect(await answerTo(`${E}]10;?;?\x07`)).toBe(COLORS.text + COLORS.background);

		await write(`${E}]8;id=1;https://example.com\x07text${E}]8;;\x07`);
		const { extended } = (term.buffer.active.getLine(0) as unknown as { _line: { loadCell(at: number, cell: object): { extended: { urlId: number } } } })._line.loadCell(0, term.buffer.active.getNullCell());
		expect(extended.urlId).toBe(0);
	});

	it("changes no size, whatever it asks for", async () => {
		await write(`${E}[?40h${E}[?3h${E}[8;5;5t${E}[4;10;10t${E}[?3l`);
		expect([term.cols, term.rows]).toEqual([80, 24]);
	});

	it("keeps the rules after a full reset", async () => {
		await write(`${E}c`);
		expect(await answerTo(`${E}]4;1;?\x07${E}]12;?\x07${E}[?2031$p`)).toBe("");
	});
});

describe("counts in output", () => {
	const lines = () => Array.from({ length: term.rows }, (_, y) => term.buffer.active.getLine(term.buffer.active.baseY + y)!.translateToString(true));
	const state = () => [lines(), term.buffer.active.cursorX, term.buffer.active.cursorY];
	const start = `${E}c${chars(0x41, 0x58).join("\r\n")}${E}[5;5Hx`;

	it.each(["L", "M", "S", "T", "b", "I", "Z"])("keeps %s up to the size of the terminal, and ignores more", async (final) => {
		const most = "LMST".includes(final) ? 24 : 80;
		await write(start);
		const before = state();
		await write(`${start}${E}[${most + 1}${final}`);
		expect(state()).toEqual(before);
		// From the start again: `b` repeats only what comes right before it.
		await write(`${start}${E}[${most}${final}`);
		expect(state()).not.toEqual(before);
	});

	it("takes the largest count in every sequence", async () => {
		for (const prefix of ["", "<", "=", ">", "?"])
			for (const between of ["", ...chars(0x20, 0x2f)])
				for (const final of chars(0x40, 0x7e)) {
					const from = performance.now();
					await write(`${start}${E}[${prefix}2147483647${between}${final}${E}[${prefix}2147483647;2147483647${between}${final}`);
					expect(performance.now() - from, `${prefix}${between}${final}`).toBeLessThan(1000);
				}
	}, 60_000);
});
