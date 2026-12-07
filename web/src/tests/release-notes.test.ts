// Release notes in the kit's changelog format (DD l64h): the parser mirrors server/release.
import { mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import {
	ReleaseList,
	UNRELEASED,
	inlineParts,
	isUnseen,
	latestRelease,
	parseChangelog,
	parseChangelogSet,
	releaseAnchor,
	releaseTitle,
	type Release,
} from "../lib/components/release-notes/index.js";

const changelog =
	"# Changelog\n\nWhat changed in each release.\n\n" +
	"## Unreleased\n- New tool `request_upload`.\n\n" +
	"## v0.2.56 — 2026-12-06\n- The console works on a phone.\n- Run `install.sh enroll --approve`.\n\n" +
	"## release-2026-12-06c — 2026-12-06\n- Resolve takes the merged PR.\n\n" +
	"## v0.2.55 — 2026-12-05\n- Enrol a host.\n";

describe("parseChangelog", () => {
	it("reads versions, release names and Unreleased, newest first", () => {
		expect(parseChangelog(changelog.replace(/\n/g, "\r\n"))).toEqual([
			{ version: UNRELEASED, changes: ["New tool `request_upload`."] },
			{ version: "0.2.56", date: "2026-12-06", changes: ["The console works on a phone.", "Run `install.sh enroll --approve`."] },
			{ version: "release-2026-12-06c", date: "2026-12-06", changes: ["Resolve takes the merged PR."] },
			{ version: "0.2.55", date: "2026-12-05", changes: ["Enrol a host."] },
		]);
	});

	it.each([
		["empty", "# Changelog\n\nnothing yet\n"],
		["no changes", "## v1.0.0 — 2026-01-01\n"],
		["last has no changes", "## v1.0.1 — 2026-01-02\n- a\n## v1.0.0 — 2026-01-01\n"],
		["hyphen separator", "## v1.0.0 - 2026-01-01\n- a\n"],
		["bare semver", "## 1.0.0 — 2026-01-01\n- a\n"],
		["leading zero", "## v1.01.0 — 2026-01-01\n- a\n"],
		["upper-case name", "## Release-1 — 2026-01-01\n- a\n"],
		["v-name", "## v2 — 2026-01-01\n- a\n"],
		["name unreleased", "## unreleased — 2026-01-01\n- a\n"],
		["bad date", "## v1.0.0 — 2026-02-30\n- a\n"],
		["no date", "## v1.0.0\n- a\n"],
		["unreleased not first", "## v1.0.0 — 2026-01-01\n- a\n## Unreleased\n- b\n"],
		["version goes up", "## v1.0.0 — 2026-01-02\n- a\n## v1.0.1 — 2026-01-01\n- b\n"],
		["same version", "## v1.0.0 — 2026-01-02\n- a\n## v1.0.0 — 2026-01-01\n- b\n"],
		["date goes up", "## r-1 — 2026-01-01\n- a\n## r-0 — 2026-01-02\n- b\n"],
		["same name", "## r-1 — 2026-01-02\n- a\n## r-1 — 2026-01-01\n- b\n"],
		["bullet before", "- a\n## v1.0.0 — 2026-01-01\n- b\n"],
		["star bullet", "## v1.0.0 — 2026-01-01\n* a\n"],
		["empty bullet", "## v1.0.0 — 2026-01-01\n- \n"],
		["prose after heading", "## v1.0.0 — 2026-01-01\n- a\nmore text\n"],
		["sub-heading", "## v1.0.0 — 2026-01-01\n- a\n### Fixed\n- b\n"],
	])("refuses %s, as server/release does", (_name, text) => {
		expect(() => parseChangelog(text)).toThrow();
	});

	it("names the line that does not fit", () => {
		expect(() => parseChangelog("# T\n\n## v1.0.0 — 2026-01-01\n- a\nprose\n")).toThrow(/^line 5: /);
	});
});

describe("parseChangelogSet", () => {
	const en = "## v0.4.3 — 2026-12-07\n- Trouble spots.\n- Polish.\n## v0.4.2 — 2026-12-06\n- Practice.\n";
	const ja = "## v0.4.3 — 2026-12-07\n- 苦手ポイント。\n## v0.4.2 — 2026-12-06\n- 練習。\n";

	it("reads each language, with its own number of changes", () => {
		const set = parseChangelogSet({ en, ja }, "en");
		expect(set.en[0].changes).toHaveLength(2);
		expect(set.ja[0].changes).toEqual(["苦手ポイント。"]);
	});

	it.each([
		["missing release", "## v0.4.3 — 2026-12-07\n- a\n"],
		["other date", "## v0.4.3 — 2026-12-08\n- a\n## v0.4.2 — 2026-12-06\n- b\n"],
		["other version", "## v0.4.4 — 2026-12-07\n- a\n## v0.4.2 — 2026-12-06\n- b\n"],
		["does not parse", "## v0.4.3\n"],
	])("refuses a language with a %s, naming it", (_name, bad) => {
		expect(() => parseChangelogSet({ en, ja: bad }, "en")).toThrow(/^ja: /);
	});

	it("needs the base language", () => {
		expect(() => parseChangelogSet({ ja }, "en")).toThrow();
	});
});

describe("helpers", () => {
	const releases = parseChangelog(changelog);

	it("latestRelease skips Unreleased", () => {
		expect(latestRelease(releases)?.version).toBe("0.2.56");
		expect(latestRelease(parseChangelog("## Unreleased\n- a\n"))).toBeNull();
	});

	it("titles and anchors match the consoles' page ids", () => {
		expect(releases.map((r) => `${releaseTitle(r.version)}#${releaseAnchor(r.version)}`)).toEqual([
			"Unreleased#unreleased",
			"v0.2.56#v0.2.56",
			"release-2026-12-06c#release-2026-12-06c",
			"v0.2.55#v0.2.55",
		]);
	});

	it.each([
		[null, true],
		["", true],
		["0.2.56", false],
		["0.2.55", true],
		["release-2026-12-06c", true],
		["0.2.9", true],
		["0.3.0", false],
		[UNRELEASED, true],
	])("isUnseen(%s) is %s", (seen, want) => {
		expect(isUnseen(seen, releases)).toBe(want);
	});

	it("isUnseen is false with nothing released", () => {
		expect(isUnseen(null, parseChangelog("## Unreleased\n- a\n"))).toBe(false);
	});

	it("inlineParts splits code spans and keeps an unmatched backtick", () => {
		expect(inlineParts("Run `a` then `b`.")).toEqual([
			{ code: false, text: "Run " },
			{ code: true, text: "a" },
			{ code: false, text: " then " },
			{ code: true, text: "b" },
			{ code: false, text: "." },
		]);
		expect(inlineParts("a `b")).toEqual([{ code: false, text: "a `b" }]);
		expect(inlineParts("``")).toEqual([]);
	});
});

describe("ReleaseList", () => {
	let app: Record<string, unknown> | undefined;
	afterEach(() => {
		if (app) unmount(app);
		app = undefined;
		document.body.innerHTML = "";
	});

	it("renders one section per release with anchors, dates and code spans", () => {
		app = mount(ReleaseList, {
			target: document.body,
			props: { releases: parseChangelog(changelog), unreleasedLabel: "On dev, not released yet", formatDate: (d: string) => `on ${d}` },
		});
		const sections = [...document.querySelectorAll("section")];
		expect(sections.map((s) => s.id)).toEqual(["unreleased", "v0.2.56", "release-2026-12-06c", "v0.2.55"]);
		expect(sections[0].querySelector("h2")?.textContent?.trim()).toBe("On dev, not released yet");
		expect(sections[0].querySelector("time")).toBeNull();
		const h2 = sections[1].querySelector("h2")!;
		expect(sections[1].getAttribute("aria-labelledby")).toBe(h2.id);
		expect(h2.textContent).toContain("v0.2.56");
		expect(h2.querySelector("time")?.getAttribute("datetime")).toBe("2026-12-06");
		expect(h2.querySelector("time")?.textContent).toBe("on 2026-12-06");
		const items = sections[1].querySelectorAll("li");
		expect(items).toHaveLength(2);
		expect(items[1].querySelector("code")?.textContent).toBe("install.sh enroll --approve");
		expect(items[1].innerHTML).not.toContain("`");
	});

	it("shows text from a change as text, never as HTML", () => {
		const releases: Release[] = [{ version: "1.0.0", date: "2026-01-01", changes: ["<img src=x onerror=alert(1)> `<b>`"] }];
		app = mount(ReleaseList, { target: document.body, props: { releases } });
		expect(document.querySelector("img")).toBeNull();
		expect(document.querySelector("li code")?.textContent).toBe("<b>");
	});

	it("shows the empty text and uses tokens only", () => {
		app = mount(ReleaseList, { target: document.body, props: { releases: [], emptyText: "Nothing yet." } });
		expect(document.body.textContent?.trim()).toBe("Nothing yet.");
		expect(document.body.innerHTML).not.toMatch(/#[0-9a-f]{3,6}\b|rgb\(|-(red|blue|gray|zinc)-\d/);
	});
});
