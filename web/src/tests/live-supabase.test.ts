// @vitest-environment node
import type { AddressInfo } from "node:net";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { WebSocketServer, type WebSocket as Socket } from "ws";
import { supabaseTransport } from "../lib/components/live-supabase/index.js";

// A stand-in for Supabase Realtime that speaks protocol 2.0.0 as its guide describes it
// (https://supabase.com/docs/guides/realtime/protocol); the page's side is the official client.
type Frame = [string | null, string | null, string, string, Record<string, unknown>];
let server: WebSocketServer;
let sockets: Set<Socket>;
let joins: Frame[];
let paths: string[];
let refuse: boolean;

beforeEach(async () => {
	sockets = new Set();
	joins = [];
	paths = [];
	refuse = false;
	server = new WebSocketServer({ port: 0, host: "127.0.0.1" });
	await new Promise((done) => server.once("listening", done));
	server.on("connection", (socket, request) => {
		sockets.add(socket);
		paths.push(request.url!);
		socket.on("close", () => sockets.delete(socket));
		socket.on("message", (raw) => {
			const frame = JSON.parse(String(raw)) as Frame;
			const [joinRef, ref, topic, event] = frame;
			if (event === "phx_join") joins.push(frame);
			const status = event === "phx_join" && refuse ? "error" : "ok";
			const response = status === "error" ? { reason: "ChannelRateLimitReached: Too many channels" } : { postgres_changes: [] };
			socket.send(JSON.stringify([joinRef, ref, topic, "phx_reply", { status, response }]));
			if (event === "phx_leave") socket.send(JSON.stringify([joinRef, joinRef, topic, "phx_close", {}]));
		});
	});
});
afterEach(async () => {
	for (const socket of sockets) socket.terminate();
	await new Promise((done) => server.close(done));
});

function broadcast(topic: string, payload: unknown, event = "change") {
	for (const socket of sockets) {
		socket.send(JSON.stringify([null, null, `realtime:${topic}`, "broadcast", { event, type: "broadcast", payload }]));
	}
}

function connect() {
	const heard: string[] = [];
	const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/`;
	const listen = supabaseTransport({ url, key: "sb_publishable_x" }).connect({
		joined: (t) => heard.push(`joined ${t}`),
		lost: (t) => heard.push(`lost ${t}`),
		changed: (t, s) => heard.push(`changed ${t} ${s}`),
	});
	return { heard, listen };
}
const until = (check: () => void) => vi.waitFor(check, { timeout: 5_000, interval: 10 });

it("joins public channels on one socket and passes signals on", async () => {
	const { heard, listen } = connect();
	listen(["a", "b"]);
	await until(() => expect([...heard].sort()).toEqual(["joined a", "joined b"]));
	expect(paths).toHaveLength(1);
	expect(paths[0]).toMatch(/^\/realtime\/v1\/websocket\?.*apikey=sb_publishable_x/);
	expect(joins.map((j) => j[2])).toEqual(["realtime:a", "realtime:b"]);
	expect(joins[0][4].config).toMatchObject({ private: false, presence: { enabled: false } });
	heard.length = 0;
	broadcast("a", { stamp: "s1" });
	broadcast("a", { stamp: "s1" }, "something-else");
	broadcast("b", {});
	await until(() => expect(heard).toEqual(["changed a s1", "changed b "]));
	listen([]);
	await until(() => expect(sockets.size).toBe(0));
	expect(heard).toHaveLength(2); // a hidden tab hears of no loss
});

it("joins again by itself after the socket drops", async () => {
	const { heard, listen } = connect();
	listen(["a"]);
	await until(() => expect(heard).toEqual(["joined a"]));
	for (const socket of sockets) socket.terminate();
	await until(() => expect(heard).toContain("lost a"));
	await until(() => expect(heard.at(-1)).toBe("joined a"));
	broadcast("a", { stamp: "s2" });
	await until(() => expect(heard.at(-1)).toBe("changed a s2"));
	listen([]);
});

it("says nothing is live when a join is refused", async () => {
	refuse = true;
	const { heard, listen } = connect();
	listen(["a"]);
	await until(() => expect(heard).toContain("lost a"));
	expect(heard).not.toContain("joined a");
	refuse = false;
	await until(() => expect(heard.at(-1)).toBe("joined a"));
	listen([]);
});

it("can leave and join the same topic at once, alone or beside another", async () => {
	const { heard, listen } = connect();
	listen(["a", "b"]);
	await until(() => expect(heard).toHaveLength(2));
	heard.length = 0;
	listen(["b"]);
	listen(["a", "b"]);
	await until(() => expect(heard).toEqual(["joined a"]));
	heard.length = 0;
	listen([]);
	listen(["a"]);
	await until(() => expect(heard).toEqual(["joined a"]));
	await until(() => expect(sockets.size).toBe(1));
	broadcast("a", { stamp: "s3" });
	await until(() => expect(heard).toEqual(["joined a", "changed a s3"]));
	listen([]);
});

it("refuses a secret key", () => {
	expect(() => supabaseTransport({ url: "https://x.supabase.co", key: "sb_secret_x" })).toThrow(/secret/);
});
