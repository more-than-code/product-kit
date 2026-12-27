# @more-than-code/product-kit-site release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move.

## v0.4.0 — 2026-12-27

- `SiteHeader`: a page link can have an `icon`, named by what the link leads to (`docs`, `steps`, `compare`, `skills`, `install`, `region`), so the same link looks the same on every site. It stands before the words in the row and in Menu; from 641 to 799 px the row shows words only, so longer languages still fit. Sign in and Menu have no icon. New types `SiteHeaderLink` and `SiteIcon` (Product Kit jzvp).
- The languages in Menu now start with the globe, as the language switch does.
- Not breaking: a link without `icon` stays as it was.

## v0.3.0 — 2026-12-27

- `DocsNav` marks the section being read in every browser, by a small script; before, only Chrome and Edge did. At the end of a page the mark is now on the section chosen, not on the one after it. A site that runs Svelte in the browser has it by itself; one that ships no JavaScript serves `docsNavScript()` (new, from `@more-than-code/product-kit-site/docs-nav`) as a file, names it in `DocsNav`'s new `script`, and lists it in `site-check`'s `scripts`. Everything still works without JavaScript (Product Kit 6zy6).
- Not breaking: without `script`, a site with no JavaScript stays as it was.
- Comments only: `WayBack` and `DocsNav` now say that a page inside `DocsNav` has no `WayBack` (Product Kit dknb).

## v0.2.0 — 2026-12-27

- `DocsNav`: the navigation of a docs or guide page. From 1024 px wide, a bar on the left that stays in view, with the page's sections and, where a site has several docs pages, those too; below that, "On this page" under the header, which opens the same list. It works with no JavaScript. Chrome and Edge mark the section being read; in Safari and Firefox the links work and no section is marked. A new optional value `--site-accent` is the colour of that mark, for a site whose `--site-primary` is too light for text (Product Kit uksu).
- Not breaking: nothing changes until a page uses `DocsNav`.

## v0.1.0 — 2026-12-27

- New package `site`: the shared frame of the landing page sites, for Svelte 5 with SvelteKit. `SiteHeader` (one row; at 640 px and below, Sign in and Menu, and the row stays at the top), `SiteFooter` (one order of links on every site, with the contact email and the Updated date), `WayBack` (the line above the title of a page under another page), `SiteHead` (title, description, canonical, language versions and link preview tags) and `PitchVideo` with `playerPage()` (the film plays at once when a visitor asks, in every browser, with no JavaScript). `siteUpdated()` reads the Updated date from git. The components bring their own CSS and need no Tailwind and no JavaScript; each site gives its look in a few `--site-*` values. `site-check/v0.3.0` checks the frame on the built pages (Product Kit uosq, vtb8).
- Not breaking: a new package.
