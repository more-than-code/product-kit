import { untrack } from "svelte";

/** All of an output, or its first and last part when the server kept only those; `leftOut` is in bytes. */
export type OutputText = string | { head: string; tail: string; leftOut?: number };

export type OutputState = "running" | "done" | "failed" | "stopped" | "unknown";

/** One command. Times are RFC 3339. */
export type OutputStep = {
	/** Its place, counted up from the first command. A step that comes again replaces the one with its number. */
	n: number;
	command: string;
	state: OutputState;
	exitCode?: number | null;
	startedAt?: string;
	endedAt?: string | null;
	output?: OutputText | null;
	errorOutput?: OutputText | null;
};

/** One line of a log, numbered upwards. */
export type OutputLine = { n: number; text: string; level?: "info" | "warn" | "error"; source?: string };

/** What the product's server answers: only what changed since `since`. */
export type OutputUpdate = {
	/** Where the next read goes on; handed back as `since`. */
	next: string;
	/** The server's time, so that running times don't depend on this device's clock. */
	now: string;
	/** Nothing will change any more. */
	ended: boolean;
	/** New and changed steps, each whole. */
	steps?: OutputStep[];
	/** New lines. */
	lines?: OutputLine[];
	/** What was sent before no longer counts: start again with this answer. */
	reset?: boolean;
	/** There is more to read now. */
	more?: boolean;
};

export type OutputReaderOptions = {
	/**
	 * Asks the product's own API what changed since `since` (`null`: everything). Throw `OutputGone`
	 * when it answers 401, 403 or 404, and anything else for a failure that may pass.
	 */
	read: (since: string | null, signal: AbortSignal) => Promise<OutputUpdate>;
	/** The pause after an answer while something runs, in ms. Default 1000. */
	runningMs?: number;
	/** The pause while nothing runs, in ms. Default 3000. */
	idleMs?: number;
};

/** Thrown by `read` when the person may not see this output, or it is not there any more. */
export class OutputGone extends Error {
	override name = "OutputGone";
}

/** The most lines kept in the page; a longer log loses its oldest. */
const MAX_LINES = 4_000;
const RETRY_MS = [1_000, 2_000, 5_000, 10_000, 30_000];
/** No answer for this long is a lost connection. */
const LOST_MS = 5_000;
/** A read that hangs is given up after this long. */
const HUNG_MS = 30_000;

/**
 * Reads commands or log lines from the product's server while they are made, and keeps what came.
 * `LiveOutput` starts and stops it. One read at a time: about each second while something runs, more
 * slowly while nothing does, not at all in a hidden tab, and never again once it ended.
 */
export class OutputReader {
	steps = $state.raw<readonly OutputStep[]>([]);
	lines = $state.raw<readonly OutputLine[]>([]);
	/** How many of the oldest lines are no longer kept. */
	dropped = $state(0);
	/** Whether anything was answered yet. */
	loaded = $state(false);
	ended = $state(false);
	/** The connection is lost; it tries again by itself. */
	lost = $state(false);
	/** The person can't see this output any more. */
	gone = $state(false);
	/** The server's time at the last answer, in ms. */
	answeredAt = $state<number>();

	readonly #options: OutputReaderOptions;
	#since: string | null = null;
	/** How far the server's clock is ahead of this device's. */
	#ahead = 0;
	#failures = 0;
	#again = false;
	#started = false;
	#request: AbortController | undefined;
	#timer: ReturnType<typeof setTimeout> | undefined;
	#lostTimer: ReturnType<typeof setTimeout> | undefined;

	constructor(options: OutputReaderOptions) {
		this.#options = options;
	}

	/** The server's time now, in ms; it stands still while nothing is known of the server. */
	serverNow(): number {
		return this.lost || this.gone || this.ended ? (this.answeredAt ?? 0) : Date.now() + this.#ahead;
	}

	/** Starts reading, and returns what stops it. For `LiveOutput`, or a page that shows a reader without it. */
	start(): () => void {
		this.#started = true;
		document.addEventListener("visibilitychange", this.#onVisibility);
		// Called in an effect, which must not run again when what is read here changes.
		untrack(this.#onVisibility);
		return () => {
			this.#started = false;
			document.removeEventListener("visibilitychange", this.#onVisibility);
			this.#pause();
		};
	}

	/** Reads now instead of at the next turn: for a "Try again" button, or a signal that something changed. */
	refresh(): void {
		if (!this.#active()) return;
		// A lost connection's open request would only be waited for until it is given up.
		if (this.lost) this.#pause();
		if (this.#request) this.#again = true;
		else void this.#read();
	}

	#active(): boolean {
		return this.#started && !document.hidden && !this.ended && !this.gone;
	}

	#onVisibility = () => {
		this.#pause();
		if (this.#active()) void this.#read();
	};

	#pause() {
		clearTimeout(this.#timer);
		clearTimeout(this.#lostTimer);
		this.#lostTimer = undefined;
		this.#request?.abort();
		this.#request = undefined;
		this.#again = false;
	}

	async #read() {
		clearTimeout(this.#timer);
		const request = new AbortController();
		this.#request = request;
		this.#lostTimer ??= setTimeout(() => (this.lost = true), LOST_MS);
		let update: OutputUpdate | undefined;
		let gone = false;
		let hung: ReturnType<typeof setTimeout> | undefined;
		try {
			update = await Promise.race([
				this.#options.read(this.#since, request.signal),
				new Promise<never>((_, fail) => (hung = setTimeout(() => fail(new Error("no answer")), HUNG_MS))),
			]);
		} catch (error) {
			gone = error instanceof OutputGone;
		}
		clearTimeout(hung);
		// Stopped or hidden meanwhile: this answer is no longer waited for.
		if (this.#request !== request) return;
		this.#request = undefined;
		if (!update) request.abort();

		if (gone) {
			this.#pause();
			this.lost = false;
			this.gone = true;
			return;
		}
		let wait: number;
		if (update) {
			const more = update.more === true && update.next !== this.#since;
			this.#take(update);
			this.ended = update.ended && !more;
			if (this.ended) return;
			wait = more ? 0 : this.#running() ? (this.#options.runningMs ?? 1_000) : (this.#options.idleMs ?? 3_000);
		} else {
			this.#failures += 1;
			if (this.#failures > 1) this.lost = true;
			// Spread out, so that many open pages don't all come back in the same moment.
			wait = RETRY_MS[Math.min(this.#failures, RETRY_MS.length) - 1]! * (0.8 + Math.random() * 0.4);
		}
		if (this.#again) wait = 0;
		this.#again = false;
		this.#timer = setTimeout(() => void this.#read(), wait);
	}

	#running(): boolean {
		return this.steps.some((step) => step.state === "running") || (this.steps.length === 0 && this.lines.length > 0);
	}

	#take(update: OutputUpdate) {
		clearTimeout(this.#lostTimer);
		this.#lostTimer = undefined;
		this.#failures = 0;
		this.#since = update.next;
		const now = Date.parse(update.now);
		this.#ahead = Number.isNaN(now) ? 0 : now - Date.now();
		this.answeredAt = Date.now() + this.#ahead;
		this.lost = false;
		this.loaded = true;

		if (update.reset) {
			this.steps = [];
			this.lines = [];
			this.dropped = 0;
		}
		if (update.steps?.length) {
			const all = new Map(this.steps.map((step) => [step.n, step]));
			for (const step of update.steps) all.set(step.n, step);
			this.steps = [...all.values()].sort((a, b) => a.n - b.n);
		}
		if (update.lines?.length) {
			// A line that came twice is not shown twice.
			let last = this.lines.at(-1)?.n ?? -Infinity;
			const fresh = update.lines.filter((line) => line.n > last && ((last = line.n), true));
			const all = [...this.lines, ...fresh];
			this.dropped += Math.max(0, all.length - MAX_LINES);
			this.lines = all.slice(-MAX_LINES);
		}
	}
}
