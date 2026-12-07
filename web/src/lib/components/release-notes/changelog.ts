/**
 * Release notes in the kit's one changelog format (the same rules as the Go package
 * `server/release`): an optional `# ` title and prose, then releases newest first, each
 * `## vX.Y.Z — YYYY-MM-DD` (stored as `X.Y.Z`) or `## name — YYYY-MM-DD` (a lower-case release
 * name), with `## Unreleased` allowed first and undated, and one `- ` line per change. Inline
 * `` `code` `` is the only markup; `inlineParts` splits it for display, so no Markdown library
 * and no raw HTML. A file that does not fit throws, naming the line: parse it in a test.
 */

export const UNRELEASED = "unreleased";

export type Release = {
	/** `X.Y.Z`, a release name such as `release-2026-12-06c`, or `unreleased`. */
	version: string;
	/** `YYYY-MM-DD`; absent for Unreleased. */
	date?: string;
	/** As written, backticks included. */
	changes: string[];
};

export type ChangePart = { code: boolean; text: string };

const PART = "(0|[1-9]\\d{0,8})";
const SEMVER = new RegExp(`^${PART}\\.${PART}\\.${PART}$`);
const NAME = /^[a-z][a-z0-9.-]{0,63}$/;
const HEADING = /^## (\S+) — (\d{4}-\d{2}-\d{2})$/;
const BULLET = /^- (\S.*)$/;

function semver(v: string): [number, number, number] | null {
	const m = SEMVER.exec(v);
	return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

function compare(a: readonly number[], b: readonly number[]): number {
	for (let i = 0; i < 3; i++) if (a[i] !== b[i]) return a[i] < b[i] ? -1 : 1;
	return 0;
}

function validDate(d: string): boolean {
	const t = new Date(`${d}T00:00:00Z`);
	return !Number.isNaN(t.getTime()) && t.toISOString().slice(0, 10) === d;
}

function label(s: string): string | null {
	if (s.startsWith("v")) return semver(s.slice(1)) ? s.slice(1) : null;
	if (semver(s) || !NAME.test(s) || s === UNRELEASED) return null;
	return s;
}

/** True when the release is named by a semantic version. */
export function isSemver(version: string): boolean {
	return semver(version) !== null;
}

/** The release's name as shown: `v0.2.56`, `release-2026-12-06c` or `Unreleased`. */
export function releaseTitle(version: string): string {
	if (version === UNRELEASED) return "Unreleased";
	return isSemver(version) ? `v${version}` : version;
}

/** The page's id for a release, for links such as a bell row's: `v0.2.56`, `release-…`, `unreleased`. */
export function releaseAnchor(version: string): string {
	return isSemver(version) ? `v${version}` : version;
}

/** Parses one changelog. Throws an Error naming the line that does not fit. */
export function parseChangelog(text: string): Release[] {
	const out: Release[] = [];
	const seen = new Set<string>();
	let lastSemver: [number, number, number] | null = null;
	let lastDate = "";
	const fail = (n: number, why: string): never => {
		throw new Error(`line ${n}: ${why}`);
	};
	const endRelease = (n?: number) => {
		const last = out[out.length - 1];
		if (last && last.changes.length === 0) {
			const why = `${releaseTitle(last.version)} has no changes`;
			if (n === undefined) throw new Error(why);
			fail(n, why);
		}
	};
	text.split(/\r?\n/).forEach((raw, i) => {
		const n = i + 1;
		const line = raw.replace(/[ \t]+$/, "");
		if (line === "") return;
		if (line === "## Unreleased") {
			if (out.length > 0) fail(n, "Unreleased may only be the first release");
			out.push({ version: UNRELEASED, changes: [] });
			return;
		}
		if (line.startsWith("## ")) {
			const m = HEADING.exec(line);
			if (!m) return fail(n, 'a release heading is "## vX.Y.Z — YYYY-MM-DD", "## name — YYYY-MM-DD" or "## Unreleased"');
			const v = label(m[1]);
			if (v === null) return fail(n, `"${m[1]}" is neither vX.Y.Z nor a lower-case release name`);
			if (!validDate(m[2])) fail(n, "bad date");
			endRelease(n);
			if (seen.has(v)) fail(n, `${m[1]} appears twice`);
			if (lastDate !== "" && m[2] > lastDate) fail(n, "releases must be newest first (date)");
			const sv = semver(v);
			if (sv) {
				if (lastSemver && compare(sv, lastSemver) >= 0) fail(n, "releases must be newest first (version)");
				lastSemver = sv;
			}
			seen.add(v);
			lastDate = m[2];
			out.push({ version: v, date: m[2], changes: [] });
			return;
		}
		if (line.startsWith("-")) {
			const m = BULLET.exec(line);
			if (!m || out.length === 0) return fail(n, 'a change is "- text" under a release heading');
			out[out.length - 1].changes.push(m[1]);
			return;
		}
		if (out.length === 0 && (line.startsWith("# ") || !line.startsWith("#"))) return;
		fail(n, 'only "- " changes may follow a release heading');
	});
	if (out.length === 0) throw new Error("no releases");
	endRelease();
	return out;
}

/**
 * Parses the same notes in several languages (`{ en: text, ja: text }`). Every language must list
 * the releases of `base` with the same dates, in the same order; the number of changes may differ.
 */
export function parseChangelogSet(texts: Record<string, string>, base: string): Record<string, Release[]> {
	if (!(base in texts)) throw new Error(`no ${base} changelog`);
	const out: Record<string, Release[]> = {};
	for (const [lang, text] of Object.entries(texts)) {
		try {
			out[lang] = parseChangelog(text);
		} catch (e) {
			throw new Error(`${lang}: ${(e as Error).message}`);
		}
	}
	const want = out[base];
	for (const [lang, rs] of Object.entries(out)) {
		if (rs.length !== want.length) throw new Error(`${lang}: ${rs.length} releases, ${base} has ${want.length}`);
		rs.forEach((r, i) => {
			if (r.version !== want[i].version || r.date !== want[i].date) {
				throw new Error(`${lang}: release ${i + 1} is ${releaseTitle(r.version)} ${r.date ?? ""}, ${base} has ${releaseTitle(want[i].version)} ${want[i].date ?? ""}`);
			}
		});
	}
	return out;
}

/** The newest release, skipping Unreleased; null when nothing is released. */
export function latestRelease(releases: readonly Release[]): Release | null {
	return releases.find((r) => r.version !== UNRELEASED) ?? null;
}

/**
 * Whether a person who last opened the notes at `seen` (null or "" for never) has a newer release
 * to read. A seen version not in the notes counts as unseen, unless both are semantic versions and
 * `seen` is the newer. Where `seen` is kept (the browser, the account) is the product's.
 */
export function isUnseen(seen: string | null | undefined, releases: readonly Release[]): boolean {
	const latest = latestRelease(releases);
	if (!latest || seen === latest.version) return false;
	const a = seen ? semver(seen) : null;
	const b = semver(latest.version);
	if (a && b && compare(a, b) > 0) return false;
	return true;
}

/** Splits a change on backticks into text and code parts; an unmatched backtick stays as text. */
export function inlineParts(text: string): ChangePart[] {
	const parts: ChangePart[] = [];
	let rest = text;
	while (rest.length > 0) {
		const open = rest.indexOf("`");
		const close = open === -1 ? -1 : rest.indexOf("`", open + 1);
		if (open === -1 || close === -1) {
			parts.push({ code: false, text: rest });
			break;
		}
		if (open > 0) parts.push({ code: false, text: rest.slice(0, open) });
		if (close > open + 1) parts.push({ code: true, text: rest.slice(open + 1, close) });
		rest = rest.slice(close + 1);
	}
	return parts;
}
