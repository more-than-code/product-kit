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
export declare function siteUpdated(published: readonly string[], { cwd, repo }?: {
    cwd?: string;
    repo?: string;
}): string;
