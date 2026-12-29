# @more-than-code/product-kit-site release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move.

## v0.7.0 — 2026-12-29

- `SiteChat`: with its script, a new button makes the chat a pane at the side of the page, which makes room for it, from 1200 px; between 641 and 1199 px a larger box. The conversation goes on. `labels` has the button's name, `enlarge`. A phone has no such button.
- `SiteChat`: a link in the chat to a page of the site changes the page, and the chat opens there again at its size; on a phone it closes, to show the page. The chat's page needs `web/v0.94.0` and `server/v0.81.0` for this. README, "Visitors' chat", says what the frame may ask of the site.
- `SiteChat`: `microphone` lets the chat's page ask for the microphone. Off by default. It needs `site-check/v0.6.0`.
- Fix: in Safari's engine, after Escape in the chat, the next keys still went to the closed chat instead of the button.
- Not breaking: a site that builds with the new version and changes nothing gets the button and the fix. Without the script nothing changes. A site in another language adds `enlarge` to its `labels`.

## v0.6.0 — 2026-12-29

- `videoCountScript()` (new, from `@more-than-code/product-kit-site/player`) and `playerPage`'s new `script`: a site can count, in its own GoatCounter, how many visitors play its film and how much of it they watch. The events are `video-play`, `video-3s`, `video-10s`, `video-20s`, `video-30s`, `video-45s` and `video-end`. Parts skipped or seen twice and pauses add nothing. There is no cookie and no visitor id, and the film plays the same with JavaScript switched off or GoatCounter blocked.
- Not breaking: nothing changes until a site names the script. A site that does lists it in `site-check`'s `scripts`, and says it in its privacy policy.

## v0.5.0 — 2026-12-28

- `SiteChat`: a chat for visitors. A button in the bottom corner opens a panel with the product's own chat page in a frame: 384 by 560 px on a computer, the whole screen on a phone. The browser opens and closes it, so the site needs no JavaScript, and the chat's server is asked for nothing before the press (with JavaScript switched off the button is hidden, but the browser loads the frame with the page). A closed panel keeps the conversation. A browser with no popovers gets a plain link. A new optional value `--site-chat-radius` rounds the panel.
- `siteChatScript()` (new, from `@more-than-code/product-kit-site/chat`): an optional small file that lets Escape close the panel while the visitor types in the chat. A site that runs Svelte in the browser has it by itself. The chat's page must send the word `kit-site-chat:close` to the site.
- `SiteFooter` leaves room for the button under its last line, on a page that has `SiteChat`.
- Not breaking: nothing changes until a page uses `SiteChat`. The site also needs `site-check/v0.4.0`, whose `chat` setting allows the frame.

## v0.4.0 — 2026-12-27

- `SiteHeader`: a page link can have an `icon`, named by what the link leads to (`docs`, `steps`, `compare`, `skills`, `install`, `region`), so the same link looks the same on every site. It stands before the words in the row and in Menu; from 641 to 799 px the row shows words only, so longer languages still fit. Sign in and Menu have no icon. New types `SiteHeaderLink` and `SiteIcon`.
- The languages in Menu now start with the globe, as the language switch does.
- Not breaking: a link without `icon` stays as it was.

## v0.3.0 — 2026-12-27

- `DocsNav` marks the section being read in every browser, by a small script; before, only Chrome and Edge did. At the end of a page the mark is now on the section chosen, not on the one after it. A site that runs Svelte in the browser has it by itself; one that ships no JavaScript serves `docsNavScript()` (new, from `@more-than-code/product-kit-site/docs-nav`) as a file, names it in `DocsNav`'s new `script`, and lists it in `site-check`'s `scripts`. Everything still works without JavaScript.
- Not breaking: without `script`, a site with no JavaScript stays as it was.
- Comments only: `WayBack` and `DocsNav` now say that a page inside `DocsNav` has no `WayBack`.

## v0.2.0 — 2026-12-27

- `DocsNav`: the navigation of a docs or guide page. From 1024 px wide, a bar on the left that stays in view, with the page's sections and, where a site has several docs pages, those too; below that, "On this page" under the header, which opens the same list. It works with no JavaScript. Chrome and Edge mark the section being read; in Safari and Firefox the links work and no section is marked. A new optional value `--site-accent` is the colour of that mark, for a site whose `--site-primary` is too light for text.
- Not breaking: nothing changes until a page uses `DocsNav`.

## v0.1.0 — 2026-12-27

- New package `site`: the shared frame of the landing page sites, for Svelte 5 with SvelteKit. `SiteHeader` (one row; at 640 px and below, Sign in and Menu, and the row stays at the top), `SiteFooter` (one order of links on every site, with the contact email and the Updated date), `WayBack` (the line above the title of a page under another page), `SiteHead` (title, description, canonical, language versions and link preview tags) and `PitchVideo` with `playerPage()` (the film plays at once when a visitor asks, in every browser, with no JavaScript). `siteUpdated()` reads the Updated date from git. The components bring their own CSS and need no Tailwind and no JavaScript; each site gives its look in a few `--site-*` values. `site-check/v0.3.0` checks the frame on the built pages.
- Not breaking: a new package.
