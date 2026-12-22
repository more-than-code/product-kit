import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createLive, sseTransport, type LiveTransport, type TransportEvents } from "../lib/components/live/index.js";

let hidden = false;
function show(visible: boolean) {
	hidden = !visible;
	document.dispatchEvent(new Event("visibilitychange"));
}

beforeEach(() => {
	hidden = false;
	vi.useFakeTimers();
	vi.spyOn(document, "hidden", "get").mockImplementation(() => hidden);
});
afterEach(() => {
	vi.useRealTimers();
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

/** A transport that records what it was asked for; the test says what it hears. */
function fakeTransport() {
	const asked: string[][] = [];
	let events!: TransportEvents;
	const transport: LiveTransport = {
		connect(e) {
			events = e;
			return (topics) => void asked.push([...topics]);
		},
	};
	return { transport, asked, last: () => asked.at(-1), get events() { return events; } };
}

describe("createLive", () => {
	it("reads on connecting and on each signal, with its stamp", async () => {
		const t = fakeTransport();
		const read = vi.fn();
		const stop = createLive({ transport: t.transport }).watch("a", read);
		expect(t.last()).toEqual(["a"]);
		expect(read).not.toHaveBeenCalled();
		t.events.joined("a");
		await pass(500);
		expect(read.mock.calls).toEqual([[{}]]);
		t.events.changed("a", "s1");
		t.events.changed("other", "s1");
		await pass(500);
		expect(read.mock.calls).toEqual([[{}], [{ stamp: "s1" }]]);
		stop();
		expect(t.last()).toEqual([]);
		t.events.changed("a", "s2");
		await pass(600_000);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("folds a burst: at once, then the last one 500 ms later", async () => {
		const t = fakeTransport();
		const read = vi.fn();
		createLive({ transport: t.transport }).watch("a", read);
		for (let i = 1; i <= 20; i++) t.events.changed("a", `s${i}`);
		await pass(1);
		expect(read.mock.calls).toEqual([[{ stamp: "s1" }]]);
		await pass(500);
		expect(read.mock.calls).toEqual([[{ stamp: "s1" }], [{ stamp: "s20" }]]);
	});

	it("never overlaps two reads, and a hung one stops counting after 30 s", async () => {
		const t = fakeTransport();
		let finish!: () => void;
		const read = vi.fn(() => new Promise<void>((done) => (finish = done)));
		createLive({ transport: t.transport }).watch("a", read);
		t.events.joined("a");
		t.events.changed("a", "s1");
		await pass(5_000);
		expect(read).toHaveBeenCalledTimes(1);
		finish();
		await pass(1);
		expect(read).toHaveBeenCalledTimes(2);
		t.events.changed("a", "s2");
		await pass(30_001);
		expect(read).toHaveBeenCalledTimes(3);
	});

	it("goes on after a read that throws or rejects", async () => {
		const log = vi.spyOn(console, "error").mockImplementation(() => {});
		const t = fakeTransport();
		const read = vi.fn().mockImplementationOnce(() => { throw new Error("x"); }).mockRejectedValueOnce(new Error("y"));
		createLive({ transport: t.transport }).watch("a", read);
		for (const s of ["1", "2", "3"]) {
			t.events.changed("a", s);
			await pass(500);
		}
		expect(read).toHaveBeenCalledTimes(3);
		expect(log).toHaveBeenCalledTimes(2);
	});

	it("reads on a timer while it has no connection, and rarely while it has one", async () => {
		const t = fakeTransport();
		const read = vi.fn();
		createLive({ transport: t.transport }).watch("a", read);
		await pass(2_001); // no connection in time
		expect(read).toHaveBeenCalledTimes(1);
		await pass(60_000);
		expect(read).toHaveBeenCalledTimes(2);
		t.events.joined("a");
		await pass(299_000);
		expect(read).toHaveBeenCalledTimes(3);
		await pass(1_001);
		expect(read).toHaveBeenCalledTimes(4);
		t.events.lost("a");
		await pass(60_001);
		expect(read).toHaveBeenCalledTimes(5);
	});

	it("hangs up while hidden, and connects and reads once when shown", async () => {
		const t = fakeTransport();
		const read = vi.fn();
		createLive({ transport: t.transport }).watch("a", read);
		t.events.joined("a");
		await pass(500);
		show(false);
		expect(t.last()).toEqual([]);
		t.events.changed("a", "late");
		await pass(3_600_000);
		expect(read).toHaveBeenCalledTimes(1);
		show(true);
		expect(t.last()).toEqual(["a"]);
		t.events.joined("a");
		await pass(10_000);
		expect(read).toHaveBeenCalledTimes(2);
	});

	it("opened in a hidden tab, waits until it is shown", async () => {
		const t = fakeTransport();
		const read = vi.fn();
		hidden = true;
		createLive({ transport: t.transport }).watch("a", read);
		await pass(600_000);
		expect(read).not.toHaveBeenCalled();
		show(true);
		expect(t.last()).toEqual(["a"]);
		await pass(2_001);
		expect(read).toHaveBeenCalledTimes(1);
	});

	it("shares one topic between watches until the last one stops", async () => {
		const t = fakeTransport();
		const live = createLive({ transport: t.transport });
		const one = vi.fn();
		const two = vi.fn();
		const stopOne = live.watch("a", one);
		t.events.joined("a");
		const stopTwo = live.watch("a", two); // joined already: reads now
		await pass(1);
		expect([one, two].map((f) => f.mock.calls.length)).toEqual([1, 1]);
		stopOne();
		stopOne();
		expect(t.last()).toEqual(["a"]);
		stopTwo();
		expect(t.last()).toEqual([]);
	});

	it("loads the transport on the first watch, asks again after a failure, and takes null as no push", async () => {
		const t = fakeTransport();
		const load = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValue(t.transport);
		const live = createLive({ transport: load });
		expect(load).not.toHaveBeenCalled();
		const read = vi.fn();
		live.watch("a", read);
		await pass(1);
		expect(t.asked).toEqual([]);
		await pass(2_000); // the timer reads, and asks again
		expect(read).toHaveBeenCalledTimes(1);
		expect(t.last()).toEqual(["a"]);

		const none = vi.fn().mockResolvedValue(null);
		const timed = vi.fn();
		createLive({ transport: none }).watch("a", timed);
		await pass(62_002);
		expect(timed).toHaveBeenCalledTimes(2);
		expect(none).toHaveBeenCalledTimes(1);
	});
});

class FakeEventSource extends EventTarget {
	static all: FakeEventSource[] = [];
	onerror: (() => void) | null = null;
	closed = false;
	constructor(readonly url: string) {
		super();
		FakeEventSource.all.push(this);
	}
	close() {
		this.closed = true;
	}
	hear(type: string, data: unknown = {}) {
		this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data) }));
	}
}

describe("sseTransport", () => {
	const heard: string[] = [];
	const events: TransportEvents = {
		joined: (t) => heard.push(`joined ${t}`),
		lost: (t) => heard.push(`lost ${t}`),
		changed: (t, s) => heard.push(`changed ${t} ${s}`),
	};
	const open = () => FakeEventSource.all.filter((s) => !s.closed);

	beforeEach(() => {
		heard.length = 0;
		FakeEventSource.all = [];
		vi.stubGlobal("EventSource", FakeEventSource);
		vi.spyOn(Math, "random").mockReturnValue(0.5); // waits are exactly the listed ones
	});

	it("opens one stream for all topics and passes on what the server says", async () => {
		const listen = sseTransport("/api/live").connect(events);
		listen(["b:1"]);
		listen(["b:1", "a&1"]);
		await pass(0);
		expect(FakeEventSource.all.map((s) => s.url)).toEqual(["/api/live?topic=a%261&topic=b%3A1"]);
		const [stream] = open();
		stream.hear("ready", { topics: ["b:1"] }); // a&1 was refused
		stream.hear("change", { topic: "b:1", stamp: "s" });
		expect(heard).toEqual(["joined b:1", "changed b:1 s"]);
		listen(["a&1", "b:1"]); // the same set
		await pass(0);
		expect(FakeEventSource.all).toHaveLength(1);
		listen([]);
		expect(open()).toHaveLength(0);
		expect(heard.at(-1)).toBe("lost b:1");
		await pass(600_000);
		expect(FakeEventSource.all).toHaveLength(1);
	});

	it("tries again with longer waits, and starts over after a healthy stream", async () => {
		const listen = sseTransport("/api/live").connect(events);
		listen(["a"]);
		await pass(0);
		for (const wait of [1_000, 2_000, 5_000, 10_000, 30_000, 300_000, 300_000]) {
			const count = FakeEventSource.all.length;
			open()[0].onerror!();
			expect(open()).toHaveLength(0);
			await pass(wait - 1);
			expect(FakeEventSource.all).toHaveLength(count);
			await pass(1);
			expect(FakeEventSource.all).toHaveLength(count + 1);
		}
		open()[0].hear("ready", { topics: ["a"] });
		await pass(5_000);
		open()[0].onerror!();
		expect(heard).toEqual(["joined a", "lost a"]);
		await pass(1_000);
		expect(open()).toHaveLength(1);
	});

	it("gives up on a stream that is silent for 60 s", async () => {
		const listen = sseTransport("/api/live").connect(events);
		listen(["a"]);
		await pass(0);
		const [stream] = open();
		stream.hear("ready", { topics: ["a"] });
		await pass(50_000);
		stream.hear("ping");
		await pass(50_000);
		expect(stream.closed).toBe(false);
		await pass(10_000);
		expect(stream.closed).toBe(true);
		await pass(1_000);
		expect(open()).toHaveLength(1);
		listen([]);
	});
});
