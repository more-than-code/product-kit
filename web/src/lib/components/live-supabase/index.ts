import { RealtimeClient, type RealtimeChannel } from "@supabase/realtime-js";
import type { LiveTransport } from "../live/transport.js";

/**
 * Signals through Supabase Realtime Broadcast, from `server/live`'s `Supabase` publisher.
 * `url` is the project's address (`https://<ref>.supabase.co`) and `key` its publishable key,
 * never a secret one. Topics must be the unguessable names `Topics.Name` makes, since anyone with
 * the key can join a public channel they can name.
 */
export function supabaseTransport({ url, key }: { url: string; key: string }): LiveTransport {
	if (key.startsWith("sb_secret_")) throw new Error("live: a page must never hold the secret key");
	const address = `${url.replace(/\/+$/, "")}/realtime/v1`;
	return {
		connect(events) {
			let wanted: readonly string[] = [];
			// Gone while nothing is wanted: an open socket counts toward the project's connections.
			let client: RealtimeClient | null = null;
			let channels = new Map<string, RealtimeChannel>();
			let leaving = new Set<string>();

			function join(client: RealtimeClient, topic: string) {
				const channel = client.channel(topic);
				channels.set(topic, channel);
				const current = () => channels.get(topic) === channel;
				channel
					.on("broadcast", { event: "change" }, (message) => {
						const stamp = message.payload?.stamp;
						if (current()) events.changed(topic, typeof stamp === "string" ? stamp : "");
					})
					// The client joins again by itself after an error, a timeout or a dropped socket.
					.subscribe((status) => {
						if (!current()) return;
						if (status === "SUBSCRIBED") events.joined(topic);
						else events.lost(topic);
					});
			}

			function leave(client: RealtimeClient, topic: string, channel: RealtimeChannel) {
				channels.delete(topic);
				const pending = leaving;
				pending.add(topic);
				void client.removeChannel(channel).finally(() => {
					channel.teardown();
					pending.delete(topic);
					if (pending === leaving) apply();
				});
			}

			function apply() {
				if (wanted.length === 0) {
					const old = client;
					client = null;
					channels = new Map();
					leaving = new Set();
					void old?.disconnect();
					return;
				}
				client ??= new RealtimeClient(address, { params: { apikey: key } });
				for (const [topic, channel] of channels) if (!wanted.includes(topic)) leave(client, topic, channel);
				for (const topic of wanted) {
					// Until the old channel has left, the client would hand it out again.
					if (!channels.has(topic) && !leaving.has(topic)) join(client, topic);
				}
			}

			return (topics) => {
				wanted = [...topics];
				apply();
			};
		},
	};
}
