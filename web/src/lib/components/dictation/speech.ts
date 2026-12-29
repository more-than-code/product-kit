// The browser's own speech recognition (`SpeechRecognition`, `webkitSpeechRecognition`), one take at a
// time for the whole page. The page never touches the microphone or the audio: the browser records and
// recognises, on the device or at its maker's service, and hands over text.

/** Why a take gave nothing, or stopped early. */
export type SpeechProblem = "unheard" | "blocked" | "unreachable" | "language" | "failed";

export type Take = {
	/** End it and keep what was said: the last words may still come before `onend`. */
	stop: () => void;
	/**
	 * End it now. `release` also lets go of the microphone at once, for a page or a field that is left, and
	 * still does after the take's end, while an iPhone may go on listening.
	 */
	drop: (release?: boolean) => void;
};

type Result = { isFinal: boolean; [index: number]: { transcript: string; confidence?: number } | undefined };
type Recognition = {
	lang: string;
	continuous: boolean;
	interimResults: boolean;
	maxAlternatives: number;
	onstart: (() => void) | null;
	onresult: ((event: { results: ArrayLike<Result> }) => void) | null;
	onerror: ((event: { error: string }) => void) | null;
	onend: (() => void) | null;
	start: () => void;
	stop: () => void;
	abort: () => void;
};

/** The longest take. */
const TAKE_MS = 60_000;
/** How long the last words may take after Stop. */
const FINISH_MS = 3_000;
/** How long the next take waits for an aborted one to end. */
const SETTLE_MS = 1_000;
/** The same on an iPhone, where a take ends by itself, on silence. */
const DRAIN_MS = 10_000;
/** The silent cue never ended: go on without it. */
const CUE_MS = 3_000;

const PROBLEMS: Record<string, SpeechProblem> = {
	"no-speech": "unheard",
	"audio-capture": "blocked",
	"not-allowed": "blocked",
	"service-not-allowed": "blocked",
	network: "unreachable",
	"language-not-supported": "language",
};

function recognition(): (new () => Recognition) | undefined {
	if (typeof window === "undefined") return undefined;
	const w = window as unknown as Record<string, (new () => Recognition) | undefined>;
	return w.SpeechRecognition ?? w.webkitSpeechRecognition;
}

/** Whether this browser has speech recognition. Always false on a server. */
export const dictationSupported = (): boolean => recognition() !== undefined;

/**
 * iPhone and iPad, where every browser is WebKit. An iPad calls itself a Mac, but has a touch screen.
 *
 * iOS 27 gives a page's second take no sound (WebKit bug 321436). What helps, tried on an iPhone: a
 * silent spoken cue before each take, takes that end by themselves on silence, and never `stop()` or
 * `abort()` on one that has started, save to let go of the microphone.
 */
const isAppleMobile = () => /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);

/** Has to be called inside the tap: iOS lets nothing else start speech. */
function silentCue(): Promise<void> {
	const synth = window.speechSynthesis;
	if (!synth || typeof SpeechSynthesisUtterance === "undefined") return Promise.resolve();
	return new Promise((resolve) => {
		const cue = new SpeechSynthesisUtterance("OK");
		cue.volume = 0;
		const timer = setTimeout(resolve, CUE_MS);
		cue.onend = cue.onerror = () => {
			clearTimeout(timer);
			resolve();
		};
		synth.cancel();
		synth.speak(cue);
	});
}

/** The whole take so far. `results` holds all of it, each part final or still a guess. */
function wordsOf(results: ArrayLike<Result>): string {
	// Chrome on Android marks its guesses as final, with no confidence, and may repeat what came before.
	const android = /Android/.test(navigator.userAgent);
	let words = "";
	for (let i = 0; i < results.length; i++) {
		const best = results[i]?.[0];
		if (!best) continue;
		if (android && best.confidence === 0 && i < results.length - 1) continue;
		words = android && words && best.transcript.trim().startsWith(words.trim()) ? best.transcript : words + best.transcript;
	}
	return words.replace(/\s+/g, " ").trim();
}

let current: Take | undefined;
/** Whether a take is running anywhere on the page. */
export const listening = (): boolean => current !== undefined;

/** The last take, let go before the browser ended it. */
let settling: { ended: Promise<void>; abort: () => void } | undefined;

/** Lets go of the microphone at once, whichever field on the page has it. What was said stays. */
export function releaseMicrophone(): void {
	current?.drop(true);
	settling?.abort();
}

/** Lets the browser end a take whose words no longer count. */
function settle(rec: Recognition, abortNow: boolean) {
	let resolve!: () => void;
	const mine = { ended: new Promise<void>((done) => (resolve = done)), abort };
	const timer = setTimeout(abort, DRAIN_MS);
	let aborted = false;
	function done() {
		clearTimeout(timer);
		aborted = true;
		document.removeEventListener("visibilitychange", onhide);
		rec.onend = null;
		if (settling === mine) settling = undefined;
		resolve();
	}
	function abort() {
		if (aborted) return;
		aborted = true;
		clearTimeout(timer);
		setTimeout(done, SETTLE_MS);
		rec.abort();
	}
	function onhide() {
		if (document.visibilityState === "hidden") abort();
	}
	document.addEventListener("visibilitychange", onhide);
	rec.onstart = rec.onresult = rec.onerror = null;
	rec.onend = done;
	settling = mine;
	if (abortNow) abort();
}

/**
 * Starts a take, inside a press of the person's. `onwords` gets the whole take each time the browser
 * has heard more or changed its mind. `onend` comes once, whatever ended it.
 */
export function listen(options: { lang: string; onstart: () => void; onwords: (words: string) => void; onend: (problem?: SpeechProblem) => void }): Take {
	current?.drop();
	const natural = isAppleMobile();
	const cue = natural ? silentCue() : undefined;
	let rec: Recognition | undefined;
	let started = false;
	let ended = false;
	let words = "";
	let problem: SpeechProblem | undefined;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function finish(why?: SpeechProblem, release = false) {
		if (ended) return;
		ended = true;
		clearTimeout(timer);
		document.removeEventListener("visibilitychange", onhide);
		if (current === take) current = undefined;
		if (rec) settle(rec, release || !natural || !started);
		options.onend(why);
	}
	/** Ended by the browser or by Stop: with words, silence after them is no problem. */
	const conclude = () => finish(problem === "unheard" || !problem ? (words ? undefined : "unheard") : problem);
	const onhide = () => {
		if (document.visibilityState !== "hidden") return;
		take.drop(true);
	};

	const take: Take = {
		stop() {
			if (!rec || !started) return finish(undefined, true);
			clearTimeout(timer);
			timer = setTimeout(conclude, FINISH_MS);
			if (!natural) rec.stop();
		},
		drop(release = false) {
			finish(undefined, release);
			// Whichever take still runs, also one that this take was waiting for.
			if (release) settling?.abort();
		},
	};
	current = take;
	document.addEventListener("visibilitychange", onhide);

	void Promise.all([cue, settling?.ended]).then(() => {
		const Recognizer = recognition();
		if (ended) return;
		if (!Recognizer) return finish("failed");
		const r = new Recognizer();
		r.lang = options.lang;
		r.continuous = !natural;
		r.interimResults = true;
		r.maxAlternatives = 1;
		r.onstart = () => {
			started = true;
			timer = setTimeout(() => take.stop(), TAKE_MS);
			options.onstart();
		};
		r.onresult = ({ results }) => {
			const heard = wordsOf(results);
			if (!heard || heard === words) return;
			words = heard;
			options.onwords(words);
		};
		r.onerror = ({ error }) => {
			problem = PROBLEMS[error] ?? "failed";
			if (!started) finish(problem);
		};
		r.onend = () => {
			rec = undefined;
			if (started) conclude();
			else finish(problem ?? "failed");
		};
		rec = r;
		try {
			r.start();
		} catch {
			rec = undefined;
			finish("failed");
		}
	});
	return take;
}
