// Dictation: the browser's speech recognition, written into the chat box and the report cards as it is heard.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ChatComposer, ChatSession } from "../lib/components/chat/index.js";
import { insertSaid } from "../lib/components/dictation/insert.js";
import { REPORT_TITLE_MAX, ReportAdditionCard, ReportCard } from "../lib/components/report-card/index.js";
import { forcePhone } from "../lib/phone.js";

type Part = [words: string, final?: boolean, confidence?: number];

/** The browser's recogniser, with the test speaking. */
class Speech {
	static all: Speech[] = [];
	lang = "";
	continuous = false;
	interimResults = false;
	maxAlternatives = 0;
	onstart: (() => void) | null = null;
	onresult: ((e: unknown) => void) | null = null;
	onerror: ((e: { error: string }) => void) | null = null;
	onend: (() => void) | null = null;
	start = vi.fn();
	stop = vi.fn();
	abort = vi.fn();
	constructor() {
		Speech.all.push(this);
	}
	hears(...parts: Part[]) {
		this.onresult?.({ results: parts.map(([transcript, isFinal = false, confidence = 0.9]) => ({ 0: { transcript, confidence }, isFinal, length: 1 })) });
		flushSync();
	}
	begins() {
		this.onstart?.();
		flushSync();
	}
	fails(error: string) {
		this.onerror?.({ error });
		this.onend?.();
		flushSync();
	}
	ends() {
		this.onend?.();
		flushSync();
	}
}

let app: Record<string, unknown> | undefined;
beforeEach(() => {
	vi.useFakeTimers();
	Speech.all = [];
	vi.stubGlobal("webkitSpeechRecognition", Speech);
	document.documentElement.lang = "en-NZ";
});
afterEach(async () => {
	if (app) unmount(app);
	app = undefined;
	// An unmounted take still waits for its recogniser to end.
	await vi.advanceTimersByTimeAsync(20_000);
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	forcePhone(null);
});

const last = () => Speech.all.at(-1)!;
const mics = () => [...document.querySelectorAll<HTMLButtonElement>("[data-slot=dictation-button]")];
const status = (at = 0) => document.querySelectorAll("[data-slot=dictation-status]")[at]!.textContent!.trim();
const settle = async (ms = 0) => {
	await vi.advanceTimersByTimeAsync(ms);
	flushSync();
};
async function press(at = 0) {
	mics()[at]!.focus();
	mics()[at]!.click();
	flushSync();
	await settle();
}

function chat(draft = "", more: Record<string, unknown> = {}) {
	const session = new ChatSession({ url: "/api/chat", fetch: vi.fn(async () => new Response(null, { status: 500 })) as never });
	session.draft = draft;
	const send = vi.spyOn(session, "send");
	app = mount(ChatComposer, { target: document.body, props: { session, dictation: true, ...more } });
	flushSync();
	return { session, send, box: document.querySelector<HTMLTextAreaElement>("[data-slot=chat-box]")!, sendButton: document.querySelector<HTMLButtonElement>("[aria-label='Send']")! };
}
const words = Object.fromEntries(
	["title", "kindLabel", "defectLabel", "requirementLabel", "hint", "sendLabel", "sendingLabel", "cancelLabel", "sentText", "failedText", "limitedText", "newReportLabel", "intro"].map((k) => [k, k])
);
function report(card: unknown, more: Record<string, unknown> = {}) {
	const props = $state({ ...words, titleLabel: "Title", detailsLabel: "Details", noteLabel: "Note", status: "draft", dictation: true, onsend: vi.fn(), oncancel: vi.fn(), ...more });
	app = mount(card as never, { target: document.body, props: props as never });
	flushSync();
	return props;
}
const field = (name: string) => document.querySelector<HTMLTextAreaElement>(`[name=report-${name}]`)!;

describe("the microphone", () => {
	it("is off unless the product turns it on", () => {
		chat("", { dictation: undefined });
		expect(mics()).toHaveLength(0);
		expect(document.querySelector("[data-slot=dictation-status]")).toBeNull();
	});
	it("is not there without speech recognition", () => {
		vi.stubGlobal("webkitSpeechRecognition", undefined);
		chat();
		expect(mics()).toHaveLength(0);
	});
	it("goes with a chat that is resting or turned off, and ends the take", async () => {
		const props = $state({ session: new ChatSession({ url: "/api/chat" }), dictation: true, disabled: false });
		app = mount(ChatComposer, { target: document.body, props });
		flushSync();
		await press();
		last().begins();
		props.disabled = true;
		flushSync();
		expect(mics()).toHaveLength(0);
		expect(last().abort).toHaveBeenCalledOnce();
	});
});

describe("a take in the chat box", () => {
	it("writes the words as they are said, keeps them on Stop, and sends nothing", async () => {
		const { session, send, box, sendButton } = chat("Hello");
		expect(mics()[0]!.getAttribute("aria-label")).toBe("Dictate");
		await press();
		expect(last()).toMatchObject({ lang: "en-NZ", continuous: true, interimResults: true });
		expect(status()).toBe("Starting the microphone…");
		last().begins();
		expect(status()).toBe("Listening");
		expect(mics()[0]!.getAttribute("aria-label")).toBe("Stop dictating");
		last().hears(["how"]);
		expect(session.draft).toBe("Hello how");
		last().hears(["how are ", true], ["you"]);
		expect(box.value).toBe("Hello how are you");
		expect(box.readOnly).toBe(true);
		expect(sendButton.disabled).toBe(true);
		box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
		expect(send).not.toHaveBeenCalled();

		await press();
		expect(last().stop).toHaveBeenCalledOnce();
		expect(status()).toBe("Finishing…");
		last().hears(["how are you today", true]);
		last().ends();
		await settle(50);
		expect(session.draft).toBe("Hello how are you today");
		expect(status()).toBe("");
		expect(box.readOnly).toBe(false);
		expect(sendButton.disabled).toBe(false);
		expect(send).not.toHaveBeenCalled();
		// The caret is after the words, to go on typing.
		expect(document.activeElement).toBe(box);
		expect(box.selectionStart).toBe(session.draft.length);
	});
	it("puts the words where the caret is, in place of a selection", async () => {
		const { session, box } = chat("Meet on Monday please");
		box.focus();
		box.setSelectionRange(8, 14);
		await press();
		last().begins();
		last().hears(["Tuesday"]);
		last().hears(["Friday", true]);
		expect(session.draft).toBe("Meet on Friday please");
	});
	it("leaves the keyboard down on a phone, and a person where they went", async () => {
		forcePhone(true);
		const { box } = chat();
		await press();
		last().begins();
		last().hears(["hi", true]);
		last().ends();
		await settle(50);
		expect(document.activeElement).not.toBe(box);
	});
	it("ends without writing when the box was changed from outside", async () => {
		const { session } = chat("old");
		await press();
		last().begins();
		last().hears(["one"]);
		session.draft = "";
		last().hears(["one two"]);
		expect(session.draft).toBe("");
		expect(last().abort).toHaveBeenCalledOnce();
		expect(status()).toBe("");
	});
	it("stops after a minute, and does not wait for ever for the last words", async () => {
		const { session } = chat();
		await press();
		last().begins();
		last().hears(["still here"]);
		await settle(60_000);
		expect(last().stop).toHaveBeenCalledOnce();
		await settle(3_000);
		expect(status()).toBe("");
		expect(session.draft).toBe("still here");
		expect(last().abort).toHaveBeenCalledOnce();
	});
	it("can be called off while the browser still asks for the microphone", async () => {
		chat();
		await press();
		await press();
		expect(last().abort).toHaveBeenCalledOnce();
		expect(status()).toBe("");
	});
	it("lets go of the microphone when the page is hidden, and keeps the words", async () => {
		const { session } = chat();
		await press();
		last().begins();
		last().hears(["half a"]);
		vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
		document.dispatchEvent(new Event("visibilitychange"));
		flushSync();
		expect(last().abort).toHaveBeenCalledOnce();
		expect(session.draft).toBe("half a");
	});
	it("waits for the last take to end before the next one starts", async () => {
		chat();
		await press();
		last().begins();
		last().hears(["one"]);
		await press();
		await settle(3_000);
		const first = last();
		await press();
		expect(Speech.all).toHaveLength(1);
		first.ends();
		await settle();
		expect(Speech.all).toHaveLength(2);
		expect(last().start).toHaveBeenCalledOnce();
	});
});

describe("the language", () => {
	it.each([
		["en", true, "en-GB"],
		["en-NZ", true, "en-NZ"],
		["fr", true, "fr"],
		["en", { lang: "zh-CN" }, "zh-CN"],
	])("page %s, option %j: %s", async (page, dictation, lang) => {
		document.documentElement.lang = page;
		vi.spyOn(navigator, "languages", "get").mockReturnValue(["de", "en-GB", "en-US"]);
		chat("", { dictation });
		await press();
		expect(last().lang).toBe(lang);
	});
});

describe("what goes wrong", () => {
	it.each([
		["no-speech", "No words were heard"],
		["not-allowed", "did not let dictation use the microphone"],
		["audio-capture", "did not let dictation use the microphone"],
		["network", "speech service cannot be reached"],
		["language-not-supported", "cannot take dictation in this language"],
		["something-new", "Dictation stopped working"],
	])("%s says so, until the person writes", async (error, text) => {
		const { session } = chat();
		await press();
		last().fails(error);
		expect(status()).toContain(text);
		session.draft = "typed";
		flushSync();
		expect(status()).toBe("");
	});
	it("keeps the words heard before it, and does not call silence after them a problem", async () => {
		const { session } = chat();
		await press();
		last().begins();
		last().hears(["first part"]);
		last().fails("network");
		expect(session.draft).toBe("first part");
		expect(status()).toContain("cannot be reached");
		await press();
		last().begins();
		last().hears(["second"]);
		last().fails("no-speech");
		expect(session.draft).toBe("first part second");
		expect(status()).toBe("");
	});
	it("says so when a take ends with nothing heard, or cannot start", async () => {
		chat();
		await press();
		last().begins();
		last().ends();
		expect(status()).toContain("No words were heard");
		vi.stubGlobal(
			"webkitSpeechRecognition",
			class extends Speech {
				override start = vi.fn(() => {
					throw new Error("already started");
				});
			}
		);
		await press();
		expect(status()).toContain("Dictation stopped working");
	});
});

describe("on an iPhone", () => {
	let cues: { volume: number; onend?: () => void }[];
	beforeEach(() => {
		cues = [];
		vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (iPhone; CPU iPhone OS 27_0 like Mac OS X)");
		vi.stubGlobal("SpeechSynthesisUtterance", class { volume = 1; });
		vi.stubGlobal("speechSynthesis", { cancel: vi.fn(), speak: (cue: (typeof cues)[0]) => cues.push(cue) });
	});
	it("speaks a silent cue in the tap, and starts once it ended", async () => {
		chat();
		mics()[0]!.click();
		expect(cues).toHaveLength(1);
		expect(cues[0]!.volume).toBe(0);
		await settle();
		expect(Speech.all).toHaveLength(0);
		cues[0]!.onend!();
		await settle();
		expect(last().continuous).toBe(false);
	});
	it("never stops or aborts a take, and lets it end by itself before the next", async () => {
		const { session } = chat();
		await press();
		cues[0]!.onend!();
		await settle();
		const first = last();
		first.begins();
		first.hears(["hello"]);
		await press();
		await settle(3_000);
		expect(status()).toBe("");
		expect(session.draft).toBe("hello");
		await press();
		cues[1]!.onend!();
		await settle(1_000);
		expect(Speech.all).toHaveLength(1);
		first.ends();
		await settle();
		expect(Speech.all).toHaveLength(2);
		expect(first.stop).not.toHaveBeenCalled();
		expect(first.abort).not.toHaveBeenCalled();
	});
	it.each([
		["the page is hidden", () => (vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden"), document.dispatchEvent(new Event("visibilitychange")))],
		["the field goes away", () => (unmount(app!), (app = undefined))],
	])("lets go of a take that still runs after Stop when %s", async (_, leave) => {
		chat();
		await press();
		cues[0]!.onend!();
		await settle();
		last().begins();
		last().hears(["hello"]);
		await press();
		await settle(3_000);
		expect(status()).toBe("");
		expect(last().abort).not.toHaveBeenCalled();
		leave();
		expect(last().abort).toHaveBeenCalledOnce();
	});
	it.each([
		["waits", 1],
		["was called off", 2],
	])("lets go of it too when a next take %s and the field goes away", async (_, presses) => {
		chat();
		await press();
		cues[0]!.onend!();
		await settle();
		last().begins();
		last().hears(["hello"]);
		await press();
		await settle(3_000);
		for (let i = 0; i < presses; i++) await press();
		expect(Speech.all).toHaveLength(1);
		expect(last().abort).not.toHaveBeenCalled();
		unmount(app!);
		app = undefined;
		expect(last().abort).toHaveBeenCalledOnce();
	});
	it("leaves a take to end by itself when the box was changed from outside", async () => {
		const { session } = chat();
		await press();
		cues[0]!.onend!();
		await settle();
		last().begins();
		last().hears(["one"]);
		session.draft = "";
		last().hears(["one two"]);
		expect(session.draft).toBe("");
		expect(status()).toBe("");
		expect(last().abort).not.toHaveBeenCalled();
	});
	it("goes on when the cue or the last take never ends", async () => {
		chat();
		await press();
		await settle(3_000);
		last().begins();
		last().hears(["hello"]);
		await press();
		await settle(3_000);
		await press();
		await settle(11_000);
		expect(Speech.all).toHaveLength(2);
		expect(Speech.all[0]!.abort).toHaveBeenCalledOnce();
	});
});

it("reads Android's guesses, marked final and repeated, once", async () => {
	vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (Linux; Android 16) Chrome/145");
	const { session } = chat();
	await press();
	last().begins();
	last().hears(["how", true, 0], ["how are", true, 0], ["how are you", true, 0]);
	expect(session.draft).toBe("how are you");
	last().hears(["how are you", true], ["how are you today", true]);
	expect(session.draft).toBe("how are you today");
	last().hears(["how are you", true], [" and them", true]);
	expect(session.draft).toBe("how are you and them");
});

describe("the report cards", () => {
	it("dictates into the title and the details, one at a time, and holds Send meanwhile", async () => {
		report(ReportCard, { report: { kind: "defect", title: "Broken", details: "It stops." } });
		const send = document.querySelector<HTMLButtonElement>("[data-report=send]")!;
		expect(mics().map((b) => b.getAttribute("aria-label"))).toEqual(["Dictate: Title", "Dictate: Details"]);
		await press(0);
		const first = last();
		first.begins();
		first.hears(["button"]);
		expect(field("title").value).toBe("Broken button");
		expect(field("title").readOnly).toBe(true);
		expect(send.disabled).toBe(true);
		await press(1);
		await settle(50);
		expect(document.activeElement).toBe(mics()[1]);
		expect(status(0)).toBe("");
		expect(first.abort).toHaveBeenCalledOnce();
		first.ends();
		await settle(1_000);
		last().begins();
		last().hears(["Every time.", true]);
		last().ends();
		expect(field("title").value).toBe("Broken button");
		expect(field("details").value).toBe("It stops. Every time.");
		expect(send.disabled).toBe(false);
	});
	it("cuts the words at the field's limit, not the person's own text", async () => {
		const own = "x".repeat(REPORT_TITLE_MAX - 5);
		report(ReportCard, { report: { kind: "defect", title: own, details: "d" } });
		await press(0);
		last().begins();
		last().hears(["abcdefgh"]);
		expect(field("title").value).toBe(`${own} abcd`);
	});
	it("dictates a note to a report", async () => {
		report(ReportAdditionCard);
		await press();
		last().begins();
		last().hears(["It is back", true]);
		expect(document.querySelector<HTMLButtonElement>("[data-report=send]")!.disabled).toBe(true);
		last().ends();
		expect(field("note").value).toBe("It is back");
		expect(document.querySelector<HTMLButtonElement>("[data-report=send]")!.disabled).toBe(false);
	});
	it("takes a pasted picture while the person speaks, and the words stay", async () => {
		const onaddpictures = vi.fn();
		report(ReportAdditionCard, { addPicturesLabel: "Add pictures", onaddpictures });
		await press();
		last().begins();
		last().hears(["It is back"]);
		const picture = new File(["x"], "image.png", { type: "image/png" });
		const clipboardData = { files: [picture], types: ["Files"], getData: () => "" };
		field("note").dispatchEvent(Object.assign(new Event("paste", { bubbles: true, cancelable: true }), { clipboardData }));
		expect(onaddpictures).toHaveBeenCalledExactlyOnceWith([picture]);
		last().hears(["It is back again", true]);
		last().ends();
		expect(field("note").value).toBe("It is back again");
	});
	it("lets go of the microphone when the card closes", async () => {
		report(ReportCard, { report: { kind: "defect", title: "", details: "" } });
		await press(1);
		last().begins();
		unmount(app!);
		app = undefined;
		expect(last().abort).toHaveBeenCalledOnce();
	});
});

describe("insertSaid", () => {
	const at = (marked: string, said: string, max?: number) => {
		const start = marked.indexOf("|");
		const { text, caret } = insertSaid(marked.replace("|", ""), start, start, said, max);
		return `${text.slice(0, caret)}|${text.slice(caret)}`;
	};
	it.each([
		["|", "hi", "hi|"],
		["a|b", "hi", "a hi| b"],
		["a |, b", "hi", "a hi|, b"],
		["a|.", "hi", "a hi|."],
		["你|好", "们", "你们|好"],
		["看|", "GitHub", "看GitHub|"],
	])("%s + %s", (marked, said, out) => expect(at(marked, said)).toBe(out));
	it("cuts to the limit without half an emoji, and leaves a full text alone", () => {
		expect(at("ab|", "c😀", 5)).toBe("ab c|");
		expect(at("abc|", "d", 3)).toBe("abc|");
	});
});
