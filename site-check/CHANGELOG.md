# @more-than-code/product-kit-site-check release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move. A new or
stricter check counts as breaking, because it can fail a site that passed.

## v0.1.0 — 2026-12-23

- New package `site-check`: one check for the built pages of the landing page sites, run in each site's repository with its own `site-check.config.mjs`. `site-check` fails when a page carries a script the settings do not list, names an address that is not approved or loads anything from another site, links to a page or `#section` that is not built, lacks its link-preview tags or 1200x630 picture, or when `robots.txt`, `sitemap.xml`, `llms.txt` or `404.html` is missing or does not match the pages. `site-check prune` deletes the browser code SvelteKit builds for a site that uses none. Plain Node 22 or newer, no dependencies, no network (Product Kit 051e).
- Not breaking: a new package.
