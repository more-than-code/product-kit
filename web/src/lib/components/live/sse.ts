import type { LiveTransport } from "./transport.js";

/** The Hub sends something at least every 30 s; silence this long means the connection is dead. */
const SILENT_MS = 60_000;
/** The last one repeats: a page whose session ended would otherwise ask twice a minute for ever. */
const RETRY_MS = [1_000, 2_000, 5_000, 10_000, 30_000, 300_000];
/** A stream that lived this long was healthy: its end starts the retries over. */
const HEALTHY_MS = 5_000;

/**
 * Signals from the product's own server, over one `EventSource` to `server/live`'s `Hub`.
 * `url` is the Hub's route on the page's own origin, such as `/api/live`; the session cookie goes
 * with it. A topic the server refuses is never `joined`, so it stays on the timer.
 */
export function sseTransport(url: string): LiveTransport {
	return {
		connect(events) {
			let wanted: readonly string[] = [];
			let source: EventSource | null = null;
			let joined: string[] = [];
			let attempt = 0;
			let openedAt = 0;
			let retry: ReturnType<typeof setTimeout> | undefined;
			let silence: ReturnType<typeof setTimeout> | undefined;

			function hangUp() {
				clearTimeout(retry);
				clearTimeout(silence);
				source?.close();
				source = null;
				openedAt = 0;
				const were = joined;
				joined = [];
				for (const topic of were) events.lost(topic);
			}

			function failed() {
				if (openedAt && Date.now() - openedAt >= HEALTHY_MS) attempt = 0;
				const wait = RETRY_MS[Math.min(attempt, RETRY_MS.length - 1)];
				attempt += 1;
				hangUp();
				// Spread out, so that a restarted server does not get every page at once.
				retry = setTimeout(open, wait * (0.5 + Math.random()));
			}

			function heard() {
				clearTimeout(silence);
				silence = setTimeout(failed, SILENT_MS);
			}

			function open() {
				const query = wanted.map((topic) => `topic=${encodeURIComponent(topic)}`).join("&");
				const mine = new EventSource(`${url}?${query}`);
				source = mine;
				heard();
				// The browser's own retry gives up on a refusal (a restart's 503), so retrying is ours.
				mine.onerror = () => {
					if (source === mine) failed();
				};
				mine.addEventListener("ping", heard);
				mine.addEventListener("ready", (event) => {
					if (source !== mine) return;
					heard();
					openedAt = Date.now();
					joined = JSON.parse(event.data).topics;
					for (const topic of joined) events.joined(topic);
				});
				mine.addEventListener("change", (event) => {
					if (source !== mine) return;
					heard();
					const { topic, stamp } = JSON.parse(event.data);
					events.changed(topic, stamp);
				});
			}

			return (topics) => {
				const next = [...topics].sort();
				if (next.join("\n") === wanted.join("\n")) return;
				wanted = next;
				hangUp();
				attempt = 0;
				// After this turn, so that a page that starts several watches opens one stream.
				if (wanted.length > 0) retry = setTimeout(open, 0);
			};
		},
	};
}
