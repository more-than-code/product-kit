import { phone } from "../../phone.js";
import { insertSaid } from "./insert.js";
import { listen, listening, type SpeechProblem, type Take } from "./speech.js";

/** `true` listens in the page's language (`<html lang>`), `lang` in another, such as one picked in Settings. */
export type DictationOption = boolean | { lang: string };

export type DictationField = {
	/** The product's `dictation` prop, read at each take. */
	option: () => DictationOption;
	/** The text the field holds. */
	read: () => string;
	write: (text: string) => void;
	/** The field itself, for the place of the caret. */
	element: () => HTMLInputElement | HTMLTextAreaElement | null | undefined;
	/** The longest text the field takes. */
	max?: number;
};

/** A page in "en" listens for the person's own English (en-GB, en-NZ) where the browser names one. */
function languageOf(option: DictationOption): string {
	if (typeof option === "object") return option.lang;
	const page = document.documentElement.lang || "en";
	return page.includes("-") ? page : (navigator.languages.find((own) => own.toLowerCase().startsWith(`${page.toLowerCase()}-`)) ?? page);
}

/**
 * Dictation into one text field: the words show in the field while they are said. Goes with
 * `DictationButton` and `DictationStatus`; the field is `readonly` while `active`, and nothing is sent.
 */
export class Dictation {
	state = $state<"idle" | "starting" | "listening" | "finishing">("idle");
	#failed = $state.raw<{ why: SpeechProblem; text: string }>();
	/** Why the last take gave nothing, or stopped early, until the text in the field changes. */
	readonly problem = $derived.by(() => (this.#failed?.text === this.#field.read() ? this.#failed.why : undefined));
	readonly active = $derived(this.state !== "idle");
	#field: DictationField;
	#take: Take | undefined;

	constructor(field: DictationField) {
		this.#field = field;
	}

	/** Starts, or stops and keeps what was said. Call it from a press. */
	toggle(): void {
		if (this.state === "idle") return this.#start();
		if (this.state === "finishing") return;
		if (this.state === "listening") this.state = "finishing";
		this.#take?.stop();
	}

	/** Lets go of the microphone at once, also after a take that an iPhone has not ended yet. What was said stays. */
	release(): void {
		this.#take?.drop(true);
	}

	#start(): void {
		const { option, read, write, element, max } = this.#field;
		const was = read();
		const field = element();
		const from = field?.selectionStart ?? was.length;
		const to = field?.selectionEnd ?? was.length;
		let written = was;
		let caret: number | undefined;
		this.#failed = undefined;
		this.state = "starting";
		this.#take = listen({
			lang: languageOf(option()),
			onstart: () => {
				if (this.state === "starting") this.state = "listening";
			},
			onwords: (words) => {
				// Somebody else wrote in the field meanwhile, such as "New chat" emptying it: theirs stays.
				if (read() !== written) return this.#take?.drop();
				const next = insertSaid(was, from, to, words, max);
				write(next.text);
				written = next.text;
				caret = next.caret;
				if (to === was.length) requestAnimationFrame(() => showEnd(field));
			},
			onend: (problem) => {
				this.state = "idle";
				this.#failed = problem && { why: problem, text: read() };
				if (caret !== undefined && read() === written) requestAnimationFrame(() => giveBack(field, caret!));
			},
		});
	}
}

/** Keeps the newest words in sight, in the field or in the box that scrolls it. */
function showEnd(field: HTMLElement | null | undefined): void {
	for (const box of [field, field?.parentElement]) {
		if (!box) continue;
		box.scrollTop = box.scrollHeight;
		if (box === field) box.scrollLeft = box.scrollWidth;
	}
}

/**
 * The caret after what was said, to go on typing. Only from the microphone button: a person who went
 * elsewhere, or on to the next field's microphone, stays there, and on a phone the keyboard stays down.
 */
function giveBack(field: HTMLInputElement | HTMLTextAreaElement | null | undefined, caret: number): void {
	const now = document.activeElement;
	if (!field || phone.current || listening() || (now && now !== document.body && !now.matches("[data-slot=dictation-button]"))) return;
	field.focus();
	field.setSelectionRange(caret, caret);
}
