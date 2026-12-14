// The kit's own release notes (DD 7hvd): each package keeps a changelog in the kit's one format,
// and the version web/package.json names has its entry, so the tag workflow finds its notes.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { parseChangelog } from "../lib/components/release-notes/index.js";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

describe("kit changelogs", () => {
	it.each([
		["web", "../../CHANGELOG.md"],
		["server", "../../../server/CHANGELOG.md"],
		["server/llm", "../../../server/llm/CHANGELOG.md"],
	])("%s parses", (_, path) => {
		expect(parseChangelog(read(path)).length).toBeGreaterThan(0);
	});

	it("has an entry for web/package.json's version", () => {
		const { version } = JSON.parse(read("../../package.json")) as {
			version: string;
		};
		expect(parseChangelog(read("../../CHANGELOG.md")).map((r) => r.version)).toContain(version);
	});
});
