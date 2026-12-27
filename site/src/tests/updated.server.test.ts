import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, expect, test } from "vitest";
import { siteUpdated } from "../lib/updated.js";

const root = mkdtempSync(join(tmpdir(), "kit-site-updated-"));
const repo = join(root, "repo");
const git = (cwd: string, args: string[], date = "2026-01-01T00:00:00Z") =>
	execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", ...args], {
		cwd,
		stdio: "pipe",
		env: { ...process.env, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date },
	});
const commit = (date: string) => {
	git(repo, ["add", "-A"]);
	git(repo, ["commit", "-m", "x"], date);
};

beforeAll(() => {
	mkdirSync(join(repo, "src"), { recursive: true });
	git(repo, ["init", "-q"]);
	writeFileSync(join(repo, "src/page.txt"), "one\n");
	commit("2026-03-01T12:00:00Z");
	// Late on 4 March in New York is 5 March in UTC.
	writeFileSync(join(repo, "src/page.txt"), "two\n");
	commit("2026-03-04T22:00:00-05:00");
	git(repo, ["mv", "src/page.txt", "src/moved.txt"]);
	commit("2026-03-10T12:00:00Z");
	mkdirSync(join(repo, "static"));
	const lines = Array.from({ length: 20 }, (_, i) => `line ${i}\n`);
	writeFileSync(join(repo, "static/old.txt"), lines.join(""));
	commit("2026-03-11T12:00:00Z");
	git(repo, ["mv", "static/old.txt", "static/new.txt"]);
	writeFileSync(join(repo, "static/new.txt"), lines.join("").replace("line 3\n", "changed\n"));
	commit("2026-03-12T12:00:00Z");
	writeFileSync(join(repo, "README.md"), "read me\n");
	writeFileSync(join(repo, "src/made.txt"), "made\n");
	commit("2026-03-20T12:00:00Z");
});
afterAll(() => rmSync(root, { recursive: true }));

test("the day of the last change to a published path, in UTC; a move, and other files, change nothing", () => {
	expect(siteUpdated(["src"], { cwd: repo })).toBe("2026-03-20");
	expect(siteUpdated(["src", ":!src/made.txt"], { cwd: repo })).toBe("2026-03-05");
});

test("a file moved and changed in one commit counts as changed", () => {
	expect(siteUpdated(["static"], { cwd: repo })).toBe("2026-03-12");
});

test("a shallow clone gets its history first", () => {
	const url = `file://${repo}`;
	for (const [name, options] of [["origin", {}], ["given", { repo: url }]] as const) {
		const clone = join(root, name);
		git(root, ["clone", "-q", "--depth", "1", url, clone]);
		expect(siteUpdated(["src", ":!src/made.txt"], { cwd: clone, ...options })).toBe("2026-03-05");
	}
});

test("it fails rather than guess", () => {
	expect(() => siteUpdated([], { cwd: repo })).toThrow(/name the published paths/);
	expect(() => siteUpdated(["src", "public"], { cwd: repo })).toThrow(/git tracks nothing at public/);
	expect(() => siteUpdated(["src"], { cwd: root })).toThrow();
});
