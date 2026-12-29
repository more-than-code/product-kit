import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { videoCountScript } from "../lib/player.js";

type Part = [start: number, end: number];
const count = vi.fn();
const page = window as Window & { goatcounter?: object };
let video: HTMLVideoElement;
const names = () => count.mock.calls.map(([event]) => event.path);

/** jsdom plays nothing: the browser's record of the parts it played is given here. */
function played(...parts: Part[]) {
	Object.defineProperty(video, "played", { configurable: true, value: { length: parts.length, start: (i: number) => parts[i][0], end: (i: number) => parts[i][1] } });
	video.dispatchEvent(new Event("timeupdate"));
}

/** Runs the file as a site serves it, in the frame's own global scope: a name from the module would fail there. */
async function open(duration = 60) {
	document.body.innerHTML = "<iframe></iframe>";
	const frame = document.querySelector("iframe")!.contentWindow as Window & typeof globalThis;
	frame.document.body.innerHTML = "<video></video>";
	video = frame.document.querySelector("video")!;
	Object.defineProperty(video, "duration", { value: duration });
	const response = videoCountScript();
	expect(response.headers.get("content-type")).toBe("text/javascript");
	new Function("document", "frameElement", await response.text())(frame.document, frame.frameElement);
}

beforeEach(() => {
	page.goatcounter = { count };
	return open();
});
afterEach(() => {
	document.body.innerHTML = "";
	count.mockClear();
});

test("counts the start, each step once and the end, with a fixed name and no referrer", () => {
	for (let second = 0; second <= 60; second += 0.25) played([0, second]);
	expect(names()).toEqual(["video-play", "video-3s", "video-10s", "video-20s", "video-30s", "video-45s", "video-end"]);
	expect(count).toHaveBeenCalledWith({ event: true, path: "video-10s", title: "Video: watched 10 seconds", referrer: "" });
});

test("a film that never plays counts nothing", () => {
	played();
	played([0, 0]);
	expect(count).not.toHaveBeenCalled();
});

test("a part skipped is not watched, even when the film reaches its end", () => {
	played([0, 4], [55, 60]);
	expect(names()).toEqual(["video-play", "video-3s"]);
	played([0, 5.5], [55, 60]);
	expect(names()).toEqual(["video-play", "video-3s", "video-10s"]);
});

test("a film shorter than the steps still has an end", async () => {
	await open(25);
	played([0, 24.2]);
	expect(names()).toEqual(["video-play", "video-3s", "video-10s", "video-20s", "video-end"]);
});

test("a counter that loads late gets what was watched before it; without one nothing breaks", () => {
	page.goatcounter = undefined;
	played([0, 5]);
	page.goatcounter = {}; // GoatCounter's script makes the object before it has the function
	played([0, 6]);
	page.goatcounter = { count };
	played([0, 7]);
	expect(names()).toEqual(["video-play", "video-3s"]);
});

test("a counter that fails is not asked for the same step again", () => {
	const failed = vi.fn((event: Event) => event.preventDefault());
	video.ownerDocument.defaultView!.addEventListener("error", failed);
	window.addEventListener("error", failed);
	count.mockImplementationOnce(() => {
		throw new Error("no storage");
	});
	played([0, 1]);
	played([0, 2]);
	window.removeEventListener("error", failed);
	expect(names()).toEqual(["video-play"]);
});

test("does nothing on a page that is open on its own", async () => {
	const text = await videoCountScript().text();
	document.body.innerHTML = "<video></video>";
	video = document.querySelector("video")!;
	new Function(text)();
	played([0, 60]);
	expect(count).not.toHaveBeenCalled();
});
