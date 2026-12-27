import { execFileSync } from "node:child_process";
/**
 * The day the site's published content last changed, `YYYY-MM-DD` in UTC, from git history: the footer's
 * Updated date. Never the build's own day, and moving a file changes nothing. Node only: call it where the
 * site builds (`+layout.server.js` or `vite.config.js`).
 *
 * `published` are the paths of what the site publishes, such as `["src", "static"]`. Each must hold a
 * tracked file; git's own pathspecs work, so `":!src/lib/generated.js"` leaves one out.
 *
 * It throws when git can't give a day, which fails the build. Cloudflare Pages clones one commit only, so
 * a shallow clone gets the rest of its history from `repo` first, the repository's public address
 * (default: the clone's own `origin`).
 */
export function siteUpdated(published, { cwd = process.cwd(), repo = "origin" } = {}) {
    const git = (...args) => execFileSync("git", args, { cwd, encoding: "utf8", env: { ...process.env, TZ: "UTC" } }).trim();
    const shallow = () => git("rev-parse", "--is-shallow-repository") !== "false";
    const paths = published.filter((path) => !/^:[!^(]/.test(path));
    if (paths.length === 0)
        throw new Error("siteUpdated: name the published paths");
    for (const path of paths)
        if (!git("ls-files", "--", path))
            throw new Error(`siteUpdated: git tracks nothing at ${path}`);
    if (shallow())
        git("fetch", "--quiet", "--unshallow", repo, git("rev-parse", "HEAD"));
    if (shallow())
        throw new Error("siteUpdated: the Updated date needs the full git history");
    // An exact rename (R100) is left out by the filter.
    const day = git("log", "-1", "-M100%", "--diff-filter=AMD", "--date=format-local:%Y-%m-%d", "--format=%cd", "--", ...published);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day))
        throw new Error(`siteUpdated: git has no date for ${published.join(", ")}`);
    return day;
}
