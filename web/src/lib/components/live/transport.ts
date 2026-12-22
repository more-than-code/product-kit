/** What a transport tells the page. A topic is live between `joined` and `lost`. */
export type TransportEvents = {
	/** Signals for `topic` arrive from now on. Called again after a reconnect. */
	joined(topic: string): void;
	/** Signals for `topic` may be missed from now on. The transport keeps trying by itself. */
	lost(topic: string): void;
	changed(topic: string, stamp: string): void;
};

/** How signals reach the page: `sseTransport`, or `supabaseTransport` from `/live-supabase`. */
export type LiveTransport = {
	/** Returns the function that sets the topics to listen to; an empty list hangs up. */
	connect(events: TransportEvents): (topics: readonly string[]) => void;
};
