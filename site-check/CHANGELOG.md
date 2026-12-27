# @more-than-code/product-kit-site-check release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move. A new or
stricter check counts as breaking, because it can fail a site that passed.

## v0.3.1 — 2026-12-27

- With `frame` set, a page inside the kit's `DocsNav` no longer needs a way back above its title: the bar lists the docs pages on one level. Every other page under a parent still needs one, and a way back that is there must still lead to the right page (Product Kit dknb).
- Not breaking: every site that passed still passes.

## v0.3.0 — 2026-12-27

- New setting `frame`, for a site that uses the kit's `site` package: `site-check` then fails when a page's header or footer is missing or differs from the settings (brand, page links in the row and in Menu, GitHub, Sign in, footer links, contact email, Updated date), when a page under another page has no way back to it above its title, when a link preview tag is missing, when the home page's sections are not in the order of `sections`, or when `_headers` or a content security policy in the page would stop the video from playing (Product Kit uosq, vtb8).
- Not breaking: nothing changes until a site sets `frame`.

## v0.2.0 — 2026-12-25

- New setting `goatcounter` and command `site-check count`: visit counting for a landing page with GoatCounter, the same way on every site. The setting is the site's code; after the build, `count` puts GoatCounter's script on every page and `404.html`, pinned to version 5 by its hash, and `site-check` then fails when a page lacks it or, on a site that starts SvelteKit in the browser, when `<body>` lacks `data-sveltekit-reload`, or when a content security policy (a page's own or `/*` in `_headers`) would stop it. Page visits only. `countSite(dir, settings)` does the same from code (Product Kit 8j1p).
- Not breaking: nothing changes until a site sets `goatcounter`. A site that lists the script in `scripts` keeps passing.

## v0.1.0 — 2026-12-23

- New package `site-check`: one check for the built pages of the landing page sites, run in each site's repository with its own `site-check.config.mjs`. `site-check` fails when a page carries a script the settings do not list, names an address that is not approved or loads anything from another site, links to a page or `#section` that is not built, lacks its link-preview tags or 1200x630 picture, or when `robots.txt`, `sitemap.xml`, `llms.txt` or `404.html` is missing or does not match the pages. `site-check prune` deletes the browser code SvelteKit builds for a site that uses none. Plain Node 22 or newer, no dependencies, no network (Product Kit 051e).
- Not breaking: a new package.
