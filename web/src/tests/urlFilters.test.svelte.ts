import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { UrlFilters } from "../lib/components/url-filters/index.js";
import { calls, land } from "./stubs/app-navigation.js";
import { page } from "./stubs/app-state.svelte.js";
import UrlFiltersFixture from "./UrlFiltersFixture.svelte";

type F = UrlFilters<{ q: string; days: string; sort: string }>;
let app: Record<string, unknown> | undefined;
let f!: F;

function start(href: string) {
	page.url = new URL(href);
	calls.length = 0;
	app = mount(UrlFiltersFixture, { target: document.body, props: { expose: (x: F) => (f = x) } });
	flushSync();
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	vi.useRealTimers();
});

describe("urlFilters", () => {
	it("reads the URL once, and writes changes debounced with replaceState, keepFocus and noScroll", () => {
		start("http://localhost/skills?days=7&project=p1#top");
		expect(f.values).toEqual({ q: "", days: "7", sort: "loads:desc" });
		expect(f.changed()).toBe(1);
		f.values.q = "g";
		flushSync();
		f.values.q = "gi";
		flushSync();
		vi.advanceTimersByTime(249);
		expect(calls).toHaveLength(0);
		vi.advanceTimersByTime(1);
		expect(calls).toEqual([
			{ href: "/skills?days=7&project=p1&q=gi#top", opts: { replaceState: true, keepFocus: true, noScroll: true } },
		]);
	});

	it("does not write when the URL already says it", () => {
		start("http://localhost/skills?days=7");
		vi.advanceTimersByTime(500);
		expect(calls).toHaveLength(0);
	});

	it("never lets its own write in flight overwrite newer typing", () => {
		start("http://localhost/skills");
		f.values.q = "a";
		flushSync();
		vi.advanceTimersByTime(250);
		f.values.q = "ab";
		flushSync();
		vi.advanceTimersByTime(250);
		f.values.q = "abc";
		flushSync();
		land(calls[0]!.href);
		flushSync();
		expect(f.values.q).toBe("abc");
		land(calls[1]!.href);
		flushSync();
		expect(f.values.q).toBe("abc");
	});

	it("follows the URL when it changes for another reason (back, a link)", () => {
		start("http://localhost/skills?q=old");
		land("/skills?days=90");
		flushSync();
		expect(f.values).toEqual({ q: "", days: "90", sort: "loads:desc" });
		vi.advanceTimersByTime(500);
		expect(calls).toHaveLength(0);
	});

	it("resets keys to their defaults and counts changes", () => {
		start("http://localhost/skills?q=x&days=7&sort=name%3Aasc");
		expect(f.changed(["q", "days"])).toBe(2);
		f.reset(["q"]);
		expect(f.values.q).toBe("");
		expect(f.changed()).toBe(2);
		f.reset();
		expect(f.changed()).toBe(0);
	});
});
