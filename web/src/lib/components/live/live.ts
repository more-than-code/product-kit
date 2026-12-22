import type { LiveTransport } from "./transport.js";

/** What `onChange` gets: the stamp of the change, or `undefined` when it runs for another reason. */
export type LiveSignal = { stamp?: string };

export type LiveOptions = {
	/**
	 * How signals arrive. A function is called on the first `watch`, so it can load the transport's
	 * code and ask the API for its settings; `null` means this server has no push, and pages then
	 * run on the timer. A function that fails is asked again on the next timer.
	 */
	transport: LiveTransport | (() => Promise<LiveTransport | null>);
	/** How often a topic with no connection is read, in ms. Default 60 000. */
	fallbackMs?: number;
	/**
	 * How often a connected topic is read anyway, in ms, since a signal can be lost on its way.
	 * Default 300 000.
	 */
	safetyMs?: number;
};

export type Live = {
	/**
	 * Runs `onChange` when `topic` changed. `onChange` reads the data again through the product's
	 * own API. It also runs once each time the page connects (so a change made before that is not
	 * missed), when a hidden tab is shown again, and on a slow timer. Runs of one watch never
	 * overlap and start at least 500 ms apart; a burst ends in one last run. Returns the function
	 * that stops it. On a server it does nothing.
	 */
	watch(topic: string, onChange: (signal: LiveSignal) => unknown): () => void;
};

const FOLD_MS = 500;
/** How long a new or shown page waits for its connection before it reads without one. */
const SETTLE_MS = 2_000;
/** A read that hangs stops holding up the next one after this long. */
const HUNG_MS = 30_000;

type Watch = { run(signal: LiveSignal): void; stop(): void };
type Topic = { watches: Set<Watch>; joined: boolean; timer?: ReturnType<typeof setTimeout> };

/**
 * Live updates for one product: make it once (root layout or a module) and call `watch` in pages.
 *
 * ```svelte
 * $effect(() => live.watch(topic, () => refresh()));
 * ```
 *
 * A hidden tab hangs up and does nothing until it is shown.
 */
export function createLive(options: LiveOptions): Live {
	const fallbackMs = options.fallbackMs ?? 60_000;
	const safetyMs = options.safetyMs ?? 300_000;
	const topics = new Map<string, Topic>();
	let listen: ((topics: readonly string[]) => void) | null = null;
	let loading = false;
	let noPush = false;

	const events = {
		joined(name: string) {
			const topic = topics.get(name);
			if (!topic || document.hidden) return;
			topic.joined = true;
			runAll(topic, {});
			arm(topic, safetyMs);
		},
		lost(name: string) {
			const topic = topics.get(name);
			if (!topic?.joined) return;
			topic.joined = false;
			if (!document.hidden) arm(topic, fallbackMs);
		},
		changed(name: string, stamp: string) {
			const topic = topics.get(name);
			if (topic && !document.hidden) runAll(topic, stamp ? { stamp } : {});
		},
	};

	function runAll(topic: Topic, signal: LiveSignal) {
		for (const watch of [...topic.watches]) watch.run(signal);
	}

	function arm(topic: Topic, ms: number) {
		clearTimeout(topic.timer);
		topic.timer = setTimeout(() => {
			runAll(topic, {});
			arm(topic, topic.joined ? safetyMs : fallbackMs);
			if (!listen) sync();
		}, ms);
	}

	/** Tells the transport what this tab listens to now. */
	function sync() {
		const wanted = document.hidden ? [] : [...topics.keys()];
		if (listen) return listen(wanted);
		if (noPush || loading || wanted.length === 0) return;
		if (typeof options.transport !== "function") {
			listen = options.transport.connect(events);
			return listen(wanted);
		}
		loading = true;
		options
			.transport()
			.then(
				(transport) => {
					if (transport) listen = transport.connect(events);
					else noPush = true;
				},
				() => {} // asked again on the next timer
			)
			.finally(() => {
				loading = false;
				if (listen) sync();
			});
	}

	function onVisibility() {
		for (const topic of topics.values()) {
			topic.joined = false;
			clearTimeout(topic.timer);
			if (!document.hidden) arm(topic, SETTLE_MS);
		}
		sync();
	}

	return {
		watch(name, onChange) {
			if (typeof document === "undefined") return () => {};
			if (topics.size === 0) document.addEventListener("visibilitychange", onVisibility);
			let topic = topics.get(name);
			const isNew = !topic;
			if (!topic) topics.set(name, (topic = { watches: new Set(), joined: false }));
			const watch = makeWatch(onChange);
			topic.watches.add(watch);
			if (isNew) {
				if (!document.hidden) arm(topic, SETTLE_MS);
				sync();
			} else if (topic.joined) {
				watch.run({});
			}
			return () => {
				watch.stop();
				if (!topic.watches.delete(watch) || topic.watches.size > 0) return;
				clearTimeout(topic.timer);
				topics.delete(name);
				if (topics.size === 0) document.removeEventListener("visibilitychange", onVisibility);
				sync();
			};
		},
	};
}

/** Folds signals: runs never overlap, start at least FOLD_MS apart, and the last one is kept. */
function makeWatch(onChange: (signal: LiveSignal) => unknown): Watch {
	let waiting: LiveSignal | null = null;
	let busy = false;
	let stopped = false;
	let hung: ReturnType<typeof setTimeout> | undefined;

	function run(signal: LiveSignal) {
		if (stopped) return;
		if (busy) {
			waiting = signal;
			return;
		}
		busy = true;
		const pause = new Promise((done) => setTimeout(done, FOLD_MS));
		const read = new Promise<void>((done) => {
			hung = setTimeout(done, HUNG_MS);
			// In a promise, so that a throw is caught like a rejection.
			Promise.resolve()
				.then(() => (stopped ? undefined : onChange(signal)))
				.catch((error) => console.error("live: onChange failed", error))
				.finally(done);
		});
		void Promise.all([pause, read]).then(() => {
			clearTimeout(hung);
			busy = false;
			const next = waiting;
			waiting = null;
			if (next) run(next);
		});
	}

	return {
		run,
		stop() {
			stopped = true;
			waiting = null;
			clearTimeout(hung);
		},
	};
}
