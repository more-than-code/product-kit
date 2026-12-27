# What the six products share

This began as the starting analysis for product-kit: which parts of the product shell are identical,
near-identical or divergent across the first three products, and what to extract first into each
package. It is a snapshot; re-check a row against the products before extracting it.

| Product | Repository | Read at | Go | Console |
|---|---|---|---|---|
| Deploybot | `more-than-code/bot-control-plane` (public, AGPL) | `main` 5fdf1f8 (v0.2.55), 2026-12-06 | `go 1.27.1` | SvelteKit SPA, embedded in the API binary |
| Defect Drainer (DD) | `more-than-code/defect-drainer-control-plane` (private) | `dev` 131b9c1, 2026-12-06 | `go 1.25.0` | SvelteKit SPA, embedded with the `embedui` build tag |
| Skill Forge Cloud (SKF) | `more-than-code/skill-forge-platform` (private) | `dev` b347474, 2026-12-06 | `go 1.25.0` (module in `api/`) | SvelteKit SPA, embedded in the API binary |

Briefed and Tutored joined in the phase 4 scan ("After phase 3: what is still shared"), and
Tutored Ops is the sixth product ("Tutored Ops, the sixth product"). Every scan covers all six.

## Kit versions in use

Read at each product's `dev` head on 2026-12-15 (kit `dev` 5011e80; latest tags `server/v0.17.0`,
`server/llm/v0.3.0`, `web/v0.24.3`). Re-read before relying on a row: products move often.

| Product | Read at | `server` | `server/llm` | `web` |
|---|---|---|---|---|
| Deploybot | `bot-control-plane` 5487533 | v0.17.0 | none | v0.24.0 |
| Defect Drainer | `defect-drainer-control-plane` 6dd91f4 | v0.13.0 | none | v0.23.0 |
| Skill Forge Cloud | `skill-forge-platform` 1d60d3a (`api/`) | v0.16.0 | none | v0.24.2 |
| Briefed | `bfd-backend` 502759d (`go/`), `bfd-webapp` 9d4ee4b | v0.14.0 | none | v0.19.0 |
| Tutored | `ttd-backend` 303ec2e (`go/`), `ttd-webapp` e84a9aa | v0.14.0 | v0.3.0 | v0.17.1 |
| Tutored Ops | `ttd-ops-backend` 8933391 (`server/`), `ttd-ops-console` d127058 | v0.14.0 | none | v0.17.1 |

Briefed and Tutored each have a Go module in `go/` that sits in front of the TypeScript API during
their port, answering the routes it owns and passing the rest to Node.

Kit `server` packages each product imports (Go import paths, test helpers left out):

- Deploybot: `clientip`, `console`, `httpx`, `ratelimit`, `release`, `role`, `safefetch`, `token`,
  `writecheck`.
- Defect Drainer and Skill Forge Cloud (the same list): `clientip`, `console`, `httpx`, `mcpkit`,
  `oauth/authserver`, `oauth/redirect`, `ratelimit`, `release`, `role`, `signin`, `token`,
  `usage/price`, `writecheck`.
- Briefed: `account`, `clientip`, `httpx`, `jsjson`, `mail`, `password`, `ratelimit`, `session`,
  `signin/google`, `token`, `writecheck`.
- Tutored: `account`, `agent`, `httpx`, `jsjson`, `llm/anthropic`, `mail`, `password`,
  `ratelimit`, `session`, `signin`, `signin/google`, `token`, `turns`, `usage`, `usage/price`.
- Tutored Ops: `account`, `console`, `httpx`, `jsjson`, `session`, `signin`, `signin/google`,
  `writecheck`.

Kit `web` entries each product imports:

- Deploybot (37): `account-menu`, `alert-dialog`, `app-shell`, `badge`, `bottom-sheet`,
  `breadcrumb`, `button`, `card`, `checkbox`, `consent`, `copy-button`, `data-table`, `dialog`,
  `dropdown-menu`, `filter-bar`, `guard`, `input`, `label`, `notice`, `notifications-bell`,
  `page-header`, `release-notes`, `row-action`, `row-menu`, `select`, `sheet`, `sheet-resize`,
  `skeleton`, `sonner`, `switch`, `table`, `tabs`, `textarea`, `theme`, `toggle-group`, `tooltip`,
  `url-filters`.
- Defect Drainer (37): `account-menu`, `alert`, `app-shell`, `badge`, `button`, `card`,
  `checkbox`, `collapsible`, `command`, `confirm`, `data-table`, `dialog`, `dropdown-menu`,
  `guard`, `input`, `label`, `notice`, `page-header`, `popover`, `radio-group`, `release-notes`,
  `row-action`, `row-menu`, `secret-once`, `select`, `sheet`, `sheet-resize`, `sonner`, `state`,
  `switch`, `table`, `tabs`, `textarea`, `theme`, `toggle-group`, `tooltip`, `url-filters`.
- Skill Forge Cloud (27): `account-menu`, `app-shell`, `badge`, `breadcrumb`, `button`, `card`,
  `command`, `confirm`, `copy-button`, `data-table`, `dialog`, `filter-bar`, `guard`, `input`,
  `label`, `native-select`, `notice`, `notifications-bell`, `page-header`, `release-notes`,
  `secret-once`, `star-toggle`, `state`, `table`, `theme`, `toggle`, `url-filters`.
- Briefed (23): `alert`, `badge`, `button`, `checkbox`, `collapsible`, `confirm`, `dialog`,
  `dropdown-menu`, `input`, `input-group`, `label`, `popover`, `radio-group`, `row-menu`,
  `separator`, `sheet`, `sidebar`, `state`, `switch`, `table`, `tabs`, `textarea`,
  `toggle-group`.
- Tutored (11): `button`, `checkbox`, `command`, `dialog`, `dropdown-menu`, `input`, `popover`,
  `sidebar`, `switch`, `textarea`, `toggle-group`.
- Tutored Ops (32): `account-menu`, `app-shell`, `badge`, `breadcrumb`, `button`, `card`,
  `checkbox`, `collapsible`, `confirm`, `data-table`, `dialog`, `dropdown-menu`, `filter-bar`,
  `input`, `label`, `native-select`, `notice`, `page-header`, `pager`, `row-action`, `select`,
  `separator`, `sheet`, `sheet-resize`, `sonner`, `state`, `switch`, `table`, `tabs`, `theme`,
  `toggle-group`, `tooltip`.

Paths below are relative to each repository's root. Labels:

- **Identical**: the same code, or the same code with formatting or comment differences only.
- **Near-identical**: the same design and most of the code, with small product-specific changes.
- **Divergent**: the same job done differently, or a public contract that differs between products.

The scope rule from the README applies throughout: only the shell (UI frame and components,
sign-in and sessions, roles, MCP and API plumbing) is a candidate. Business logic stays in each
product.

## Summary

| Area | Deploybot | DD | SKF | Verdict |
|---|---|---|---|---|
| UI stack pins | Svelte 5.57.2, Kit 2.70.3, Tailwind 4.3.2, bits-ui 2.18.1, shadcn-svelte 1.3.0, lucide 1.23.0 | same | same | **Identical** |
| shadcn-svelte config (`components.json`) | style nova, neutral, lucide | same | same | **Identical** |
| `cn()` and helper types (`lib/utils.ts`) | yes | yes | yes | **Identical** (formatting only) |
| shadcn primitives | 23 | 27 | 8 | **Identical** for alert, badge, card, label; **near-identical** for button, input, table, tabs, tooltip, sheet |
| App components (DataTable, RowMenu, PageHeader, ...) | own | own | few | **Divergent**: same names, different code |
| Layout and nav | header with org/project menus, no page nav | header with page buttons + phone side sheet | header + tab row, phone bottom tab bar + account sheet | **Divergent** (kit frame planned for `web/v0.6.0`) |
| Theme (light/dark/system) | cookie `bot_ui_theme` | `localStorage` | Site tokens | **Divergent**; kit `theme` entry (`web/v0.5.0`) takes Deploybot's shape |
| Colours and tokens (`app.css`) | oklch, own palette | own palette | Site tokens | **Divergent by design** (each brand) |
| API client CSRF header | `X-Deploybot-Console` | `X-DD-CSRF` | `X-SKF-Console` | **Near-identical** pattern, different names |
| Token minting and hashing | `api/internal/secret` | `internal/secret` | `api/internal/token` | **Near-identical** |
| MCP OAuth redirect-URI checks | own | `internal/oauthsrv/redirect.go` | `api/internal/oauth/redirect.go` | **Identical** DD and SKF; Deploybot divergent |
| MCP OAuth authorization server | own (`api/internal/auth/oauth.go`) | `internal/oauthsrv` | `api/internal/oauth` (ported from DD) | **Near-identical** DD and SKF; Deploybot divergent |
| MCP server wiring | separate process, one server | per-request server | per-request server | **Near-identical** DD and SKF |
| Console sign-in | Google OIDC | Google OIDC | GitHub OAuth | **Divergent** |
| Session cookie | `bot_session` | `__Host-dd_session` | `__Host-skf_session` | **Near-identical** DD and SKF |
| Safe `next` redirect after sign-in | `safeNext` | `auth.SafeNext` | `signInNext` | **Near-identical** rules, different depth |
| Roles | org owner/admin/member; project owner/admin/viewer | org owner/admin/member + project-only | org owner/admin/member | **Near-identical** names, different rules |
| JSON responses | `{code,msg,payload}` envelope | `{"error": msg}` | `{"error": msg}` | **Divergent** public contract |
| Embedded SPA handler | `handleConsoleFile` | `internal/ui/handler.go` | `serveUI` | **Near-identical** job, different policies; all three now call the kit's `server/console` and keep only their `embed` package and headers (read 2026-12-07: Deploybot `dev` 76614cb, DD `dev` 800caae, SKF `dev` d00fbd8) |
| Config and secrets | `BOT_*`, `_FILE` secrets | `DEFECT_DRAINER_*`, unset after load | `SKFCLOUD_*`, unset after load | **Divergent** |
| Migrations | embedded, own runner | embedded, own runner + lock | embedded in store | **Divergent** |

## UI

### Stack and configuration: identical

All three `console/package.json` files pin the same versions: `svelte` 5.57.2, `@sveltejs/kit`
2.70.3, `@sveltejs/vite-plugin-svelte` 6.2.4, `vite` 7.3.7, `tailwindcss` and `@tailwindcss/vite`
4.3.2, `bits-ui` 2.18.1, `shadcn-svelte` 1.3.0, `@lucide/svelte` 1.23.0, `tailwind-merge` 3.6.0,
`tailwind-variants` 3.3.1, `clsx` 2.1.1, `tw-animate-css` 1.4.0, `typescript` 5.9.3,
`svelte-check` 4.7.6, `@internationalized/date` 3.12.2. The only differences:

- `@sveltejs/adapter-static`: Deploybot 3.0.11, DD and SKF 3.0.10.
- `svelte-sonner` 1.2.1 in Deploybot and DD, not SKF.
- DD adds `@playwright/test`, `marked` and `dompurify` (product features, not shell).
- SKF sets `packageManager: pnpm@10.28.0`; all three require `node >=22`.

`console/components.json` is the same in all three: style `nova`, base colour `neutral`, the same
aliases, icon library `lucide`.

### `cn()` and helper types: identical

`console/src/lib/utils.ts` in all three holds `cn()` (`twMerge(clsx(...))`) and the helper types
the shadcn primitives import (`WithoutChild`, `WithoutChildren`, `WithoutChildrenOrChild`,
`WithElementRef`). The files differ only in quotes and indentation.

### shadcn-svelte primitives: mostly identical

Under `console/src/lib/components/ui/`, compared file by file:

| Primitive | In | Verdict |
|---|---|---|
| alert, badge, card, label | all three | Identical |
| checkbox, dropdown-menu, popover, select, separator, skeleton, switch, toggle, toggle-group, alert-dialog | Deploybot, DD | Identical |
| button | all three | Near-identical: DD's `destructive` variant uses `dark:bg-destructive/15` and `dark:hover:bg-destructive/25` (Deploybot and SKF `/20` and `/30`) |
| input | all three | Near-identical: DD and SKF type `files?: FileList \| null`, Deploybot `FileList` |
| table | all three | Identical in Deploybot and DD; SKF's `table.svelte` adds `labelCells`, which copies column headings onto cells as `data-label` for the phone stacked-row layout |
| sheet | all three | Near-identical in Deploybot and DD (dialog, sheet: 2 lines each); SKF has a smaller sheet (`index.ts`, `sheet-content.svelte` over bits-ui Dialog) |
| tabs | Deploybot, DD | Near-identical: DD uses Tailwind's `data-active` / `group-data-vertical` shorthands, Deploybot the bracket forms and a focus ring on `tabs-content`. bits-ui 2.18 sets only `data-orientation` and `data-state` on tabs, so DD's shorthands never match (no active-tab styling, horizontal tabs not stacked) |
| tooltip | Deploybot, DD | Near-identical: DD wraps the arrow so only the inner square rotates (a positioning fix) |
| sonner | Deploybot, DD | Near-identical: only the theme source differs. Deploybot follows the `dark` class on `<html>` with a MutationObserver; DD reads its own `theme.mode` store, which toggles the same class |
| breadcrumb | Deploybot (SKF, Tutored Ops hand-write it) | In the kit from `web/v0.17.0`; see "Badge tones, breadcrumbs and pager" below |
| combobox | Deploybot | Product-only |
| command | DD | Product-only (Tutored has one too, 34 lines apart; held) |
| collapsible, dialog, input-group, radio-group, textarea | DD, Deploybot (dialog), Briefed, Tutored | In the kit from `web/v0.7.0`; see "dialog, textarea, input-group, collapsible, radio-group" below |

So every difference in a shared primitive is a local fix one product made and the others lack.
That is the strongest extraction case in the whole analysis: one copy would carry all the fixes
to every product.

### App components: divergent

Deploybot (`console/src/lib/components/`) and DD (`console/src/lib/components/`) both have
`ConfirmAction`, `DataTable`, `RowAction`, `RowMenu`, `SearchField`, `StatusBadge`, `PageHeader`
and `NotificationsBell`, but each pair shares little code (for example `DataTable.svelte`
216 lines in Deploybot, 302 in DD, ~510 differing lines). SKF has only `ProjectUsage.svelte` and
`Select.svelte`. These are candidates only after one product's version is chosen and the others
move to it; extracting them now would mean writing a fourth version.

### Layout, navigation and theme: divergent

- Deploybot: `console/src/routes/+layout.svelte` (152 lines) with `HeaderNav.svelte`,
  `Breadcrumbs.svelte`, `ThemeSwitch.svelte`; theme in a plain cookie `bot_ui_theme` read before
  first paint by `static/theme-init.js` (`console/src/lib/theme.ts`).
- DD: `console/src/routes/+layout.svelte` (242 lines) and the `(app)` group: a header row with
  the org and project menus and five page buttons (not a sidebar); on phones a menu button opens
  a side sheet with the pages and the account (`MobileMenu.svelte`, `MobileMenuBody.svelte`),
  plus `ProjectMenu.svelte`; theme in `localStorage` (`console/src/lib/themeMode.ts`,
  `theme.svelte.ts`), light or dark only.
- SKF: `console/src/routes/+layout.svelte` (155 lines): a one-row header with scrolling tabs and
  an account `Sheet` on phones (added 2026-12-06); colours from the Site's tokens
  (`console/src/lib/tokens.css`).

`app.css` differs by design: each product has its own palette and radius (`--radius` 0.625rem,
0.5rem, and a Site token). The shell should take colours as tokens, not ship them.

### API client: near-identical pattern

Each console calls its API on the same origin with the session cookie and adds a CSRF header on
every write: `X-Deploybot-Console` (`console/src/lib/api.ts`, `CSRF_HEADER`), `X-DD-CSRF`
(`console/src/lib/api.ts`, `withCsrf`), `X-SKF-Console` (`console/src/lib/api.ts`). The response
shapes differ (see JSON below), so only the fetch wrapper is shared, with the header name as a
parameter.

## Go

### Module and dependencies

All three use `github.com/modelcontextprotocol/go-sdk` v1.8.0 and `github.com/jackc/pgx/v5`
(v5.7.4, v5.11.0, v5.7.2). Deploybot and DD also use `github.com/coreos/go-oidc/v3`,
`golang.org/x/oauth2` and `github.com/coder/websocket`; SKF uses none of these. Go directives:
Deploybot `1.27.1`, DD and SKF `1.25.0`. product-kit's `go` directive must stay at or below the
lowest product (`1.25.0`) so no product has to raise its own.

### Tokens: near-identical

| | Deploybot `api/internal/secret/secret.go` | DD `internal/secret/secret.go` | SKF `api/internal/token/token.go` |
|---|---|---|---|
| Entropy | 32 bytes | 32 bytes | 32 bytes |
| Encoding | unpadded base64url | unpadded base64url | unpadded base64url |
| Prefix | none | caller's (`dd_ing_`, ...) | `skfi_`, `skfr_` |
| Stored form | SHA-256 | SHA-256 | SHA-256 |
| Extra | constant-time compare | `NewID` (prefix + 16 hex) | `WellFormed` shape check |

Same scheme, three copies. A shared `token` package (`New(prefix)`, `Hash`, `Equal`,
`WellFormed(prefix, t)`) covers all three without changing any stored hash.

### MCP OAuth authorization server: near-identical in DD and SKF

SKF's `api/internal/oauth/oauth.go` says in its package comment that it is ported from DD's
`internal/oauthsrv`: RFC 9728 and RFC 8414 metadata, dynamic client registration (RFC 7591,
public clients only), authorization code with PKCE S256, the RFC 8707 resource, refresh-token
rotation with reuse revoking the grant, hashes only. The function lists match almost one to one
(`ProtectedResourceMetadata`, `AuthServerMetadata`, `Register`, `ParseAuthorize`, `Authorize`,
`Approve`, `Token`, `exchangeCode`, `refresh`, `pkceOK`, `Verify`, `ClientName`). Differences:
storage (`database/sql` in DD, `pgxpool` in SKF), grant targets (DD per-project targets, SKF one
organization) and scopes.

The redirect-URI rules (`internal/oauthsrv/redirect.go` and `api/internal/oauth/redirect.go`:
claude.ai callback, loopback `/callback` and `/oauth/callback`, exact match otherwise) are
identical apart from the package name and comments.

Deploybot runs its own server (`api/internal/auth/oauth.go`, `api/internal/auth/redirect.go`,
`api/internal/api/oauth_http.go`) with a different design: the MCP server is a separate process
(`mcp/`) that exchanges the client's token with the API (`mcp/internal/auth/exchange.go`).

Extracted as `server/oauth/authserver` and `authservertest` (`server/v0.5.0`): the protocol half
of DD's `internal/oauthsrv/server.go` at `dev` ffab49b, with every database call replaced by one
of six `Store[R]` methods shaped on SKF's `skf.oauth_*` functions (`api/internal/oauth/oauth.go`
at `dev` 3cd33da), following the approved design "Design: shared MCP wiring and MCP OAuth server"
(2026-12-06). The store receives hashes only. Products keep their tables and SQL, `Verify` and
grant type, `UserGrants` and `RevokeClient`, the consent API and page, audit (through
`Config.Event`), rate limits and routes. DD's bearer parsing and 401 challenge (with `scope` and
`error="invalid_token"`) moved too, as `Bearer` and `SetChallenge`. Deploybot adopts nothing.

Briefed (`bfd-backend` de849e3, `src/lib/oauth/clients.ts`, `src/routes/oauth.ts`) and Tutored
(`ttd-backend` 4ccfa55, `src/plugins/oauth/`) run the same OAuth server design as each other, not
DD's: bare 43-character client ids, any https redirect URI (`validRedirectUri`,
`redirectMatches`, identical in both), `/oauth/revoke`, the authorize request stored and handed to
the consent page by id, and 60-second codes. Their tokens already have the kit's form
(`token.New`, raw SHA-256). So that Tutored's Go port (and later Briefed's) keeps every connected
app, the kit added (DD 4zly, design "Keeping a ported product's OAuth clients and tokens", approved
2026-12-15): `redirect.AnyHTTPS` (lifted from those two functions), `authserver` options
`Redirect`, `AcceptClientID`, `CodeTTL`, `ClientNameMax` and `Handoff`, RFC 7009 revocation
through an optional `Revoker` store method, and `authservertest` `Fixture.Scopes` and
`Fixture.NoReach`. Differences no OAuth client reads (metadata cache headers, error fields, a
failed redemption burning the code) were left to the kit's answers. Briefed's client id metadata
documents and scope narrowing are not covered; they wait for its port.

For the shared feedback channel (DD t6di under w69n, plan of 2026-12-22) the kit added
`Config.ResourcePath`, `Config.SingleToken` and `Result.Extra`, with `authservertest`
`Fixture.SingleToken`. Defect Drainer (read at `dev` 2d42e64) is the first user: a second server on
its API host whose code becomes an ordinary intake token for one project, for Tutored's server and
then Briefed's. It is new protocol code, not lifted from a product: no product issues such a token
over OAuth today, and it belongs beside the code swap it changes. Products keep the token's table,
the approval page, the admin check and what the token may do.

`Config.TokenTTL` with `Fixture.TokenExpires` (DD v5mi, 2026-12-24) gives that token a fixed lifetime.
SKF Cloud is the first user: a person's computer signs in once with a loopback redirect and works for
180 days from a hook with no browser. Rotation does not fit there, because two sessions starting at
once would spend the same refresh token and revoke the grant. Defect Drainer leaves it unset.

The product's end of that connection is `server/oauth/connect`, with `server/seal` for the stored
token (DD yw8c under w69n). Tutored (`ttd-backend` 7b6a300) reads a pasted `DD_INGEST_TOKEN` from its
environment and Briefed (`bfd-backend` 3655aa3) has no Defect Drainer client, so the flow is new code,
written once because both need it. `seal` follows the one copy that existed: Briefed's Gmail
connection (`internal/mailconn`, PR 220, open) seals a Google refresh token with AES-256-GCM bound to
the user id; the kit adds a key id. Products keep the table, the routes, the owner check, the page and
the key.

### MCP server wiring: near-identical in DD and SKF

DD `internal/mcp/server.go` (`NewHandler`) and SKF `api/internal/httpapi/mcp.go` (`mcpHandler`)
both build a fresh `sdk.Server` per request bound to the caller's grant, share one
`sdk.NewSchemaCache()`, add a receiving middleware that logs one line per call (method, tool,
outcome, duration; never arguments or results), and use `StreamableHTTPOptions{Stateless: true,
JSONResponse: true, DisableLocalhostProtection: true}`. Both answer 401 with
`WWW-Authenticate: Bearer resource_metadata="..."`. Deploybot (`mcp/run.go`) uses the same
options but one shared server, since auth happens in front of it.

Extracted as `server/mcpkit` (`server/v0.4.0`) from DD's `internal/mcp/server.go` (`NewHandler`)
and `internal/mcp/calllog.go` at `dev` ffab49b, following the approved design "Design: shared MCP
wiring and MCP OAuth server" (2026-12-06). The kit fixes the SDK options and the schema cache;
`Options` carries what differed (implementation name, instructions, the body cap: DD 28 MiB, SKF
64 KiB; DD's `openOutputSchemas` middleware). DD's call log moved whole and now hands the
product a `Call` record instead of a formatted line, so DD keeps its `mcp: method=...` line and
SKF writes the same fields through `slog` (gaining status, sizes, finer outcomes and the slow-call
warning). Deploybot adopts nothing. Read at SKF `dev` 3cd33da.

### Sign-in and sessions: divergent provider, near-identical session handling

- Provider: Deploybot and DD sign in with Google OIDC through `go-oidc`
  (`api/internal/auth/auth.go`, `internal/auth/service.go`); SKF with GitHub OAuth
  (`api/internal/httpapi/console.go`, `oauth_console.go`).
- Session cookie: DD `__Host-dd_session` and SKF `__Host-skf_session` (HttpOnly, Secure,
  SameSite=Lax, Path=/), with the sign-in state in `__Host-dd_oidc` / `__Host-skf_oauth`.
  Deploybot uses `bot_session` and `bot_oauth` with `Secure` from config, so it also serves plain
  HTTP in development.
- Stored form: an opaque random id, stored as its SHA-256 in all three. SKF hashes the session
  id with a `console-session:` prefix (`api/internal/httpapi/console.go`); the others hash the
  bare value.
- `next` after sign-in: DD `auth.SafeNext` (path only, no `//`, no `\`, no control characters,
  at most 2048 bytes); Deploybot `safeNext` in `api/internal/api/console.go` applies the same
  rules and adds URL-resolution and route checks; SKF `signInNext` in `oauth_console.go`.

A shared package could hold the cookie helpers and the `next` check. The provider stays in each
product until two products use the same one.

### Roles: near-identical names, different rules

Org roles are `owner`, `admin`, `member` in all three (Deploybot `api/internal/authz/authz.go`,
DD `internal/api/roles.go`, SKF `api/internal/httpapi/orgs.go`), as decided for the family.
Differences: Deploybot also has project roles `owner`, `admin`, `viewer` and capability names
(`CapRead`, `CapMembers`, ...); DD has a `project` role for people reached only through a
project (`internal/auth/store.go`, `RoleProject`) and a rank function; SKF checks inline
(`u.admin()`). The names can be shared constants with a rank helper; the checks stay in each
product.

### JSON helpers: divergent contract

DD `internal/httpx/httpx.go` and SKF `api/internal/httpapi/server.go` both write
`{"error": msg}` with the same `writeJSON`; Deploybot writes a `{code, msg, payload}` envelope
(`api/internal/api/write.go`) with `nosniff` and `no-store` on every response and rejects unknown
fields. The response shape is each product's public API contract. First judged not a candidate;
since `server/v0.12.0` the kit holds the shared writer and the family's answer convention (see
"`server/`: answer shape, request id and access log" below), and Deploybot is exempt.

### Embedded console: near-identical job

Each binary embeds the console build with `//go:embed all:dist` (Deploybot
`api/internal/consoleui/consoleui.go`, DD `internal/ui/ui_embed.go`, SKF
`api/internal/webui/webui.go`) and serves it as a single-page app: files as they are,
`_app/immutable/` cached for a year, other paths get `index.html` with `no-cache` or `no-store`,
a missing build file is 404 rather than HTML, dot files are refused, GET and HEAD only. The
handlers are Deploybot `handleConsoleFile` (`api/internal/api/console.go`), DD `Handler`
(`internal/ui/handler.go`, with link-preview meta) and SKF `serveUI`
(`api/internal/httpapi/console.go`, with a hash-based CSP). The policy headers differ per product
(CSP, `Referrer-Policy`), so a shared handler would take them as options.

### Config, secrets and migrations: divergent

Each product reads its own prefixed environment (`BOT_*`, `DEFECT_DRAINER_*` with a legacy
prefix, `SKFCLOUD_*`). DD and SKF unset secret variables after load
(`internal/auth/config.go`, `api/cmd/skfcloud/main.go`); Deploybot reads `_FILE` secrets with
mode and symlink checks (`api/internal/config/secrets.go`). Migrations are embedded SQL in all
three with three runners (`api/internal/db/migrate.go`, `internal/db/migrate/migrate.go`,
`api/internal/store/store.go`). Not candidates now.

## Recommended first extractions

The rule: extract only code that is identical or near-identical in at least two products, and
move each product to the shared copy in its own repository afterwards.

### `server/`: `token`

Extracted in `go/v0.1.0` (`go/token`), now `server/v0.2.0` (`server/token`). Reading the code for
it showed one difference the table above leaves out: Deploybot and SKF store the hash as raw bytes,
DD as hex text, so the package has both `Hash` and `HashHex`. `Equal` refuses empty values (DD's
string `Equal` did not). Product-only helpers stay in each product: DD `NewID` and `Hint`,
Deploybot `NewUserCode`.

Mint and check prefixed bearer tokens: 32 random bytes, unpadded base64url, SHA-256 stored,
constant-time compare, a shape check before any database lookup. Near-identical in all three,
under 100 lines, no dependencies, and security-sensitive enough that one tested copy is worth
having. No stored value changes, so adoption is a code-only change in each product (SKF keeps
its `console-session:` prefix for session hashes, outside the package).

Next, in order: `oauth/redirect` (the MCP redirect-URI rules, identical in DD and SKF), then the
MCP wiring (`mcpkit`: per-request server, call-log middleware, 401 challenge), then the OAuth
authorization server itself behind a storage interface, which is the largest shared piece
(~700 lines in each of DD and SKF) and the one most worth a single copy, but needs that
interface designed first.

### `web/`: `cn()` and the shadcn primitives

Extracted in `ui/v0.1.0`, now `web/v0.2.0`: `cn()` and the helper types, plus alert, badge, button,
card, input, label, sheet, table and tooltip. Reconciled forms: button as Deploybot and SKF (DD's
`/15` `/25` destructive shades were the odd one out), input with `FileList | null` (DD, SKF), sheet
as Deploybot (DD's plus the optional `after` snippet), tooltip with DD's arrow fix, and table with
SKF's heading labels behind an opt-in `stackLabels` prop. SKF's small bottom sheet (`title` prop,
`Root`, `Trigger`, `Content` only) has a different API and stays in SKF until it moves to the
shared sheet with `side="bottom"`.

Batch 2, in `web/v0.3.0`: alert-dialog, checkbox, dropdown-menu, popover, select, separator,
skeleton, sonner, switch, tabs, toggle and toggle-group, re-read before extracting at the products'
`dev` heads of 2026-12-06 09:20Z (Deploybot 68e2064, DD 54be820, SKF c85957f). Ten are
byte-identical in Deploybot and DD and ship as they are. Tabs ship in Deploybot's form, the one
whose selectors match what bits-ui 2.18 sets. Sonner's `Toaster` follows the `dark` class on
`<html>` itself (Deploybot's approach, which needs no product theme module); DD's `theme.mode`
toggles that same class, so DD sees no change, and a `theme` prop still overrides it.
`svelte-sonner` is an optional peer dependency. SKF has none of the twelve.

Ship `cn()` and the helper types, plus the primitives every product uses (alert, badge, button,
card, input, label, table, sheet), each in the reconciled form: DD's tooltip arrow fix, the
`FileList | null` input type, SKF's phone `data-label` table. Products then import them instead
of keeping a generated copy. Colours stay in each product's `app.css`; the components use only
the shadcn token names (`bg-primary`, `text-muted-foreground`, ...), which all three define.

Decided (Joe, 2026-12-06): the shared shadcn primitives live in product-kit, and each product owns
its styling and customisation (its tokens and theme in `app.css`). A product changes a shared
primitive through a product-kit PR, and keeps `shadcn-svelte add` for primitives only it uses.

Later, once the products converge: the CSRF fetch wrapper, the theme switch, and the app shell
(header, phone account sheet, page header).

### `server/`: redirect rules, sign-in helpers, roles, console handler

Extracted for `server/v0.3.0` after re-reading the products on 2026-12-06 at Deploybot `dev`
68e2064, DD `dev` 54be820 and SKF `dev` c85957f:

- `server/oauth/redirect` from DD `internal/oauthsrv/redirect.go` and SKF
  `api/internal/oauth/redirect.go`, still identical apart from package name and comments, with DD's
  tests. `validRedirect` and `redirectMatches` become `Valid` and `Matches`. Deploybot keeps its own
  MCP OAuth design (Joe, 2026-12-06).
- `server/signin`: `SetCookie` and `ClearCookie` from DD `internal/auth/service.go` and SKF
  `api/internal/httpapi/console.go` (same attributes; DD takes seconds, SKF a duration, the kit a
  duration). `SafeNext` is DD's `auth.SafeNext` unchanged; it is also the first stage of
  Deploybot's `safeNext` (`api/internal/api/console.go`), which then decodes and resolves the path
  and refuses its own routes, so Deploybot keeps those extra steps after the shared check (and its
  `bot_session` cookie, whose `Secure` comes from config). SKF's `signInNext` allows only the
  consent page and stays in SKF.
- `server/role`: the org role names all three use, with DD's rank (`internal/api/roles.go`
  `roleRank`) as `Rank` and `AtLeast`. Deploybot's project roles and DD's `project` role stay in the
  products; every role check stays in the product.
- `server/console`: one handler for the three SPA handlers. The shared rules (GET and HEAD only,
  `_app/immutable/` for a year, other files `no-cache`, a missing file under `_app/` is 404, no dot
  file is served) are the kit's; the differences are options: policy headers (`Header`), page file
  names (`Pages`, Deploybot `200.html` first), the page's `Cache-Control` (Deploybot `no-store`)
  and a per-request page hook (`Page`, DD's link previews). Where the products disagreed the kit
  takes the majority: a path with a dot segment gets the page (Deploybot, SKF; DD answered 404), and
  Content-Type comes from a fixed table (Deploybot's) so slim images give the same types. SKF
  gains the method check and the `_app/` 404, and loses its JSON "not built" answer (now 404).
  SKF's CSP built from the page's inline-script hashes stays in SKF and goes in `Header`.

### `web/`: CSRF fetch helper

Added for the next web release: `withCsrf(header, init)` and `csrfFetch(header, fetchFn)`. Each
console adds its CSRF header with value `1` to writes (Deploybot `console/src/lib/api.ts`
`CSRF_HEADER`, DD `withCsrf`, SKF `api()`); DD skips GET and HEAD, Deploybot and SKF only GET, and
the kit skips both (no product sends HEAD). The result's headers are a `Headers` object, so a
product test that reads them as a plain object changes on adoption.

### `web/`: list pages and confirms (batch 3)

For `web/v0.4.0`, from five Skill Forge requests (DD items ndsl, fhx7, 4egv, tbhg, tpu6) and the
roadmap thread's design, after reading Deploybot `dev` 68e2064, DD `dev` 557f300 and SKF `dev`
c85957f (prototype on branch `claude/project-thread-4pla00`, `ConfirmSheet` in PR 26):

- `bottom-sheet` is Deploybot's `console/src/lib/components/PhoneSheet.svelte` with the trigger
  optional and its own 44 px close button. It replaces SKF's local `ui/sheet`.
- `confirm` is DD's `console/src/lib/components/ConfirmAction.svelte` (props and "the caller
  closes" unchanged), with Deploybot's phone rule for dialogs (its `app.css`) as `max-sm:` classes,
  and Cancel really disabled while the action runs (bits-ui only ignored its clicks). Deploybot's
  `ConfirmAction` and `ConfirmForm` wrap form actions and stay in Deploybot.
- `data-table` takes DD's shape (state in, the kit renders cells, a `cell` snippet) and DD's
  comparison (`console/src/lib/table.ts`), with Deploybot's two-state header (`firstDir`, then
  toggle), its Sort button and bottom sheet for phones, and its stacked rows (`app.css` phone
  block and `phone-stack.ts`) as classes on the cells. Deploybot's table is link-driven over
  `$app/state` and could not be the base. No paging, selection, row click, cards or header
  filter menus yet; DD and Deploybot need those before they adopt it.
- `filter-bar` follows SKF's prototype layout; no product had a phone filter sheet. Its fields
  render once and swap into a bottom sheet on `phone.current`.
- `star-toggle` is new: neither Deploybot nor DD has one.
- `url-filters` is DD's `console/src/lib/listState.ts` (`readListParams` and `writeListParams` as
  `readParams` and `writeParams`, with an optional prefix, plus `parseSort` and `formatSort`), and
  a runes wrapper that writes with `goto` and ignores its own writes when the URL catches up.
- `phone` (root entry) is Deploybot's `console/src/lib/phone.ts` without `stripScrollBy`, made
  lazily so importing `cn` never touches `matchMedia`.

### `web/`: theme switch and the full data table (Phase 3, `web/v0.5.0`)

From the Phase 3 design (project file `kit-phase3/design.md`, approved by Joe 2026-12-06), read at
Deploybot `dev` 4494216, DD `dev` 5799574 and SKF `dev` 0a09a88:

- `theme` is Deploybot's `ThemeSwitch.svelte`, `theme.ts` and `static/theme-init.js` (system,
  light, dark; the family rule in `product-family-stack`), with the choice in `localStorage` under
  a key each product names instead of Deploybot's cookie, and `color-scheme` set beside the
  `dark` class so SKF's `light-dark()` tokens follow it. One `theme-init.js` for every product,
  reading its key from `data-key`; it trims and lowercases the saved value, so DD's
  `defect-drainer.colorMode` values still apply. DD and SKF had no "system" choice.
- `data-table` gains DD's paging (`pageRows`, `rangeLabel`, its pager and "Rows per page"),
  selection by key (`toggleId`, `setPage`, `pageState`, here `toggleKey`) and row click
  (`onrowclick`, `rowLabel`, `activeId` as `activeKey`, column `interactive`), from
  `console/src/lib/table.ts` and `DataTable.svelte`; pages count from 1 so they read well in a URL.
  `searchRows` is DD's rule (every word must match) with a column `searchValue`. DD's phone cards
  are not taken: every product stacks the table's rows (Joe's choice A1). `stack={false}` is for
  Deploybot's tables that hide columns themselves. `empty` may be a snippet (Deploybot's
  `emptyExtra`).

### `web/`: the app frame (Phase 3, `web/v0.6.0`)

From the same design (choices B1 and C1), at the same product heads:

- `AppShell` takes Deploybot's header (`console/src/routes/+layout.svelte`: skip link, brand, org
  and project menus, bell, account; one sticky row below 640 px) as an arrangement with snippets.
  `HeaderNav`, `NotificationsBell` and every product's start-up logic stay in the products.
- `AppNav` is SKF's page navigation (`console/src/routes/+layout.svelte`, `lib/nav.ts`
  `BAR_MAX`, the `.tab` and `.pill` rules in `app.css` as classes): tabs under the header, a
  bottom tab bar with "More" on phones. DD's header page buttons and phone side sheet
  (`MobileMenu.svelte`) are replaced by it on adoption. Since the release after `web/v0.24.3` a
  `NavItem` may name a `group` (DD asuw, for Tutored Ops' nine pages: work pages, a "Reference"
  section, then Analytics and Settings): tab dividers and headings, and sections in the More
  sheet, the shape of Briefed's labelled `Sidebar` groups. SKF and DD (six flat pages each) need
  none; Deploybot has no page navigation; Briefed and Tutored use the kit `Sidebar`, which already
  groups.
- `AccountMenu` is Deploybot's avatar dropdown and `AccountSheet.svelte` (`lib/avatar.ts`
  `avatarSrc`, `avatarInitial`), with Sign out as a callback instead of Deploybot's form post and
  the desktop-notifications row as the product's `extra` snippet. SKF's "signed in as" line and
  account sheet are replaced by it.

### `web/`: dialog, textarea, input-group, collapsible, radio-group (`web/v0.7.0`)

Lifted from Briefed (`binartist/bfd-webapp` be4dee4, `src/lib/components/ui/`) for Briefed and
Tutored, which are moving onto the kit (proposal: project file `agentic-apps/proposal.md`).
Compared with whitespace ignored, at DD `dev` 0ef9bab and Deploybot `dev` a238e90:

- `dialog` (11 files): DD and Deploybot differ from Briefed only in where `button` is imported
  from (both already take the kit's); DD's `dialog-content` also imports the overlay file directly
  instead of through `./index.js`. Tutored is 28 lines apart, cosmetic.
- `textarea`, `collapsible`, `radio-group`: identical in Briefed and DD; Tutored's `textarea` is
  5 lines apart.
- `input-group` (7 files): DD differs only in the `button` and `input` imports; Tutored is 19
  lines apart.

The kit copies are Briefed's with imports pointing at the kit's own `button`, `input`,
`textarea` and `cn()`. Overlay colour `bg-black/10` is the same as the kit's `sheet` and
`alert-dialog`. `command`, `avatar`, `progress` and `empty` stay in the products.

### `web/`: sidebar (`web/v0.8.0`)

Briefed (`bfd-webapp` be4dee4) and Tutored (`ttd-webapp` 9a3207e) hold the same 26-file
shadcn-svelte sidebar and the same 9-line `is-mobile` hook (768 px); none of DD, Deploybot or
SKF has one. They differ in 8 lines, each answered without product text in the kit:

- Phone sheet title ("Briefed menu" vs Tutored's translated `nav_menu`): a required `menuLabel`.
- Tutored hides the sheet's close button (`showCloseButton={false}`) and renders its own
  translated one: `showCloseButton` passed through to the kit's sheet.
- Width (16rem vs 16.5rem): no change; a product overrides `--sidebar-width` on the provider.

The hook moved into the sidebar folder (`is-mobile.svelte.ts`), the only user. Kit copies of
the pieces it uses differ from Briefed's: `sheet` adds `after`, `tooltip` wraps the arrow (DD's
fix), `input` types `files` as `FileList | null`, and Briefed's `button` grows icon sizes to
44 px below 768 px (the kit's does the same below 640 px from `web/v0.10.0`).

### `web/`: detail rows in `data-table` (`web/v0.9.0`)

Deploybot's Catalog & services table (bot-control-plane `dev` d77c6f7:
`console/src/routes/projects/[id]/CatalogSection.svelte`, `CatalogEntryRow.svelte`,
`console/src/lib/catalog-open.ts`) was the last table on Deploybot's local `DataTable`, because
the kit rendered one row per item. The kit takes its shape:

- A leading arrow button (`aria-expanded`, `aria-controls`) and a click on the row's background
  (Deploybot's `rowClickToggles` and `ROW_CLICK_IGNORE`, plus `summary`, `[role=button]` and
  `[role=checkbox]`) toggle a detail row under the row. `onrowclick`, where given, keeps the row
  click; the arrow still toggles.
- The detail row stays in the page, `hidden`, while closed, so `aria-controls` always names it;
  the snippet renders only while open.
- When columns hide below 640 px (Deploybot's `hideBelowSm`, now a kit column option), the detail
  row has a wide cell and a phone cell, each spanning the columns on view, so neither adds empty
  columns; the detail renders in the one on view (`phone.current`).
- Open rows are a set of row keys, bindable like `selected`; `ontoggle` hands them to the page
  instead, for Deploybot's open rules (rows forced open by a search or a logs link, Expand all).
  Paging and search count rows, never details.

Deploybot's own phone layout of the catalog (columns hidden, name cell carrying kind and command)
is kept with `stack={false}`; stacked tables get the arrow at the row's top left.

### `web/`: 44 px phone touch targets (`web/v0.10.0`)

Briefed (bfd-webapp be4dee4, `src/lib/components/ui/button/button.svelte`) grows its button to
44 px below 768 px in the variants: `min-h-11` on the base, `size-11` on every icon size.
Deploybot (bot-control-plane `console/src/app.css`) and SKF Cloud (skill-forge-platform
`console/src/app.css`) do the same below 640 px in product CSS (`min-height` and `min-width`
2.75rem on buttons); Defect Drainer gives coarse pointers an invisible 44 px `::before` instead.
Joe chose the kit button (DD items dsmp and view, 2026-12-07), at the kit's 640 px boundary:

- `button`: base `max-sm:min-h-11 max-sm:min-w-11`, icon sizes `max-sm:size-11`.
- `input-group`: `max-sm:min-h-11` on the group, `max-sm:size-11` on the icon button sizes, and
  no vertical padding on an inline addon that holds a button, so the button fits the group.
- The `max-sm:size-11` classes that `data-table` and `bottom-sheet` passed to their buttons came
  out (the button now has them); `filter-bar` keeps its 40 px clear button inside the field.

### `server/`: chat turn packages (`server/v0.6.0`)

`uistream`, `agent` and `turns` are written new, not lifted from a product: no product has Go
agent code. Their source is the Go chat spike (product-kit branch `spike/go-chat` at a9b3512,
report `spike/gochat/REPORT.md`) and the design Joe approved on 2026-12-07 (DD items wvrv and
hecf), which read Briefed's and Tutored's TypeScript chat APIs (bfd-backend 7947625, ttd-backend
f9dd357). Tutored's Go API is their first user, then Briefed's.

- `uistream`: a tool turn is byte-identical to the `ai` package's stream at 7.0.77 and 7.0.14,
  and so is a turn whose model call fails. `scripts/uistream-conformance` reads every golden
  stream with each pinned `ai` version in CI.
- `agent`: the spike's loop, with the model behind `Model` (`Stream(ctx, Request, w)`). Changes
  from the spike: the last step keeps its tools but is marked `Final` (Anthropic needs the tool
  definitions while the history holds tool calls, so the adapter sends `tool_choice` none rather
  than no tools), a call on it is not run, a cancel is read as Stop unless its cause is a
  deadline (so `agent` does not import `turns`), `Outcome.UsagePartial` marks a model call cut off
  before its final count, and the error part's text is an option.
- `turns`: Briefed's design (a disconnect is not a stop; Stop names a client-made UUID; keyed by
  user and id) with the stop flag in the product's own store, polled once a second, because the
  spike's in-process registry missed 49 of 50 stops in a burst on Vercel. The kit ships no schema;
  the suggested table is in the package doc.

Left open until Tutored's chat route is ported: a hook for Tutored's refusal reply and a wrapper
for its model logging and budget checks.

Turn controls for Briefed's home chat (DD 1m0e, `server/v0.20.0`), lifted from bfd-backend
16e09ff `src/agents/chat.ts`, which `agent.Run` could not express: the stop after the ask tools
(`askedTheUser`, a successful `askUser` or `askForm` result whose output is not `ok: false`)
becomes `Tool.EndsTurn func(output any) bool`; the repeat guard (`repeatedToolFailure` in
`prepareStep`, then `toolChoice: 'none'` and `withSystemNote`, a system message after the
history on that step only) becomes `Options.PrepareStep` with `StepPlan{Final, Note}` and
`Request.Note`, the guard's rule staying Briefed's; `CHAT_STEP_TIMEOUT_MS` (a timer re-armed at
each step, covering its tools, ending as a slow step rather than an error) becomes
`Options.StepTimeout` and `ErrStepTimeout`, the 5 s floor and env reading staying Briefed's.
Tutored's chat (ttd-backend) has no such controls today; the fields are unset there.

### `server/llm`: the Claude adapter (`server/llm/v0.1.0`)

A module of its own (design choice 1): the consoles never call a model and should not carry the
Anthropic SDK (`github.com/anthropics/anthropic-sdk-go/v2` v2.18.0, `go 1.25`, so the module stays
at `go 1.25.0`). It holds only `anthropic`: Joe chose Claude for every chat (2026-12-07); OpenAI
is used for speech only, so the spike's OpenAI adapter is not lifted, and `agent.Model` leaves
room for another provider as one more package. Changes from the spike: the app sets `Messages`
directly (it owns the request body), the final step sends `tool_choice` none, the tool schema
keeps every keyword, and `ServerToolOutput` lets the app shape provider tool output (Briefed reads
`{sources: [...]}`); web search's code execution results complete their parts (spike 7630294).
It requires `server` v0.6.0 (the first tag with `agent` and `uistream`); the `replace ../` it was
built with is gone.

Its tests replay recorded Claude streams (claude-haiku-5-5, 2026-12-07): a tool turn, a web
search turn and a cut-off tool call, from `anthropic/internal/record`, its own module, run on a
preview deployment that holds the key (data lines compacted, opaque values shortened). The
recordings showed two things the hand-written streams had wrong: `web_search_20260318` here ran
its searches directly (no code execution step; that path stays covered by a hand-written stream),
and a block cut off by `max_tokens` gets no `content_block_stop`, so the adapter now closes every
block still open at the end of a message. Refusal, context-window and paused streams cannot be
asked for on purpose and stay hand-written.

Since `server/llm/v0.2.0` (usage meter, item qqcy) each step reports the model that answered
(`Step.Model`; a refusal fallback can answer from another) and the 1-hour cache writes apart
(`Usage.CacheWrite1hTokens`, from `message_start`'s breakdown, capped at the final count), so
`server/usage` prices a turn call by call as Anthropic bills it. Additive.

Next (DD qwm9, for Tutored's Go phase 5, DD u0ku): Tutored's Node backend makes 15 single Claude
calls with no tools (`ttd-backend` `src/llm.ts` `CLAUDE_CALLS`: chat recap and title, practice
onboard, generate, OCR, translate items and wrap-up, dictionary, study notes, the material
synthesizer; practice evaluate and summary stream plain text), sends `fallbacks: "default"` on
every non-Haiku call, ends a refused chat turn with its safe reply and `content-filter`
(`src/agents/chat.ts` `withRefusalReply`), and sends the chat system prompt as three blocks, two
cached (`src/skills/chat.ts` `claudeChatSystemBlocks`). The adapter gains `Model.Call` and
`Reply`, `Fallbacks`, `RefusalText` and `SystemBlocks` for these. No other product calls Claude
from Go (Deploybot, DD, SKF and Ops checked). Additive: an unset field keeps today's requests and
streams.

`CheckKey` (2026-12-27, DD sya9): new, not lifted. Deploybot's owner saves the support agent's Claude key in its
console, and the server refuses a key that does not work. It is in the kit because the adapter and its SDK are. On
2026-12-27 Anthropic answered three made-up keys with 401 in under 50 ms. The other answers are from its
documentation: nobody has tried a key that is on hold, out of credit, or without access to the model.

### `server/`: personal sign-in, `password` and `session` (`server/v0.7.0`)

"Personal sign-in" is accounts for individual people (Tutored learners, Briefed job seekers), as
opposed to the consoles' organization sign-in. Design: Joe approved it on 2026-12-07 (DD item
b1m1, parent hecf). Four packages, built in order: `password` and `session` (this section), then
`account` and `signin/google`. Read from ttd-backend f9dd357 and bfd-backend 7947625.

- `password`: `src/lib/password.ts` is the same code in both apps (Node scrypt defaults, a 16-byte
  salt, a 64-byte key, stored `saltHex:hashHex`); Tutored's copy adds the 1024 maximum and the
  dummy hash. The kit reads and writes that format, tested on hashes made by Node. Changes: `Verify`
  runs one scrypt even for an empty or malformed stored hash (the apps left that to the caller),
  refuses a stored hash with more than two parts or a key that is not 64 bytes, and `Hash` refuses
  a password outside the bounds. Lengths count UTF-16 units, as `String.length` did. New
  dependency: `golang.org/x/crypto` v0.48.0 for `scrypt` (Deploybot has v0.36.0 indirectly; v0.48.0
  is the newest that leaves `go 1.25.0` and `golang.org/x/sys` as they are).
- `session`: Tutored's model (`src/lib/auth-tokens.ts`, `src/lib/sessions.ts`,
  `src/plugins/auth.ts`, the devices routes in `src/routes/account.ts`): a `ttk_` token of 32
  random bytes, which is the kit's `token` shape, only its SHA-256 stored, one table for the web
  cookie and the mobile bearer, last-used written at most hourly. Briefed's Better Auth sessions
  store the token as issued and cannot be converted, so Briefed users sign in once more at its
  port. Changes from Tutored: the table is behind a `Store` (ids are strings), expiry is checked
  against the kit's clock, the Bearer scheme is read in any case, the cross-site check applies to
  every path (Tutored's applied under `/api/`), drops the origin's default port before comparing,
  refuses two Origin headers and an http origin of the app's own host (loopback to loopback
  excepted); only the 43-character token body resolves, so Tutored's hand-seeded test tokens
  (`ttk_test-user-N`) must be minted with `token.New` at the port; the allowed-origins list and the forwarded-host reader are
  options. Not lifted: Tutored's refusal of an MCP bearer on `/api/` with `invalid_token` (a route
  rule; in the kit any other Authorization value is a guest) and its cookie attributes from
  deployment config (`Start` uses `signin.SetCookie`; `Issue` leaves the cookie to the app).

### `server/`: personal sign-in, `account` (`server/v0.7.0`)

The flows as functions over a product `Store` (design choice 1): the kit holds the rules, and each
app keeps its routes, bodies, error codes, tables and mail. Read from ttd-backend f9dd357:
`src/lib/sign-in.ts` (sign-in rules, the email check), `src/lib/email-tokens.ts` (links),
`src/lib/auth-limits.ts` and `src/lib/rate-limit.ts` (limits, the /64 rule), `src/routes/account.ts`
(register, verify, resend, forgot, inspect, reset, change password, change email),
`src/lib/better-auth.ts` (the Google linking hooks); and from bfd-backend 7947625 `src/lib/auth.ts`
(the same linking rule, which Tutored copied, and the same limits for reset and change).

Kept as they are: one scrypt on every sign-in path and one refusal for "no account", "no password"
and "wrong password"; `email_unverified` only after the password matched; limits that count every
address, with IPs and addresses stored as an HMAC and IPv6 counted by /64; `tte_` link tokens stored
as SHA-256, single use, 24 h, 1 h and 24 h; a newer reset or change-email link voids the older while
verify links each carry their own registration; a re-registration of an unverified address changes
nothing until its own link is confirmed; a resent link clears the stored password; a reset signs
every device out and voids every link; a Google sign-in that links to an unverified account removes
its password, sessions and links; Tutored's limit numbers are `DefaultLimits`.

Changes from the sources:

- The multi-statement steps (`ConfirmRegistration`, `ConfirmEmailChange`, `ResetPassword`,
  `ChangePassword`, `LinkIdentity`) are single `Store` methods, each one transaction, and delete
  from the session table themselves. "The account still has the address the link was sent to" is
  checked inside `ConfirmRegistration` and `ResetPassword` rather than by a read before them, and
  `ConfirmRegistration` also changes nothing on an account that is already verified (a verify
  link issued a moment after the owner confirmed would otherwise set a stranger's password or
  clear the owner's; Tutored has that gap).
- Forgot and resend return the lookup and the link as a `Later` for the app to run after its
  answer, where Tutored ran them in the background itself.
- `SignInWithIdentity` replaces Better Auth's linking: an identity is found by provider and
  subject; a new one needs the provider's verified-address claim both to create and to link. New
  rule: an account already linked to another subject of the same provider is not linked again
  (`ErrIdentityConflict`), since an address can pass to another person at the provider. From
  `server/v0.58.0` a proven account is joined only by the provider that runs the mailbox (xi9a below).
- Not lifted: the age box, mail sending and its text, "mail is not configured" (the app refuses
  before calling), Tutored's MCP disconnect on reset (its store does it inside `ResetPassword`),
  and running without a limiter salt in development (the limiter needs one; tests use
  `accounttest.MemStore`). `SkipVerification` covers local sign-up with no mail.
- Addresses and names are trimmed, lower-cased and cut as Node did (DD hg77, Tutored's Go port
  found the gap): `jsjson.Trim` and `jsjson.ToLower` (`value.trim().toLowerCase()`, so U+FEFF is
  trimmed, U+0085 is not, and "İ" lower-cases to "i" plus U+0307, which the address pattern
  refuses) and a name cut at 200 UTF-16 units, a halved surrogate pair stored as U+FFFD as node-pg
  sent it. No product had used `account` yet, so no stored account reads differently; Briefed's own
  rules (a looser address pattern, an uncut name) stay its port's to choose.
- `ConfirmRegistration` (DD e0ja) differs from both apps, which kept the password given at
  registration when its link was confirmed. The confirmer chooses the password on the confirm page;
  `ConfirmLink` on a sign-up link leaves the account without one. Tutored and Briefed both confirm
  in `POST /api/verify-email` and have to add the field.
- `RegisterWithoutPassword` and `InspectVerify` (DD rb7b) are what the web sign-in cards ask of a
  product. Deploybot has both by hand (bot-control-plane `api/internal/account/account.go`:
  `Register` makes up a password only to pass the check, `InspectVerify` reads the store itself);
  Briefed's move to the cards needs both. Tutored's store reads a link with an empty password hash
  back as one with no registration (ttd-backend `internal/accounts/store.go`, `scanLink`), which its
  adoption has to change; `accounttest.Fixture.WithoutPassword` checks it.
- `ConfirmEmailChange` (DD k9ik) differs from both apps too: they finished a change of email for
  whoever posted the link, signed in or not. It needs the session's user; `ConfirmLink` no longer
  takes such a link. It also signs the other devices out and returns the old address for a second
  mail (DD 6l4h); both apps kept every session and mailed the old address only when asked.
- `ConfirmOwner` (DD f2b9, `server/v0.24.0`) is new, not lifted: the check before an account
  deletion. Tutored needs it first (its deletion job and cancel are in ttd-backend PR 181); Briefed
  deletes by email request today (`web/src/lib/legal/privacy.md`) and already runs `account`. The
  rule is `ChangeEmail`'s (an account with a password gives it, linked to Google or not) plus the
  typed address for an account without one. The waiting period, the deletion job and the mails
  stay in each product: they depend on its tables.

### `server/`: personal sign-in, `signin/google` (`server/v0.7.0`)

The kit runs the Google handshake itself (design choice 3): Better Auth, which both apps use for
it (ttd-backend f9dd357 `src/lib/better-auth.ts` and `src/routes/auth-google.ts`, bfd-backend
7947625 `src/lib/auth.ts`), is a TypeScript library. The Go code is Defect Drainer's
(defect-drainer-control-plane 5799574 `internal/auth/service.go`: `GoogleStart`, `GoogleCallback`,
the signed state cookie; its fake issuer in `internal/auth/oidc_test.go`), which Deploybot's
`api/internal/auth/auth.go` matches in shape. Both consoles can adopt the package later, each as
its own cutover item.

- Kept from DD: state, nonce and PKCE S256 in an HMAC-signed, ten-minute cookie set with
  `signin.SetCookie`; the cookie cleared by every callback; the ID token checked by go-oidc and
  the nonce compared in constant time; the identity keyed by a constant provider name, not the
  token's issuer string.
- Changes from DD: it returns an `account.Identity` (subject, address, verified flag, name,
  picture) instead of upserting a user, and reports an unverified address rather than refusing it,
  since `account.SignInWithIdentity` decides; the state parameter is checked before Google's
  `error` parameter; a `Data` note for the app rides in the signed state (Briefed carried its age
  box in the OAuth state, Tutored in a cookie of its own); `prompt=select_account`, as both apps
  ask; the signature covers the cookie name; the picture is kept only as an https URL.
- Connecting a Google API (`server/v0.28.0`, Product Kit DD h5ie): `Config.Scopes`, `Config.Offline`,
  `Result.Token`, `Refresh` and `Revoke` extend the same handshake rather than add a second one.
  First user: Briefed's read-only Gmail connection (Briefed DD db53, Joe chose kit-first for its
  generic parts on 2026-12-22). No product has this code yet, so nothing was lifted; it is an
  extension of a package every product already uses, and sign-in is unchanged.
- Sign-in from a native app (`server/v0.29.0`, Product Kit DD 3cz6): `Verifier` checks the ID token a
  product's iPhone or Android app gets from Google's SDK, and shares the claim reading with
  `Callback`. First user: Tutored's mobile backend (Tutored DD qbct; Joe chose the kit for the check
  on 2026-12-22). No product has this code yet, so nothing was lifted; Briefed and the consoles have
  no native app. Sign-in through the redirect is unchanged.
- The redirect URI stays `/api/auth/callback/google`, so nothing changes in Google Cloud, and
  existing users keep working: both apps store Google's `sub` per account
  (`auth_accounts.provider_id` and `account_id`), which is what `Store.UserByIdentity` looks up.
- New dependencies: `github.com/coreos/go-oidc/v3` v3.21.0 (DD's version; `go 1.25.0`) with
  `github.com/go-jose/go-jose/v4` v4.1.4, and `golang.org/x/oauth2` moves from v0.35.0 (indirect)
  to v0.36.0 (DD's version; Deploybot is on v0.35.0 and moves up when it takes this tag).
- Not built: Google sign-in in the mobile app, which would be a second entry that accepts an ID
  token from the phone.

### `server/` and `web/`: several sign-in methods on one account (Product Kit DD xi9a, `server/v0.58.0`, `web/v0.62.0`)

Joe approved the plan on 2026-12-25: every product offers email plus two outside sign-ins (Google and
Apple for learners and job seekers, GitHub and Google for developers). Read on 2026-12-25 from the
products' `dev` branches: bfd-backend 2259637, ttd-backend 7707ad6, bot-control-plane 57ce1a8,
ttd-ops-backend 538c2b0.

- Three products run `account` and call `SignInWithIdentity`: Briefed (`server/internal/routes/google.go`),
  Tutored (`internal/routes/google.go`, for the web and for its app) and Deploybot
  (`api/internal/account/account.go`). Briefed and Tutored pass on the identity of `signin/google`;
  Deploybot runs its own handshake and fills the `Identity` in by hand.
- Their stores agree: one table of identities, unique on provider and subject, and the takeover of an
  unproven account in the same transaction as the link. Only Deploybot's table keeps the provider's
  address; none keeps a name to show for an identity.
- None lets a person see, add or remove a sign-in method. Tutored Ops takes only the handshake and its
  own list of addresses. Defect Drainer and Skill Forge Cloud are not on `account` yet.
- Whether Google runs a mailbox is Google's own rule: the address ends in `@gmail.com`, or it is verified
  and the ID token has `hd`. For any other address Google "is not authoritative"
  (https://developers.google.com/identity/gsi/web/guides/verify-google-id-token, read 2026-12-25).

New, not lifted, since no product has it: the joining rule on `Identity.HostsMailbox`, `Methods`,
`ProveOwner`, `AddIdentity` and `RemoveIdentity`, and the web `SignInMethodsCard`. `Store.LinkIdentity` keeps
what the three stores already do in one transaction and gets the decision too, so an account proven a moment
ago is not joined by mistake. Tutored has accounts with two Google identities from before: they are listed in
one row and removed together. The products keep their routes, their mail and its text.

### `server/account`: a second address with a password (DD qilu)

Joe approved the design on 2026-12-26: a person who signs in with a provider can add a different, unused address, a
taken one is refused and never merged, and the account keeps the address it was made with as its main one. Read at
each `dev` that day. Four products run `account`:

| Product | Identities table | To adopt |
|---|---|---|
| Deploybot (46fe0ee) | `app.user_identities`, `CHECK (provider IN ('google', 'github'))` | a migration lets it hold `email`; `/me` lists every row |
| Defect Drainer (9e9c96a) | `user_identities`, any provider | routes, two mails, the page |
| Briefed (dca1759) | `auth_accounts`, any provider; its own `credential` row holds the password | routes, two mails, the page |
| Tutored (bb9f799) | `auth_accounts`, any provider; no label yet | first `server/v0.58.0`, whose sign-in methods it does not have; `/me` shows a waiting `change_email` link as a change of address |

- New, not lifted: no product has it. It needs no `Store` method, so no product writes one: the address is an
  identity of the provider `email`, and the four stores set a first password in `ChangePassword` already.
- The link takes the purpose `change_email`, since all four link tables allow only that, `verify` and `reset`. Its
  stored hash is marked, so neither page accepts the other's link.
- Skill Forge Cloud, Tutored Ops and `marketing-os-kit` do not run `account`.

### `server/`: request safety, `clientip` and `ratelimit` (`server/v0.9.0`)

Phase 4 item 3, first of three parts (design approved by Joe on 2026-12-07; the write check, the
safety headers and the safe outbound fetch follow).

- `clientip`: the rule is SKF's (`api/internal/oauth/limits.go` `ClientIP` at f9c0c3b), the only one
  of the three that is right behind two proxies in a row: the peer, or when the peer is a trusted
  proxy the nearest `X-Forwarded-For` hop that is not one. With one proxy it gives what DD
  (`internal/auth/clientip.go` at ff97af7) and Deploybot (`api/internal/api/auth_http.go` `clientIP`
  at 3f3947d) give today; the tests are SKF's and DD's tables. `Header` is for Vercel, where Briefed
  and Tutored run and the platform overwrites the forwarded address itself. `Key` is DD's
  `limitKey` and the kit's own `ipKey`: IPv6 counts by /64.
- `ratelimit`: the counting that was inside `account` (fixed windows aligned to the clock, a
  product store, the wait until the window ends), now on its own so every limit can use it. It is
  how SKF (`oauth/limits.go`, `httpapi/server.go`), Briefed (`src/lib/oauth/rate-limit.ts`) and
  Tutored (`src/lib/rate-limit.ts`) already count. DD (`internal/api/httpsec.go`) and Deploybot
  (`api/internal/registry/limit.go`, `api/internal/auth/auth.go`) count in a sliding window today
  and move to fixed windows when they adopt it (Joe's choice: one rule everywhere). `MemStore`
  serves the three consoles, one process each; the two apps keep their Postgres table behind
  `Store`. `PerIP` leaves the 429 body to the product, because answer shapes differ.
  From `server/v0.10.1` a `MemStore` that is full of live buckets no longer refuses a caller it
  has not seen (DD's review of its adoption found that a flood of distinct keys locked everyone
  else out): it gives up one bucket instead, one under its limit before one at it.
  From `server/v0.15.0` `Limiter.Blocked` checks a window without taking a slot, so a product can
  count only failed attempts (SKF's failed token and session checks, DD item 0fbl): refuse a key
  that is `Blocked` before the lookup, `Allow` only on a failure. No product counted failures
  this way on 2026-12-14, so nothing was lifted. A Store opts in by adding `Count` (`Counter`);
  `MemStore` has it, and a Postgres Store at the apps' Go ports reads its row the same way.
- `account` now counts through `ratelimit`: `account.Rule` and `account.LimitStore` are aliases, and
  the buckets and waits are unchanged. Not breaking; `go vet` asks for named fields in a
  `Rule{...}` literal written outside the kit.
- Not taken: the limits' numbers and route lists, DD's per-token limits as such (the same
  `Limiter` with the token id as the key), and the signed address header the two apps' web
  servers add, which goes away with their static build.

Adoption is each product's own change, filed in its project once the tag exists.

### `server/`: request safety, `writecheck` and `httpx` (`server/v0.9.0`)

Phase 4 item 3, second of three parts.

- `writecheck`: the three consoles each check a write the same way, a header only their own script
  sets and the `Origin` of their one public address: Deploybot `consoleWriteAllowed`
  (`api/internal/api/console.go`, `X-Deploybot-Console`, plus `Sec-Fetch-Site`), DD `csrfOK`
  (`internal/api/principal.go`, `X-DD-CSRF`, `Origin` or `Referer`), SKF `consoleAuth`
  (`api/internal/httpapi/console.go`, `X-SKF-Console`). The kit's own `session.CrossSiteWrite` (listed
  origins, the request's own host over https, loopback pairs, no `Origin` allowed) is the fourth.
  `Policy` covers all four; `session.CrossSiteWrite` now runs on it with its behaviour kept (its
  tests are unchanged), except that a listed origin now matches in any letter case. A console
  passes `Header`, its origin in `Origins` and `SameOriginOnly`. Stricter for DD when it adopts:
  `Referer` no longer stands in for `Origin`; DD and SKF gain the `Sec-Fetch-Site` check. The
  header's web side, `withCsrf`, is already in `web/`.
- `httpx.Headers`: DD `withSecurityHeaders` (`internal/api/httpsec.go`), Deploybot's console headers
  (`api/internal/api/console.go`) and SKF's `logRequests` set the same three headers and mark API
  answers `no-store`; the referrer policy and the path lists are the product's.
- `server/console`, host options (`server/v0.11.0`, DD item ixq6): for Briefed and Tutored, whose
  web apps become static builds served by their Go servers with the public pages on the apex and
  the app on `app.` (ttd-webapp `main`: `src/routes/+page.svelte`, `plans/`, `privacy/`, `terms/`;
  bfd-webapp `/`, `/privacy`, `/terms`). Added: `Prerendered` (pages built as HTML),
  `NotFound` with `Redirect` (the apex sends old app addresses to the app host) and `ByHost`.
  Both apps deploy on Vercel, whose CDN caches a function's answer only on `s-maxage`, hence
  `ImmutableCacheControl`; the default stays `public, max-age=31536000, immutable` because
  Deploybot's contract (`docs/contracts/api-v1.md`) and Deploybot's and DD's tests pin it. Not
  taken: a per-path header hook (every header in the plan is per host), DD's `routeHosts` and
  SKF's MCP host switch (they route API hosts, not builds, and stay in the products).
- `httpx.Recorder`: the status-recording writer copied in DD (`internal/api/requestlog.go`), SKF
  (`api/internal/httpapi/server.go`), Deploybot (`api/internal/api/server.go`, `mcp/access.go`) and
  privately in the kit's `mcpkit`, which now uses this one.
- Not taken: each product's refusal answer and audit row, and the page's Content-Security-Policy
  (`server/console`).

### `server/`: safe outbound fetch, `safefetch` (`server/v0.9.0`)

Phase 4 item 11, built with item 3 (third of three parts).

- Base: Deploybot's registry guard (`api/internal/registry/guard.go` at 3f3947d), lifted with its
  tests: it is already Go, it dials the checked address by IP and checks again on the socket
  (`net.Dialer.Control`), so a name that changes its answer between check and connect gets
  nowhere, and it never uses the environment's proxy.
- Policy from Tutored's `src/lib/safe-fetch.ts` (bfa9bdb) and Briefed's `src/lib/jd-source.ts`
  (7947625): one deadline for the whole read, a body cap after decompression, a content-type list,
  redirects followed by hand with every hop checked, and Tutored's error codes, so its port keeps
  the same answers. `AllowHTTP` is for Briefed's http job links; `AllowHost` for its job-board
  list and Deploybot's registry hosts; a negative `MaxRedirects` for Briefed's board endpoints,
  which follow none.
- Each rule is the strictest of the three copies. The block list is their union. A host is
  refused when any address it resolves to is blocked, as Tutored and Briefed do; Deploybot today
  skips the blocked ones and dials the rest, so it gets stricter when it adopts this.
- `HTTP()` is for Deploybot's registry client, which speaks its own protocol: the same URL and
  address checks on every request and redirect, the redirect limit, and `Authorization` dropped
  when the host changes. Its registry logic, token realm handling and error codes stay there.
- DD and SKF fetch no user-given address today.

### After phase 3: what is still shared (phase 4)

A re-scan on 2026-12-07 of all five products against the kit at `dev` 47e7059 (`server/v0.7.0`,
`web/v0.10.0`): Deploybot `dev` 3f3947d, DD `dev` ff97af7, SKF `dev` f9c0c3b, Briefed
(`bfd-webapp` be4dee4, `bfd-backend` 7947625) and Tutored (`ttd-webapp` 56f9fea, `ttd-backend`
bfa9bdb). From here on every scan covers the five products (Joe, 2026-12-07). Already planned work
is left out (the `web/v0.10.0` bumps, the static-build handler, the answer-shape convention, the
phone-table fixes), and so is what Joe decided Deploybot keeps (its MCP/OAuth design and session
cookie). Joe chose items 1 to 5 as phase 4, then added items 10 and 11; nothing here is extracted yet.
Items marked Open wait for Tutored's Go port to reach them.

| # | Candidate | In | Verdict | Phase 4 |
|---|---|---|---|---|
| 1 | Local copies of components the kit has | DD, Deploybot | **Identical** to the kit's (import paths aside) | Yes |
| 2 | "No local copies" guard test | Deploybot, DD | **Divergent**: same job, two tests; none in SKF, Briefed, Tutored | Yes |
| 3 | Request safety helpers | all five | **Near-identical** jobs, drifted rules | Yes, design first |
| 4 | Release notes ("What's new") | all five | **Divergent** storage, same uses | Yes |
| 5 | Small page pieces | all five, each for some | **Divergent**: same names, different code | Yes, design first |
| 6 | Console Google sign-in | DD, Deploybot | DD **identical** in design to `signin/google`; Deploybot divergent | Later |
| 7 | Notifications bell | Deploybot, DD (SKF needs one) | **Near-identical** job, different code | View: yes (`web/notifications-bell`, `web/v0.24.0`); read and mark logic later |
| 8 | Consent page and connected agents | Deploybot, DD, SKF, Briefed, Tutored | **Near-identical** job, different grants | Card: yes (`web/consent`, `web/v0.20.0`); agents list later |
| 9 | Organization screens | Deploybot, DD, SKF | **Divergent** invite models | No |
| 10 | Account mail sender | Briefed, Tutored | **Near-identical** | Yes |
| 11 | Safe outbound fetch | Tutored, Briefed, Deploybot | **Near-identical** job, different code | Yes, with item 3 |
| 12 | Personal sign-in pages | Briefed, Tutored | **Near-identical** job, different code | Open |
| 13 | File storage and signed upload links | Briefed, Tutored, Tutored Ops, DD | **Near-identical** Supabase clients; DD's store is S3 | Client: yes (`server/storage`, `server/v0.41.0`); upload links open |
| 14 | Markdown display | Briefed, Tutored, DD | **Near-identical** job, different code | Yes (`web/markdown`, `web/v0.21.0`) |
| 15 | Voice input | Briefed, Tutored | **Near-identical** (same API) | With the chat composer |
| 16 | Confirm step and retry keys for agent writes | Deploybot, Tutored, Briefed | **Divergent** | Later |

1. **Local copies.** The products are on `web/v0.6.0` and still hold components the kit has had
   since `web/v0.7.0`, under `console/src/lib/components/ui/`: DD `dialog` (14 importing files),
   `textarea` (13), `radio-group` (4), `collapsible` (2), `input-group` (1); Deploybot `dialog`
   (21 importing files, 16 lines apart from the kit's). They go when each product takes
   `web/v0.10.0`. Deploybot's `combobox` has one product and stays (`breadcrumb` moved in `web/v0.17.0`). `command` is
   now in DD and Tutored and joins item 5. Briefed's local copies are covered by its adoption of
   the kit.
2. **Guard test.** Deploybot `console/tests/components-reuse.test.ts` and `kit-tables.test.ts`,
   DD `console/tests/reuse-guard.test.ts`. One check from the kit (no local copy of a component
   the installed kit exports, no colour literal in a page) replaces both and gives the other three
   products one.
3. **Request safety helpers.**
   - The caller's address behind a proxy: Deploybot `api/internal/api/auth_http.go` `clientIP`
     (one trusted proxy), DD `internal/auth/clientip.go` (rightmost forwarded address), SKF
     `api/internal/oauth/limits.go` `ClientIP` (skips every trusted hop). On Vercel the platform
     sets the forwarded address and the web app hands the caller's to the API (`bfd-backend`
     `src/lib/bff-trust.ts`, `ttd-backend` `src/lib/guest-allowance.ts`).
   - Rate limiter: in memory in Deploybot (`api/internal/registry/limit.go`,
     `api/internal/auth/auth.go` `hitIP`), DD (`internal/api/httpsec.go`) and SKF
     (`api/internal/httpapi/server.go`, `api/internal/oauth/limits.go`); in Postgres in Briefed and
     Tutored (`src/lib/oauth/rate-limit.ts`, `src/lib/rate-limit.ts`, the same fixed-window
     upsert), because memory does not hold across serverless instances. The kit's
     `account.Limiter` already counts through a store.
   - The check on console writes (a custom header plus `Origin`): Deploybot `consoleWriteAllowed`
     (also `Sec-Fetch-Site`), DD `csrfOK` (falls back to `Referer`), SKF `console.go`; the kit's
     `session.CrossSiteWrite` is a fourth version.
   - Security headers on every answer and the request log's `statusWriter`: one copy in each
     console.
4. **Release notes.** Deploybot parses an embedded `CHANGELOG.md` (`changelog.go`), DD keeps a Go
   list (`internal/mcp/whatsnew.go`), SKF a list of strings (`api/internal/httpapi/mcp_tools.go`);
   each feeds the MCP `whats_new` tool and the server instructions, and in Deploybot and DD a
   console page and a bell row. Briefed and Tutored have a notes list (`src/lib/release-notes.ts`),
   a Settings page and a "new release" dot (`src/lib/whats-new.svelte.ts`, 64 lines apart);
   Tutored serves the notes from its API, translated, and remembers the seen release per account.
   Each product's `whats_new` answer is its own contract and keeps its shape.
5. **Small page pieces.** Copy button and "shown once" secret card (Deploybot `CopyButton.svelte`,
   DD `settings/SecretOnce.svelte`, SKF `routes/tokens/+page.svelte`, inline in Briefed and
   Tutored); row menu (Deploybot's opens as a bottom sheet below 640 px, DD's does not; Briefed
   `RecordMenu`); page header (Deploybot, DD, Tutored); notice; loading, error and empty states
   (DD, Briefed); relative and local time (Deploybot `lib/format.ts`, DD `lib/relativeTime.ts`,
   Tutored `lib/datetime.ts`); the drawer resize handle (Deploybot `DrawerResize.svelte`, DD
   `jobs/SheetResize.svelte`, Briefed `chat/ChatPaneResizer.svelte`). Each needs a base chosen
   first. The status badge stays out: Deploybot's maps its own status words.
6. **Console Google sign-in.** `server/signin/google` was lifted from DD's
   `internal/auth/service.go`, which DD still holds. Deploybot's `api/internal/auth/auth.go` keeps
   its state on the server and is tied to the cookie it keeps.
7. **Notifications bell.** Deploybot (`console/src/lib/components/NotificationsBell.svelte`,
   `NotificationsList.svelte`, dev 2e17bcd) and DD (`console/src/lib/components/NotificationsBell.svelte`,
   dev a4165a9) share the trigger, the dot, the header with Mark all read, the error, loading and
   empty lines and the row; both files were last changed at the 2026-12-06 cutover. Deploybot's has
   the phone bottom sheet, two-line phone rows, the focus fix after Mark all read and the list as its
   own part, so it is the base; DD adds the popover's collision padding and the urgent row's
   screen-reader prefix. SKF needs a bell (platform issue 63, DD c9m9); Briefed, Tutored and Tutored
   Ops do not. The view moved to the kit in `web/v0.24.0` (Product Kit fn94; design
   `notifications-bell/design.md`). What a notification is, read state, marking, the poll, alerts,
   the desktop switch and the time wording stay in each product. The read and mark controller
   (Deploybot `createBell`, DD `BellModel`) and the desktop-notification preference are near-identical
   too and could follow once the view is adopted.
8. **Consent page and connected agents.** DD and SKF both run `oauth/authserver` and each has its
   own `console/src/routes/oauth/consent/+page.svelte` and agents list; DD's page handles several
   organizations, SKF's one. Briefed and Tutored each have one as well
   (`src/routes/oauth/consent/+page.svelte`, `src/lib/oauth-consent.ts`) and move to
   `oauth/authserver` at their Go port. Deploybot's (`console/src/routes/oauth/consent`,
   `lib/consent-page.ts`) is the fifth. The card moved to the kit in `web/v0.20.0` (Product Kit
   doeo; design `consent-markdown/design.md`, read at Deploybot 9af7b1a, DD a4165a9, SKF a5cb1b1,
   Briefed web 98d457c, Tutored web fcbd969): `ConsentCard` from DD's page (every state: warning,
   the reason Allow is off, busy, error), its form mode from Briefed, `ConsentUnavailable` from
   Briefed and Tutored, `ConsentScopes` for the list four of them show, and `consentRedirect`,
   Deploybot's and Tutored's rule (https, or http on loopback). Loading the request, posting the
   decision, the grant model (DD's several orgs, SKF's one), scope wording, remembered grants and
   the page around the card stay in each product. The connected-agents list is still each
   product's.
9. **Organization screens.** Switcher, new-organization dialog, members and invites exist in all
   three consoles with the same roles, but SKF invites a GitHub login, DD an email or a link, and
   Deploybot a link. Sharing the screens needs one invite model first, which is a product
   decision.
10. **Account mail sender.** Verify, reset and change-address mail through Resend with a plain
    HTTP call: `bfd-backend` `src/lib/email-verification.ts`, `ttd-backend`
    `src/lib/account-email.ts`. `account` left mail to the app, so each Go port would write the
    same sender. The mail text stays in each app.
11. **Safe outbound fetch.** Fetching an address a user or agent supplied without reaching
    private networks: `ttd-backend` `src/lib/safe-fetch.ts`, `bfd-backend` `src/lib/jd-source.ts`
    and `src/lib/ats-boards.ts`, Deploybot `api/internal/registry/guard.go`. The outbound half of
    item 3.
12. **Personal sign-in pages.** Sign-in form, forgot and reset password, verify email, change
    email and password, signed-in devices, in both apps (Briefed `SignInForm.svelte` and
    `components/account/`; Tutored `routes/login` and `routes/settings/devices`, `password`,
    `email`; both `forgot-password`, `reset-password`, `verify-email`). The server half is
    `password`, `session` and `account`.
13. **File storage and signed upload links.** Supabase Storage in Briefed
    (`src/lib/file-store.ts`) and Tutored (`src/storage/`, `src/lib/signed-upload.ts`); an S3-style
    bucket and one-time upload links in DD (`internal/objstore`, `internal/mcp/uploads.go`).
    The Supabase client moved to the kit as `server/storage` (Product Kit d95l; its own section below).
14. **Markdown display.** `marked` in all three: Briefed `Markdown.svelte` (with Mermaid), Tutored
    `Markdown.svelte` and DD `MarkdownBody.svelte` with `lib/markdown.ts` (both with DOMPurify).
    Moved to the kit in `web/v0.21.0` (Product Kit qceh; design `consent-markdown/design.md`
    part 2, read at DD a4165a9, Briefed web 98d457c, Tutored web fcbd969): DD's two layers are
    the base. `renderMarkdown` (layer 1, no DOM, the boundary: raw HTML never becomes markup,
    one scheme check, the kit writes every link, image and raw HTML tag) with Briefed's document
    options (images, heading ids), `sanitizeMarkdown` (DOMPurify) and the `Markdown` component
    with DD's Copy button and styles. Briefed's Mermaid, Tutored's stickers, speak buttons, nav
    links and streaming writer, and DD's per-job link policy stay in each product, as marked
    extensions or the `link` option. DD's `sanitizeHtml` passed `USE_PROFILE`, which DOMPurify
    does not read (it is `USE_PROFILES`), so its layer 2 ran on DOMPurify's defaults; the kit
    passes the html profile. Since Product Kit 95iz the `images` option can decide each image, for
    Briefed's notes from connected apps (`renderAppNote` in `web/src/lib/markdown-render.ts`, read
    at c4f2d9f). Tutored (ttd-webapp dev, read 2026-12-24) needs only `allow`, and `omit` for text
    another app wrote; its stickers are its own syntax, so an extension draws them.
15. **Voice input.** `src/lib/speech-input.ts` in both apps, the same API; it rides with the chat
    composer's extraction.
16. **Confirm step and retry keys for agent writes.** Deploybot's MCP `confirm` tool, Tutored's
    plan-then-confirm (`src/plugins/mcp/confirmations.ts`), Briefed's retry keys
    (`src/mcp/tools/once.ts`).

Left where it is: console sessions (stored forms differ; revisit after item 6), config and secret
loading, migrations, audit logs, the MCP organization tools, and the consoles' own sign-in pages
(the personal apps' sign-in pages are item 12).

### `server/`: account mail sender, `mail` (`server/v0.8.0`)

Phase 4 item 10 (DD dw7w). Briefed and Tutored send their account mail (verify, reset, change
address) through Resend with a plain HTTP call and no SDK: `bfd-backend` aacb565
`src/lib/email-verification.ts` and `ttd-backend` 8c26087 `src/lib/account-email.ts`. The two
senders are **near-identical**: the same endpoint, `{from, to: [to], reply_to?, subject, text,
html}` body, Bearer key, on only when `RESEND_API_KEY` and `EMAIL_FROM` are set, `EMAIL_REPLY_TO`
optional, one log line with the status on failure and no retry. The mail text differs (Tutored's is
translated, `src/lib/account-email-copy.ts`) and stays in each app. The consoles send no mail.

- In the kit: `Message`, the one-method `Sender` interface, `NewResend(Config)` with
  `ErrNotConfigured` for a missing key or sender (the app refuses before it calls `account`), a
  10 s timeout, `*StatusError` that carries the status only, and `mailtest.Recorder`.
- Changes from the apps: the kit never logs, and no error carries the address, the link or the
  key (the apps logged the kind and status; the app still can). A message with no address, two
  addresses, a line break in the address or subject, or no text is refused before any call.
- Left in the apps: the text and HTML, the "send after the answer" step (`account.Later`; on
  Vercel `waitUntil`), and Tutored's local-development mail log.

### `web/`: the kit guard (`web/v0.11.0`)

Phase 4 item 2 (DD g008). Deploybot (`console/tests/components-reuse.test.ts`, its colour and
portal rules) and DD (`console/tests/reuse-guard.test.ts`) each wrote a test that fails on a
colour literal; neither checks for a local copy of a kit component, so leftover copies went
unnoticed (phase 4 item 1). SKF, Briefed and Tutored have no such test. The two tests are
**divergent** in detail: Deploybot flags hex, `rgb(`, `oklch(` and `color-mix(in oklch`; DD adds
`hsl`, `oklab`, `lab`, `lch` and Tailwind palette classes. The kit takes the union, and lets a
`color-mix()` of tokens pass (the kit's own button mixes `--secondary` with `--foreground`).

- In the kit: `checkKitGuard({ root, allow })`, `findColourLiterals`, `kitComponents`,
  `formatViolations`, as an importable function the product's own runner calls (node --test in
  Deploybot and DD, Vitest in SKF, Briefed and Tutored), not a bin.
- Left in the products: their other rules (raw tables and buttons in routes, runes only, `fetch`
  through `$lib/api`, DataTable column widths, row-action labels, `forceMount`).
- Dry run on the products' `dev` heads (Deploybot 5918aed, DD ff97af7, SKF f9c0c3b, bfd-webapp
  c632eff, ttd-webapp da9e691) against the kit's components: Deploybot 1 local copy (`dialog`);
  DD 5 (`collapsible`, `dialog`, `input-group`, `radio-group`, `textarea`); SKF 1 colour literal
  (`aria-pressed:text-amber-500` in `routes/skills`); Briefed 3 local copies (`button`,
  `dropdown-menu`, `sonner`) and 12 colour literals (its Mermaid theme and the Google logo);
  Tutored 362 colour literals in its own components.


### `web/`: actions above the list (guard rule, `form-dialog`, `PageHeader` level)

DD lhzh (Joe, 2026-12-22): a page's, a section's and a list's bulk actions sit above the list, in
every product; the guard checks it, on by default. The rule is in the README, "Page layout".

- `form-dialog`: Deploybot's `console/src/lib/components/FormDialog.svelte` (63e3b3d) with its open
  rule (`dialog-open.ts` `nextFormDialog`) and focus return (`dialog-focus.ts`). One product had the
  component; SKF Cloud needed the same and put its "Propose a skill" form in `Confirm`. Changed on the
  way in: `bind:open`, `variant`, `icon`, `holdOutside` and `cancelLabel`, the phone sheet as classes
  (shared with `Confirm`), and a failure that settles after the person closed the dialog opens it again.
- Dry run of `action-below-list` on the products' `dev` heads: SKF Cloud (ee2b44b) 7 places in 6
  files; Deploybot (63e3b3d) 8 in 5; DD (2d42e64) 2 in 1; Briefed (3655aa3) 1; Tutored (1d049c0) and
  Tutored Ops (efef992) none. Every one was read. Two kinds may stay as
  listed exceptions: Deploybot's two "add a pattern" fields on the host Policy tab (an editor of a
  staged change) and its Transfer ownership card. Three plain buttons the rule cannot see are fixed by hand: DD "Add a GitHub account", and "sign out the other devices"
  in Briefed and Tutored.
- Briefed and Tutored have no guard test yet, so the rule reaches them only when they add one.
  Tutored also keeps its own `PageHeader`.


### `web/`: Settings pages (guard rule, `settings`)

DD hjde (Joe, 2026-12-22): one rule for every product's Settings pages, checked by the guard, on by
default. The rule is in the README, "Settings pages".

- `settings`: Tutored (ttd-webapp 1d049c0) `src/routes/settings/+page.svelte` draws each group with its
  `sectionLabel`, `card`, `row` and `chevron` classes; Briefed (bfd-backend 3655aa3)
  `web/src/routes/settings/+page.svelte` draws section headings and `RecordCard` links. Same job, near
  identical rows. `SettingsGroup` and `SettingsRow` take Tutored's layout, with an avatar slot, an unread
  dot slot and a failure line both pages have. New on the way in: `kind`, and a press on a row's text
  works its control.
- `settings-page` on the products' `dev` heads reports one page in each of four: Briefed (3655aa3),
  Tutored (1d049c0), DD (2d42e64, its project settings) and Tutored Ops (efef992, whose page lists each
  job stage's settings with `{#each}`). Deploybot (63e3b3d) and SKF Cloud (ee2b44b) have no Settings page.
- Briefed and Tutored have no guard test yet, so the rule reaches them only when they add one.
- Left for items of their own: the signed-in devices list (Briefed, Tutored), the connected apps list
  (five products) and the hand-made theme control (Briefed, Tutored; the kit has `ThemeSwitch`).

### Page width, `page-body` and the guard's `page-width` rule

DD 14ox (Joe, 2026-12-22): one page width, set by the kit. The rule is in the README, "Page width".
Survey of the products' `dev` heads:

- Tutored (ttd-webapp c9f43d7) writes a width in each page: 448, 512, 576, 640, 672 and 768 px, and
  none on Courses. Pages with `max-w-*` and no `w-full` in its flex column shrink to their content
  (Library, Signed-in devices).
- Briefed (bfd-backend 31cf566) `web/src/lib/components/PageShell.svelte`: 768 px, or 1152 with `wide`,
  for nearly every page. Defect Drainer (f69037f) `console/src/lib/components/PageBody.svelte`: 1600 px,
  or 576 with `narrow`. Same job, near identical: a centred column with two widths. `PageBody` takes
  Briefed's 768 and 1152, which are also Tutored's most used width and Deploybot's frame.
- Deploybot (deccbf1) and Skill Forge Cloud (210ea67) set `AppShell`'s `width` once, `6xl` and `5xl`, so
  their pages line up already. Skill Forge Cloud moves to `wide`.
- Defect Drainer and Tutored Ops (306d3e2) use `full`. At 1152 px in a 1440 px window Defect Drainer's
  Defects table cuts off its last button, so they stay there.


### Release notes, `server/release` (`server/v0.10.0`) and `web` `/release-notes`

Phase 4 item 4 (DD l64h). All five products keep release notes for the same uses, in five forms,
so the reading and showing is **divergent** code for one job:

- Deploybot 5918aed: `CHANGELOG.md` embedded and parsed by `changelog.go` (`## vX.Y.Z — date`,
  `- ` bullets, strict, newest first), the console's own parser `console/src/lib/changelog.ts`
  (code spans), the What's new page, the bell row, MCP `whats_new` and the instructions line.
- DD ff97af7: a Go list in `internal/mcp/whatsnew.go` named by release (`release-2026-12-06c`)
  with an `unreleased` first entry; `GET /api/whats-new`; the page; the bell; MCP `whats_new`.
- SKF f9c0c3b: one version and a list of strings in `api/internal/httpapi/mcp_tools.go`.
- Briefed c632eff: `src/lib/release-notes.ts` (semver list), the "new release" dot with the seen
  version in the browser (`src/lib/whats-new.svelte.ts`), Settings → What's new.
- Tutored (ttd-backend 8c26087, ttd-webapp da9e691): a list with five languages served by
  `GET /api/release-notes`, the seen version per account (`GET|PUT /api/me/whats-new`), the dot.

Joe chose one storage form (2026-12-07, "Build all three as planned"): Deploybot's changelog
format, widened so DD keeps its release names and its Unreleased entry, with one file per language
for Tutored. Deploybot's own file parses unchanged. Code spans stay in the text on the server
(agents read it) and are split in the page. Each product keeps its `whats_new` answer shape and
where "seen" is stored; `IsUnseen` holds the rule (a version not in the notes is unseen, unless
it is newer than the latest).

### Release notes on the web, `/release-notes` (`web/v0.12.0`)

The web half of phase 4 item 4 (DD l64h); the server half and the evidence are in
`server/release` (PR 34). The page code is **near-identical** where it exists: Deploybot
5918aed `console/src/routes/whats-new/+page.svelte` with `console/src/lib/changelog.ts` (code
spans as parts, no Markdown library), DD ff97af7 `console/src/routes/whats-new/+page.svelte`
(an "On dev, not released yet" heading, `#version` anchors), Briefed and Tutored
`src/routes/settings/whats-new`. The kit takes Deploybot's parts approach and DD's Unreleased
label as a prop, and the anchors both consoles use today. The "seen" dot's storage differs
(Briefed's browser, Tutored's account) and stays in each app; the rule is `isUnseen`.

### `web/`: small page pieces (`web/v0.13.0`)

Phase 4 item 5 (DD j0db, which absorbs j8sd), built from the approved design (project file
`phase4/design-page-pieces.md`, Joe 2026-12-07 "Approve as recommended"). First batch:

- `command`: DD's `ui/command` (ff97af7), the same generated files as Tutored's (da9e691), on the
  kit's `dialog` and `input-group`. **Identical** but for import order and one older class list.
- `copy-button`: Deploybot's `CopyButton.svelte` and `copy-text.ts` (5918aed), with its labels as
  props and `onResult` reporting a boolean. `secret-once`: DD's `settings/SecretOnce.svelte`
  rebuilt on it, so DD's card gains the "copy failed" line.
- `notice`: DD's `tests/Notice.svelte` (tones, icons, dismiss) with Deploybot's role rule and a
  success icon. Adds `info`, `warning`, `success` to the theme contract.
- `state`: DD's `LoadingState` and `ErrorState` (with Briefed's retry as `onretry`), Briefed's
  `EmptyState` on the shadcn `empty` primitive (bfd-webapp c632eff), which the kit gains.

Second batch:

- `row-menu`: Deploybot's `RowMenu.svelte` behaviour (5918aed: dropdown from 640 px, bottom
  sheet on phones, the action after close, `phoneOnly`, the sheet dropping the row's name) with
  DD's plain item shape (`RowMenu.svelte`, ff97af7) and `href` items. Deploybot's `row-menu.ts`
  (which items a catalog row gets) stays in Deploybot. DD's row menus become bottom sheets on
  phones.
- `row-action`: Deploybot's `RowAction.svelte` (`blockedReason`, dialog `trigger`, form submit)
  plus DD's `href` (DD `RowAction.svelte`). **Near-identical**.
- `page-header`: Deploybot's `PageHeader.svelte` layout with DD's help, count (`meta`) and filter
  row slots. DD's `primaryAction` becomes a `Button` in `actions`; DD's titles go from bold to
  semibold. Tutored's `PageHeader` is a phone back bar and is not this.
- `sheet-resize`: DD's `jobs/SheetResize.svelte` mechanism (two-way width, pointer and keys) in
  place of Deploybot's `DrawerResize.svelte`; where the width is saved stays in each product.

### `server/`: AI usage prices, `usage/price` (`server/v0.13.0`)

The usage meter, part 1 of 2 (Product Kit item qqcy; design `agentic-apps/usage-meter-design.md`,
approved by Joe on 2026-12-07). The Claude price table and the cost sum existed four times and had
drifted apart:

- Tutored `src/lib/prices.ts` (ttd-backend 867eaa8): dated rows in tokens, characters and minutes;
  cost frozen per usage row in micro-USD, rounded up; an unknown model charged at the dearest row of
  its family (Claude or not). One cache-write rate (5 minutes).
- Briefed `src/lib/usage.ts` (bfd-backend aacb565): Claude rows only, with Haiku 5.5's long-prompt
  rate priced per request; an unknown model at the dearest Claude rates; a dated id priced as its
  base. Sonnet 5.5 cache reads at $0.20 (the page says $0.10).
- Defect Drainer `internal/store/prices.go` (800caae): Claude rows with 5-minute and 1-hour cache
  writes; cost derived when read; an unknown model shown as unpriced; `[1m]` and dated suffixes
  dropped. No long-prompt rate, so Haiku 5.5 long prompts read low.
- SKF Cloud `skf.prices` (d00fbd8, `migrations/0001_init.sql`): the same columns as DD's, in
  Postgres, set by an operator, with no default rows (item pupi).

What the kit takes: the dated rows (Tutored's units, DD's two cache-write rates, Briefed's
long-prompt tier), DD's id rule (`Normalize`), the rounding up (Tutored and Briefed), and both
unknown-model rules, as two calls: `Cost` for reports (DD, SKF) and `Meter` for allowances (Tutored,
Briefed). Product rows for a model replace the kit's, so Tutored's speech and transcription rows and
any early price change stay in the product. `Claude()` was checked against Anthropic's pricing page
on 2026-12-07, so Briefed's Sonnet 5.5 and Opus 5.5 cache reads and Tutored's Haiku 5.5 long
prompts change to the page's prices when they adopt it.

Not taken: the usage rows and reports of DD and SKF, SKF's organization price overrides, credits
and percentages (how a product shows an amount), and Tutored's gateway rows. The rows, cycle and
allowance check come in `server/usage` (part 2).

### `server/`: AI usage meter, `usage` (`server/v0.13.0`)

The usage meter, part 2 of 2 (same item and design as `usage/price`). The cycle and the check
before an AI call are one rule in two products: Tutored's `src/lib/usage.ts` (ttd-backend 867eaa8)
says it follows "Briefed's built rule", and Briefed's `src/lib/usage.ts` and `src/lib/plans.ts`
`checkQuota` (bfd-backend aacb565) match it line for line: 30-day cycles from an anchor with
nothing written at rollover, `usage_counted_from` counting from later in the cycle, the Free
accounts' UTC-day breaker, no reservation (a request that starts under the limit finishes), and
recording that never fails the reply.

What the kit takes: the rows (Tutored's per-call shape: surface, model, call site, action, run key,
plan, counts, estimated, cost), a three-method `Store` each product implements on its own table,
the windows, `Check` (allowance first, then the breaker, as both do) and `Summary` (whole percent
rounded down, not capped). A chat turn is priced call by call from the new `agent.Outcome.Calls`,
which is how Anthropic bills and what Haiku 5.5's long-prompt price needs. A call cut off by Stop,
the deadline or an error pays what the provider reported (its input exactly) and at least an
estimate of its output (one token per 3 bytes streamed), marked estimated (Joe's choice,
2026-12-07), even when it was cut off before any visible byte; Briefed today bills only what the
provider reported. The agent counts the streamed bytes from the stream itself, so the estimate works with
any `agent.Model`.

Not taken: plans, their limits and prices, the HTTP bodies (Tutored's `limitCredits`, Briefed's
`scope` and resets), Briefed's resets and grants, the per-minute limit and Tutored's guest
allowance (rate limits, on `ratelimit`), the route-to-action map, and the meter bar in the web UI.

### `server/`: answer shape, request id and access log (`server/v0.12.0`)

Product Kit items `w06f` and `wty2` (Joe, 2026-12-07, "Approve all as recommended"), in
`server/httpx` beside the `Recorder` they use. Read at Deploybot dev 76614cb, DD 800caae, SKF
d00fbd8 and Tutored's ttd-backend dev; Briefed has no Go server yet.

- `WriteJSON`, `WriteError`: DD `internal/httpx/httpx.go` and SKF `api/internal/httpapi/server.go`
  hold the same `writeJSON` and `writeError` (**identical** but for the charset). The kit's
  `WriteError` takes a `snake_case` code and extra fields, not a sentence, per the convention in
  [api-answers.md](api-answers.md). Deploybot's `{code, msg, payload}` stays its own (exempt).
- `AccessLog`: the same line in four places: SKF `logRequests` (method, `r.Pattern`, status, ms),
  Deploybot's `route` wrapper (`api/internal/api/server.go`, the same four), DD `withRequestLog`
  (`internal/api/requestlog.go`, plus client IP and database counts, which become
  `LogOptions.Fields`) and Tutored's `go/internal/shell` (plus the request id). The keys are
  `method`, `route`, `status`, `ms`, `request_id`; SKF logs the pattern as `path` and Deploybot as
  `pattern` today, so their log queries change when they adopt.
- `RequestID`: Tutored's `go/internal/shell` (a server-made UUIDv4, the client's id ignored).
  Opt-in; no console sends one today.
- Not taken: the panic recovery and 500 answer (each product's own: Deploybot's envelope, Tutored's
  error store), Tutored's route table and switch back to Node (port bridge code), and CORS (rule 6:
  built when a product has a lasting cross-origin browser client).
### `web/`: native select (`web/v0.15.0`)

Product Kit item `4v2d` (Joe, 2026-12-07, "Approve all as recommended"). Hand-styled native
`<select>` elements in three products: SKF `console/src/lib/components/Select.svelte` (d00fbd8,
an `options` list, the Input's look), Briefed (10 files, such as `CvPhoneSelect`,
`DocumentSelect`, `LibraryAddDialog`) and Tutored (5 files, such as settings and login); Deploybot
and DD use none.

- Base: shadcn-svelte's `native-select` (registry `main`, nova style, which is the kit input's look)
  with its `Option` and `OptGroup`, plus the kit's phone rule (44 px, 16 px text below 640 px).
- Options are children, as in shadcn-svelte; no `options` prop. SKF's wrapper maps its list to
  `Option` children.
- Not taken: SKF's `data-slot="select"` (the kit's is `native-select`, so it does not look like the
  popover `select`).
- `selectClass` (`web/v0.57.0`, item `8h7k`): classes for the select itself, because `class` stays on
  the wrapper. Briefed's Career profile sets its inputs to 40 px on a raised background and keeps
  five plain selects for want of it. A larger `size` was not taken: it would fix the height only.
### `web/`: `sheet-resize` steps and reset (`web/v0.16.0`)

Product Kit item `8uc2` (Joe, 2026-12-07, "Approve all as recommended"). Deploybot's
`DrawerResize.svelte` and `drawer-width.ts` (76614cb) differ from the kit's `SheetResize` (DD's,
whose `JobDrawer` already uses it) in three ways; SKF, Briefed and Tutored have no resizable drawer.

- Key steps: Deploybot 16 and 64 px, the kit 20 and 80. Now the props `step` and `largeStep`, the
  kit's numbers as defaults.
- Double-click: Deploybot restores the drawer type's default width and clears the saved one. Now
  `onreset`, which the product implements; no callback, no double-click behaviour.
- Home and End: Deploybot has Home widest, End narrowest. Decided for the family: the kit's Home
  narrowest, End widest (the ARIA window-splitter rule, and what `aria-valuenow` reports), with no
  option to flip it. Deploybot takes the kit's keys and updates its resizable-drawer spec when it
  swaps `DrawerResize` for the kit's.

### `web/`: `sheet-resize` value range and lost capture (`web/v0.16.1`)

Product Kit item `8aso`, from Deploybot's review of its `web/v0.16.0` bump (bot-control-plane PR
113). Deploybot's `DrawerResize.svelte` set `aria-valuemax` and ended a drag on
`lostpointercapture`; the kit's handle did neither. Now `aria-valuemax` is `max`, or the window
less 48 px (the same upper limit the keys and drag use, following a window resize), and a lost
capture ends the drag like `pointerup`: the tint goes, later moves do nothing, and `oncommit` gets
the width reached. A bug fix; no prop changes.

### `web/`: badge tones, breadcrumbs and pager (`web/v0.17.0`)

Product Kit items `uy9r`, `diwh` and `47kq`, from the Tutored Ops survey (2026-12-13), checked
against all six products' `dev` branches that day.

- **Badge tones.** DD `console/src/lib/components/StatusBadge.svelte` (neutral, success, warning,
  error, info; solid or outline), Briefed `src/lib/components/ui/Badge.svelte` (neutral, info,
  warning, success, danger), Deploybot `StatusBadge.svelte` (an outline kit badge with its own
  status colours) and Tutored Ops (`TextFlagChips`, `BriefFieldName`: classes on the kit badge).
  The kit `Badge` takes `tone` (`neutral`, `info`, `success`, `warning`, `error`, the `Notice`
  names): DD's soft fill over any variant but `outline`, which takes DD's tinted border. Each
  product keeps its own status-word-to-tone map, and Deploybot keeps its `text-status-*` colours.
- **Breadcrumbs.** Deploybot's shadcn `breadcrumb` primitive and `Breadcrumbs.svelte`
  (bot-control-plane 700b1bb) move as they are. The `items` wrapper adds a nav `label` and plain
  text for an earlier item without `href`, which SKF's repository page needs (its hand-written
  crumbs on 3 pages). Tutored Ops' `PdfCrumbs` is the same trail.
- **Pager.** The `DataTable` pager is now `Pager`, and the table renders it. Tutored Ops'
  `ListPager.svelte` was a copy of it, and Tutored's practice issue pages (`practice/issues`,
  `backlog`) hand-build translated previous and next links. So `Pager` takes every word as a prop
  and `href(page)` for server-paged links. The range text's `data-slot` is now `pager-range`
  (it was `data-table-range`; no product reads it).
- **Load more on phones** (DD `2n1r`, `web/v0.23.0`). Not an extraction: Joe asked for it on
  SKF Cloud's Skills page (SKF DD `hyrr`, 2026-12-14), and no product has a paged Load more
  today (checked on every product's `dev`, 2026-12-14). `DataTable`'s opt-in `phoneMore` swaps
  the pager for `LoadMore` below 640 px; `LoadMore` is exported beside `Pager` for lists that are
  not a table (Tutored's practice pages, Deploybot's lists) when they want it.
### `server/jsjson`: JSON as Node writes it (`server/v0.14.0`)

Product Kit item `ur46` (Joe, 2026-12-13, "Build as recommended"). Tutored
(ttd-backend `go/internal/jsjson`, dev 80f1995, 713 lines) and Tutored Ops (ttd-ops-backend
`server/internal/jsv`, 433 lines) both hold JSON as JavaScript does so their Go ports answer
and store files byte for byte as the Node servers did. Same design: an ordered `*Object`
(array-index keys first, ascending), JSON.parse into nil, bool, float64, string, `[]any` or
`*Object`, JSON.stringify with JS number formatting and escaping.

What each had alone, and where it went:

- Tutored: Fastify's body rules (byte order mark, `__proto__`, `constructor.prototype`), now
  `ParseBody` beside a plain `Parse`; lone surrogates kept as WTF-8 and written as `\uXXXX`;
  `int`, `int64`, `json.Number`, `[]string` and `Raw` in `Marshal`; `NewObject(kv...)`; the
  shallow `Object.Clone`. All kept.
- Tutored Ops: indented output (`JSON.stringify(v, null, 2)`), now `MarshalIndent`; keys placed
  when set rather than sorted when read; the deep `Clone(v)`; `Value`. All kept.
- Shared JS helpers both had: `String`, `Truthy`, `Trim`, `IsSpace`, `Len16`. Moved.
- One product only, staying local: Tutored's `ToNumber`, `Slice16`, `SliceUnits`, `USV`, `Join`;
  Tutored Ops' `TypeName` (zod's names), `Less16`, `Sort16`.

Behaviour that changes for a product moving to it: Tutored's `Parse` is the kit's `ParseBody`,
and its `Number` wrote `null` for NaN and Infinity where the kit's writes `NaN` and `Infinity`
(as Number#toString; `Marshal` still writes `null`). Tutored Ops' `Stringify` dropped a value it
could not write, where `Marshal` returns an error; its `NumberString` is `Number`. The tests
compare with output from Node 22 (`jsjson/testdata/gen.mjs`).

### `server/pgdb`: pooler exec mode and JSON arguments (`server/v0.21.0`)

Product Kit item `58jl` (Joe, 2026-12-18). Briefed's Go backend bound a `[]byte` to a `jsonb`
column (CV Score). Its tests passed on a pool in pgx's default mode; production, through
Supabase's transaction pooler, failed with 22P02 for every user (Briefed `aw0r`, fixed in
bfd-backend PR 165 with `string(raw)` and a test pool in production's mode).

How each product connects, read on each `dev` 2026-12-18:

| Product | Production exec mode | Where set | Tests build their pool with |
|---|---|---|---|
| Briefed (`bfd-backend` 88c0a17, `go/`) | `exec` | `internal/db.Config` | `internal/pgtest` (own `ParseConfig`; mode added in PR 165) |
| Tutored (`ttd-backend` 786bc95, `go/`) | `exec`, caches off | `internal/db.poolConfig` | `db.FromEnv`, production's own |
| Deploybot (`bot-control-plane` 8182bf6) | pgx default (`cache_statement`) | the URL | `db.Open`, production's own |
| Defect Drainer (`defect-drainer-control-plane` d66f74c) | pgx default, `database/sql` | the URL | `db.OpenPostgresDSN`, production's own |
| Skill Forge Cloud (`skill-forge-platform` 242718b, `api/`) | pgx default | the URL | `store.Open`, production's own |
| Tutored Ops (`ttd-ops-backend` 537d4e3, `server/`) | pgx default | the URL | `NewDB`, production's own |

Measured on Postgres 16 with pgx 5.7.2 and 5.13.0 in all five exec modes: a `[]byte` bound to
`json` or `jsonb` works in the three modes that ask the server for parameter types and fails in
`exec` and `simple_protocol` (sent as `bytea` hex, 22P02); a `map[string]any` cannot be encoded
in those two; `string` and `json.RawMessage` work in all five, with or without a cast.

What moved: Briefed's and Tutored's hand-written pooler settings are `pgdb.Pooler`; the fresh
schema per test that Briefed (`pgtest.Pool`) and DD (`standbyPG`, `pgOIDCApp`) both write is
`pgtest.Schema`; `pgtest.Config` builds the test config with the product's own production
function, so the mode cannot differ, and defaults to `Pooler` when a product passes none.
`pgdb.JSON` is new: the argument form that works in every mode. No lint: a `[]byte` is right for
a `bytea` column (Deploybot's and SKF's token hashes), so only a test in production's mode can
tell the two apart. Migrations, roles and per-test databases (SKF, Deploybot) stay with each
product.

### `server/skillstore`: live versioned skills and prompts (`server/v0.22.0`)

Product Kit item `ycc1` (Joe, 2026-12-18): a shared store so products change skill and
system-prompt text from their own database, with no release. Joe chose to build it in the kit
before a second product has the code; Briefed adopts first (Briefed `gj3x`), Tutored and Tutored
Ops later. How each product holds that text today, read on each `dev` 2026-12-18:

| Product | Skill or prompt text | Where |
|---|---|---|
| Briefed (`bfd-backend` 7ef6c67, `go/`) | Four built-in skills (CV writing, onboarding, rehearsal, survey), Markdown embedded in the binary, version = first 12 hex of its SHA-256 | `go/internal/skills` (`files/`, copies of `src/skills/**`) |
| Tutored (`ttd-backend` 6ec246a) | Chat and practice prompts as TypeScript, copied into Go as JSON | `src/skills/chat.ts`, `go/internal/routes/chatpromptdata.json` |
| Tutored Ops (`ttd-ops-backend` 6db5abf) | Inspect and refine prompts in code | `src/inspect-llm.ts`, `src/image-refine.ts` |
| Skill Forge Cloud (`skill-forge-platform` 242718b) | No prompts of its own; reads registry files and checks each one's sha256 against `registry-lock.json` | `api/internal/registry` |
| Deploybot, Defect Drainer | None (no model prompts served from the API) | |

What the kit holds: the version and pin rules, the hash over text and extra files, the cached
live load with the embedded fallback, and the registry check. SKF checks each file's hash;
`FromRegistry` also checks the exact file set and the package integrity (the lock's per-file
lines in the lock's own order, which is not byte order), checked against all 85 skill packages
of registry commit ac1b824 and against `behavior-diagnosis`' eight fetched files. What stays in
each product: its tables and Store, which skills it stores, its private layer after the Skill
Forge text, and how its operator stores and pins a version.

### `web/`: stat row (`/stat`, DD 1zpj)

Scan of all six products' dev heads, 2026-12-14:

- **SKF Cloud** `console/src/lib/components/UsageTotals.svelte` (dev 1d60d3a): a kit card holding a
  2-column, `sm:` 4-column grid of a muted `text-xs` label over a `text-lg font-medium
  tabular-nums` value, with an optional muted sub-line. Used on the Skills and Project pages.
- **Deploybot** `console/src/routes/hosts/[id]/OverviewTab.svelte` (dev 5487533): the same
  label-over-value shape as a `dl` grid (Status, Last seen, CPU, Memory, Load), 2 columns.
- **Defect Drainer, Briefed, Tutored, Tutored Ops**: none. Their `dl`s are label/value rows in
  dialogs and detail pages, not tiles.

So the kit takes SKF's markup as `StatRow` and `Stat`, as a `dl` so the pairs read as pairs, with
no card of its own (SKF keeps its card, Deploybot's host page can use it bare).

### `web/`: record header (`/record-header`, DD rivn)

Design approved by Joe 2026-12-19 (separate entry, `RecordLabel` inside it, 768 px touch boundary
in the toolbar). Survey of all six products' dev heads, 2026-12-19:

- **Briefed** (`web/`, kit web v0.25.1): CV and cover letter pages build their own heading with a
  score chip that opens a breakdown, a page count with a Shorten button, a template link, sent
  status and a toolbar (rendered or plain view, phone select, Edit text, Score). Adopts first
  (t6m7).
- **Defect Drainer** (v0.23.0): the defect detail is a dialog (`DefectDetailDialog.svelte`) with a
  row of its local `StatusBadge` (`label`, `tone`, `variant`, `title`, `href`), which
  `RecordLabel`'s props follow; `level={2}` and `headingId` exist for it.
- **Deploybot** (v0.24.0): host and project pages (status, agent version, health; range select,
  Refresh, Manage access). Catalog entries have no page yet.
- **SKF Cloud** (v0.24.2): skill, project and repository pages, with breadcrumbs and a loose row of
  period and project selects under the title.
- **Tutored** (v0.17.1): practice record, dictionary entry and practice issue pages under its own
  sticky bar; every string is translated, so the kit carries none.
- **Tutored Ops** (v0.24.3): pack, PDF job and lesson pages, with a badge row in `PageHeader`'s
  filter slot today.

`PageHeader` (about 50 files, mostly list pages) is unchanged; the two share the `before` slot.

### `web/`: approval page pieces (`/approval`, DD g2ic)

Design approved by Joe 2026-12-22 (project file `approval-g2ic/design.md`, section 5).

- **Briefed** (bfd-backend 3655aa3): `web/src/routes/approvals/[id]/+page.svelte` is the card
  (request, status line, fields against the record now, records a delete removes, Approve and
  Decline), and `web/src/routes/settings/connected-apps/+page.svelte` has the three switches. Lifted
  from there. Its word diff (`DiffText`) stays and goes in `ApprovalFields`' `value`.
- **Tutored** (ttd-webapp, ttd-backend 7b6a300): needs the same page for edits and deletes by connected
  apps (DD uffa, bhfi), with every string translated, so the kit carries only default labels.
- **Deploybot**: its setup request page approves a whole project setup with its own form; not adopting.
- **Defect Drainer, SKF Cloud, Tutored Ops**: no held changes.

New on the way in: the unverified warning from `ConsentCard`, the check on a record's link, and focus
that comes back after a decision. A "waiting for you" list stays in each product until two show the
same one.

### `web/`: approve pages, `ApprovalWho`, `AppShell`'s `bare` and the guard's `decision-page` rule

DD w8u5 (Joe approved the design 2026-12-24). The rule is in the README, "Approve pages". Survey of the
products' `dev` heads:

- **Skill Forge Cloud** (c384e83): catalog review (`/catalog/[id]`), organization skill review
  (`/org-skills/[short]`), agent consent and, since the design, a computer's sign-in (`/oauth/computer`),
  all inside `AppShell` with the organization switch. The two reviews ask again in a `Confirm`, and the
  Catalog list has an Approve button in its rows.
- **Deploybot** (363e281): `/setup/[id]`, `/fill/[id]`, `/fill-file/[id]`, `/connect/[id]`, `/device`,
  `/enroll` and agent consent, inside `AppShell` with the organization and project menus. Only the consent
  page uses a kit card, so the guard sees the others once they show `ApprovalWho`.
- **Defect Drainer** (641eec7): agent and product consent on one route, inside `AppShell`; the second card
  is in a component, which is why the guard follows imports.
- **Briefed** (4516aac): `/approvals/[id]` is inside the drawer and is its own markup; consent stands alone
  (`isStandaloneRoute`), its own markup too.
- **Tutored** (ttd-webapp 7b406f5): both pages stand alone already (`isStandaloneRoute`). The kit takes that
  shape: one function that the layout asks, which the guard asks too.
- **Tutored Ops**: no sign-in, no decision pages.

### `web/`: what an approval touches, at a glance (`/approval`, DD d26j)

Joe approved Deploybot's design 2026-12-26 (`docs/spec-approval-effects.md` in its repository, PR 278),
which gives the shared pieces to the kit. The decision pages on the products' `dev` heads that day, and
the touches each one's strip needs:

| Product | Decision pages | Strip |
|---|---|---|
| **Deploybot** (64cc154, the design's branch) | 12 pages: setup, value, file, registry, copy, database backups, move and restore, host removal, new host, device, agent consent | `access`, `host_files`, `programs`, `secrets`, `data` |
| **Skill Forge Cloud** (0cdea56) | catalog review, organization skill review, a computer's sign-in, agent consent | `access`, `sharing`, `skills` |
| **Defect Drainer** (9e9c96a) | agent consent, product consent (files reports, can be told which summaries are approved) | `access`, `data`, `sharing` |
| **Briefed** (bb23e26) | an assistant's change (creates, edits, deletes; some reach other people: surveys, shared job ads, reports), agent consent | `access`, `data`, `sharing` |
| **Tutored** (be62243) | an app's change (edits, deletes, a permission, a report), agent consent | `access`, `data`, `sharing` |
| **Tutored Ops** (5b11259) | agent consent | `access`, `data` |
| **Marketing OS** (f7fb1c4) | none yet: the repository holds only its README and rules | |

- No product needs all, and no product's strip fits the others: `host_files`, `programs` and `secrets` say
  nothing in Briefed. So the kit owns the names, icons and order, and each product its fixed subset.
- `sharing` and `skills` are the kit's additions to Deploybot's five.
- Three colours, no new tokens: `success`, `warning` and `destructive`, which `Badge` and `Notice` use.
  Tutored has no `--color-success` yet. Measured in a browser with each product's `app.css`, light and
  dark: every word and shape of these pieces has at least 4.5:1 (lowest 4.54:1, Tutored's muted text).
- Tutored's consent page (`/oauth/consent`) has its own markup, so it adopts `ApprovalLevel` and
  `ApprovalTouches`, not the card's `impact`.
- `ApprovalStory` (Deploybot's amendment A2, bot-control-plane PR 280, approved by Joe 2026-12-26) fits where an
  approval makes something possible later or an agent left a note: Deploybot's setup, the agent consents. A
  delete or a single edit, as in Briefed and Tutored, is the whole story by itself and shows none.
- The cards require `impact`, and the guard's `decision-impact` rule asks a page with a form of its own for both
  pieces (Joe, 2026-12-26). It cannot see Tutored's consent page, which draws neither card nor `ApprovalWho`.

### `web/`: long texts on an approval page (`/approval`, DD 7mmb)

Two products show a change's whole text in `ApprovalCard`, always open and above the buttons, on their `dev`
heads of 2026-12-26:

- **Briefed** (bb23e26): `TextDiff` in `ApprovalFields`, in a 448 px column (`StandalonePage`, which it shares with
  sign-in). With a note of 50 lines, Approve was 2,326 px down the page on a computer, and is 714 px down with `texts`.
- **Tutored** (be62243): the server's removed and added lines in `ApprovalFields`, in a column of its own of 576 px.
- **Skill Forge Cloud** (0cdea56) shows a skill's files under the card, at 768 px, so its buttons are above them already.
- **Deploybot** (64cc154) has forms of its own and no comparison; Defect Drainer and Tutored Ops have consent pages only.

### `web/`: the choices of a connected app (`/approval`, DD 5y33)

The web half of `server/approval`'s choices (see "a choice for each connected app" under `server/`). Read at
each product's `dev` on 2026-12-27:

- **Briefed** (bfd-backend e97751c): three account-wide `ApprovalSwitches` on Connected apps. It can tell an app
  that proved its web address from one that named itself, so the first kind gets the list on the connect screen.
- **Tutored** (ttd-webapp be62243): the same three switches. Every app there names itself, so the choice is in
  Settings only.
- **Deploybot, Defect Drainer, Skill Forge Cloud, Tutored Ops, Marketing OS**: no such setting, nothing to adopt.

New, not lifted: `ApprovalChoices`, the `locked` row and the card's `choices` line. The areas and their words
stay in each product.

### `web/`: report card and connection panel (`/report-card`, `/connection`, DD 9wg9)

The web half of the shared feedback channel (DD w69n), read 2026-12-22.

- **Tutored** (ttd-webapp 003176b): `src/lib/components/chat/ReportCard.svelte` is the report card, lifted
  from there. It has no connection panel yet; its owner page for the Defect Drainer connection needs one.
- **Briefed** (bfd-backend 3655aa3): no report code; its plan (DD 1f24) needs the same card. The Gmail section
  of its open PR 220 (`web/src/routes/settings/connected-apps/+page.svelte`) has the panel's shape: name,
  account, dates, Connect as a link, Disconnect behind `Confirm`. It is the panel's second user.
- **Defect Drainer**: the other end of the connection; nothing to adopt in its console.
- **Deploybot, SKF Cloud**: no report route today; the card could open from the account menu later.
- **Tutored Ops**: a local tool without sign-in; stays out.

Changed on the way in: the kinds are real radios (arrow keys work), colours come from tokens, a draft past
the limits is cut instead of leaving Send off without a reason, and focus comes back after a send. Tutored's
transcript helpers (`src/lib/report-card.ts`) stay: they know its message shape.

`ReportAdditionCard` and `ReportCard`'s `addMore` and `match` (DD adoz, 2026-12-22) are new: no product has them. Tutored's
approved design (DD t0of) is the first user, in its chat and in the list of `/report-panel` (below), whose
`actions` snippet has room for them.

### `web/`: report button, panel and list (`/report-panel`, DD ouhp)

Read 2026-12-22. Joe chose to build this in the kit before a second product has it ("Build it, without the
owner box"), because the button belongs to the shell that products share.

- **Tutored** (ttd-webapp 7be9649): Settings → My reports (`src/routes/settings/my-reports/+page.svelte`) is
  the list, lifted from there. The button stood in its side menu's footer, beside Settings, until
  2026-12-23; it is now a row in Settings, Help and feedback, the place for every product (Joe, 2026-12-24).
  Its owner box "Who sent this?" (PR 132) stays there until a second product needs one.
- **Briefed** (bfd-backend): no report code yet; its plan (DD 1f24) needs the same form and list.
- **Deploybot, SKF Cloud**: no report route today. **Defect Drainer** receives the reports.
- **Tutored Ops**: a local tool without sign-in; stays out.

New on the way in: the form outside a chat, pictures picked from the device with their upload shown, and
the pictures of a sent report. Older reports that fail to load keep the button that loads them.

Rows that open in place (DD ul3h, 2026-12-27): `ReportList` showed every report in full, so 20 of them made
a page of about 4,660 px on a phone. Joe chose one row per report, several open at once. Deploybot (its Help
and feedback page, bot-control-plane de21047), Tutored (My reports) and Briefed (the panel) use the list by
now; Defect Drainer, SKF Cloud, Tutored Ops and Marketing OS do not.

### `web/`: email account pages (`/sign-in`, DD 2ody)

The web half of `server/account`, read 2026-12-22. Two products had these pages, near-identical in shape:

| Page | Tutored (ttd-webapp dev) | Briefed (bfd-backend dev) | In the kit |
|---|---|---|---|
| Sign in | `src/routes/login/+page.svelte` | `web/src/lib/components/SignInForm.svelte` | `SignInCard` |
| Sign up | same page | same form | `SignUpCard`, without a password (Joe, 2026-12-22) |
| Forgot | `src/routes/forgot-password/+page.svelte` | `web/src/routes/forgot-password/+page.svelte` | `ForgotPasswordCard` |
| Mailed link | `confirm-sign-up`, `reset-password`, `ExpiredSignUpLink.svelte` | `verify-email`, `reset-password` | `SetPasswordCard` for both |
| Refusals | `src/lib/auth-errors.ts` | `messageFor` in each page | `accountErrorText` |

From Tutored: the four views of a link page, focus on the new view's heading, the hidden username field.
Changed: the token comes in the fragment, not `?token=`; an ambiguous 401 never reaches a product's
signed-out handling; a password can be shown; field errors are the kit's text, not the browser's, so they
follow the page's language. Deploybot (bot-control-plane e1cbcfa, `docs/spec-email-sign-in.md`) adopts
first. Left in the products: change of password and of address.

The age box and Google's logo followed (DD m6o5, read 2026-12-24). Briefed (bfd-backend dev,
`web/src/lib/components/SignInForm.svelte`) and Tutored (ttd-webapp dev, `src/routes/login/+page.svelte`)
do the same: a box "16 or older and agree to the terms", Google and the form greyed but pressable until
it is ticked, a press that moves to the box, `age=1` on Google's address, `ageConfirmed` in the sign-up
call, and `error=age_required` when Google made no account. The box stands above every way in, as in
Tutored; Briefed had it under the form, with a hint at Google. The words stay in the products. Both draw
Google's older flat logo on their own outlined button; the kit's follows Google's rules as of 2026-12-24
(newer logo, fixed light and dark colours), the one exception to its rule on literal colours. Defect
Drainer and SKF Cloud have no email accounts; Tutored Ops has no sign-in.

### `web/`: connection rows and the short activity list (`ConnectionRow`, `/activity-list`, DD hz8n)

Joe, 2026-12-22: the layout of a connections page comes from the kit. Briefed (bfd-backend 5102252)
`web/src/routes/settings/connected-apps/+page.svelte` had Connect Gmail under up to 50 activity rows.

- One product has the page today. Tutored's owner page for its Defect Drainer connection is the next
  (it can use the panel or the row), so this is built ahead of the second user, on Joe's word.
- Reused: `ConnectionPanel`'s words, states and confirm, `RowMenu`, `SettingsGroup` for the groups,
  `Badge`, `Notice`, `Confirm`. New: only the row's layout and the list.
- `action-below-list` with plain buttons, on the products' `dev` heads: Briefed (5102252) the two Gmail
  buttons; Deploybot (b8b426a) "Check Docker usage" under the mounts table in `DiskUsageCard.svelte`; DD
  (bff73fd), SKF Cloud (958b44a) and Tutored Ops (306d3e2) none. Tutored (bf992b4) has no guard test yet;
  it would see 8 places in 5 files, most of them decision cards in the chat.
- Left in Briefed: its list of connected AI apps, which five products have in their own form.

### `web/`: shared translation (`/i18n`, DD 134z)

Joe asked for it on 2026-12-22 for every product, and approved the spec the same day. One product had
translation: Tutored (ttd-webapp a905a91), with 1,692 keys in five languages. The others have none, so
this is lifted from one product ahead of the second, on Joe's word; Deploybot adopts next, in
Simplified Chinese.

| Piece | From | Changed in the kit |
|---|---|---|
| `createI18n` | `src/lib/i18n.svelte.ts` (980dc2e) | The storage key, the languages and the English table are the product's. Added: plurals, languages that load when chosen, a choice of English or the browser's language on a first visit, and regions for formats. Values are filled in one pass, so a value with braces stays as typed |
| `matchLocale` | the same file's browser match | By language and script: `zh-HK` and `zh-MO` find Traditional Chinese (Tutored gives them Simplified) |
| `LanguageSwitch` | four hand-made switchers (landing page, footer, sign-in, Settings) | The kit's `native-select`; in `AccountMenu`'s dropdown a submenu, since a menu takes the arrow keys |
| `LanguageLinks` (DD f5su) | deploybot-site's header links (e0faa24) and tutored-site's icon and select (8db5515), both hand-made | One look for both ways of switching: the 文A icon, the current language and an arrow in a field's box. A `<details>` of links, since deploybot-site ships no JavaScript |
| Formats | Deploybot's `console/src/lib/format.ts`, `time-zone.ts` and `notifications.ts` (b43ceae), fixed to en-NZ; Tutored's date helpers | Over `Intl`, in the product's language. Nothing to show is `""` (Deploybot writes "n/a", Tutored the raw text) |
| `errorText` | `docs/api-answers.md` | Reads the kit's answer and Deploybot's `{code, msg, payload}` |
| Guard rule `i18n` | `scripts/check-i18n.ts` (980dc2e) | Parses the page instead of matching lines, so text over several lines and in `{a ? 'x' : 'y'}` is seen; adds empty texts, plurals and value names |

The kit's own text was about 80 English strings: label defaults, and some fixed in the markup
("Close", "Select page"). They are one table now, in English and Simplified Chinese. Products support
different languages, so each supplies the kit's text in its others (`createI18n`'s `kit`, Joe,
2026-12-22, DD tbzj); the kit does not add them one by one. No outside library: Paraglide needs a build plugin in each product and a rewrite of Tutored's 1,740 calls.

Stays in Tutored: its study-language names, tutor names in every text (`tWithTutorNames`), and the
language of the learner's content. The rule was run on both products' `dev`: Tutored passes once its
tutor names are listed in `values`; Deploybot has 1,253 pieces of typed-in English in
`console/src/routes`.

### `web/`: organization switch and name box (`/org-switch`, `/handle-field`, DD fuw8)

The web half of `server/org` and `server/handle`, read 2026-12-22. Skill Forge Cloud has a native select
in its header and in the account sheet, and two copies of a name box on its Organization page; Defect
Drainer has a menu (`OrgMenu.svelte`) that also links to settings and "New organization"; Deploybot has
no switch.

- From Skill Forge Cloud: the select, which is the phone's own picker, and the name rule's text.
- From Defect Drainer: the switch stays on the current organization until the product has moved.
- New, from the approved plan: the account comes first as "Your account", and one sentence for each
  refusal, in English and Simplified Chinese.
- Left in the products: the page and its forms, the calls, and Defect Drainer's menu links.

### `web/`: move a project (`/move-project`, DD icb9)

The web half of moving a project. Only Defect Drainer has it (`DangerZoneSection.svelte`, `dev`,
2026-12-22); Skill Forge Cloud is next, on Joe's approval of the plan.

- From Defect Drainer: only organizations the person owns are offered, the reason a project is held
  shows inside the dialog, and warnings go to the page the person lands on.
- New, from the approved plan: the dialog says how many people lose access and how many invitations and
  links stop working, and waits for those numbers before it can be confirmed.
- Left in the products: the section around it, the calls, the words for what holds a project and for
  what follows it.

### `web/`: tip card (`/tip-card`, DD amus)

One product has it today: Tutored (ttd-webapp bf992b4, `src/lib/components/chat/ChatTipBanner.svelte`,
used by `HomeModules.svelte` and `CanvasHeader.svelte`). Deploybot, DD, SKF Cloud, Briefed and
Tutored Ops have none. It is in the kit on Joe's word (2026-12-22), not on the two-product rule.

- Its text was a fixed `amber-950` with no dark colour, 1.2:1 on the dark card. The kit's text is the
  theme's own.
- A separate entry, not options on `Notice`: a `Notice` has a tone that sets its icon, colour and
  role, and a tip has none of these. As options, the icon, the second button and the borderless form
  would each have to say what they mean for an error.
- One component for both places: Tutored's card and its header line are one component with the same
  fault, so `compact` covers the header.
- The card shows the whole text, where Tutored cut it at two lines; `compact` still cuts it, since the
  bar's height is fixed.
- Left in Tutored: which tip shows, the 10 seconds, the fade, the roll and the bar's background.

Title and actions (DD 0szv, 2026-12-23). Tutored replaces its timed tips with one card per feature, in a
design Joe chose; it is in the kit on Joe's word ("Build it"). Only Tutored needs it today.

- Options on `TipCard`, not a new entry: it is the same card, icon and close button, and Tutored's text
  tips move to it.
- `title` is what changes the card: the region role, the layout and the muted text. `actions` needs a
  title, because buttons do not belong in a live message.
- Left in the product: when the card shows, and remembering that it was closed.

### `web/`: help tip and heading tips (`/help-tip`, DD y2kj)

Joe asked for tips on table headings on 2026-12-24, for Skill Forge Cloud's Project Skills list, instead
of a tip on every row. The icon is Defect Drainer's (641eec7, `console/src/lib/components/HelpTip.svelte`
and `helpTip.ts`), which has the hover, tap and keyboard rules; Skill Forge Cloud is its second user. The
others have a `Tooltip` or a `Popover` and no help icon.

- Not the kit's `Tooltip`: a tap closes it, so a phone cannot read it.
- The panel's `aria-controls` target exists now. In Defect Drainer's copy bits-ui drops the id given to
  the panel, so the icon names an element that is not there.
- A `tip` on a `DataTable` column, and the two parts exported, because the Project Skills list is a
  plain `Table` with `stackLabels`.
- On a phone the headings are hidden when rows stack, so the tips go behind one button above the
  rows. An icon beside each label in each row would repeat the tip on every row.
- Left in the products: the texts, and which columns need one.

### `web/`: two-line text (`/clamp-text`, DD vj2m)

Joe asked for it on 2026-12-24: even rows in Skill Forge Cloud's tables, a description of two lines at most
and the whole text on hover, built in the kit. Two products already cut table text to two lines, by hand and
with no way to read the rest in the list:

| Product | Today | Where |
|---|---|---|
| Defect Drainer (dev, 2026-12-24) | `line-clamp-2` on the title, surface, reporter and source of a defect, and on test runs and plans | `console/src/routes/(app)/+page.svelte`, `(app)/tests/+page.svelte` |
| Tutored Ops (dev, 2026-12-24) | `line-clamp-2` on a pack's title | `ttd-ops-console` `src/routes/+page.svelte` |
| Skill Forge Cloud (dev, 2026-12-24) | Descriptions in full, so uneven rows | `console/src/lib/components/ProjectSkills.svelte`, `ProjectRules.svelte`, `routes/catalog`, `routes/org-skills` |

Briefed and Tutored use `line-clamp` in cards and chats, not in tables; Deploybot does not cut text this way.

- Always two lines, with no option for another number: that is the rule Joe gave, and it keeps lists alike.
- The opening rules and the panel are `HelpTip`'s, now shared (`help-tip/tip-control.svelte.ts`,
  `tip-panel.svelte`). The one difference is a 300 ms wait on hover, because a table is full of these texts.
- Two lines on a phone too, with a tap for the rest: in full, a long list there gets much longer. No room is
  kept for a second line, since stacked rows are not compared side by side.
- In a row that opens on click, the click stays the row's: hover and the keyboard still show the text.
- Left in the products: which texts are cut, and the page or drawer with the full description.

### `web/`: agent progress (`/agent-progress`, DD xmbo)

Joe asked for it on 2026-12-22 after a long run of email lookups in Briefed's chat. Two products show an
agent's progress in a chat. DD's job chat (988e10f, `console/src/lib/jobs/chat/JobChat.svelte`) folds its
log lines under one "Agent working" row and keeps that; Deploybot, SKF Cloud and Tutored Ops have no chat.

| Product | Today | Where |
|---|---|---|
| Briefed (bfd-backend 80ce5d9) | A row per tool call in the reply, kept until the turn ends, and the running call again above the composer. A tool with no words reads "Working on it"; `searchJobMail` and `readJobMail` have none, so each email adds that row | `web/src/lib/chat-activity.ts`, `components/chat/ChatMessages.svelte`, `ChatWorkingHint.svelte` |
| Tutored (ttd-webapp e3d88a8) | One line in place of the typing dots, for two of its tools | `src/lib/components/chat/ChatCanvas.svelte` (`typingActivity`), `ChatMessages.svelte` |

- From Tutored: one line, replaced in place. From Briefed: the words for each tool, by name and input.
- From Joe (2026-12-22): it follows the agent's text, or is the first line when there is none, and looks
  like Claude's own: moving dots, a word, the seconds. Briefed's line above the composer goes.
- New: the line stays on the last call until the next one or the answer's text, so it does not switch
  back and forth in a run of short calls. A tool with no words leaves the `idle` text.
- `server/uistream` needs no change: it sends each call once, and the list was the page's own.
- Left in the products: the words, and showing the line only while a turn runs. Nothing
  stays when the turn ends, as in both today.

### `web/`: bar list (`/bar-list`, DD 1q5v)

Asked for by Tutored's Progress page (layout A, approved by Joe). Scan of all six products' dev heads,
2026-12-22:

| Product | Today | Where |
|---|---|---|
| Defect Drainer (f69037f) | `BarList`: name, count and a thin bar on the largest count, in a card with a title; 7 on the Analytics page | `console/src/lib/components/analytics/BarList.svelte` |
| Briefed (31cf566) | The same rows by hand for a survey's choices ("4 · 40%"), and the rubric's score areas with the bar between name and value | `web/src/lib/components/SharedSurveyTotals.svelte`, `web/src/routes/settings/skills/[slug]/RubricView.svelte` |
| Tutored (ttd-webapp 0e4bad0) | None yet; the approved sketch has the same row plus a line under it with a trend and a tag | the Progress page to come |
| Deploybot (deccbf1), SKF Cloud (210ea67), Tutored Ops (306d3e2) | None | |

- From DD: the name, and one component that takes rows. From Briefed: the value as text, the bar hidden
  from screen readers (DD gives each bar the `meter` role, which reads the value twice).
- From Tutored's sketch: the note, the tag, the tone and the row with too little data.
- Its own entry, not part of `/stat`: `Stat` is one total in a `dl` grid, this is a list on one scale.
  Not "ranked": the kit keeps the order it is given.
- `max` is the caller's. DD passes its largest count.
- Left in the products: the title, the card, the order and all words. Usage meters (Briefed, Tutored) and
  progress bars are one value against a limit, another shape, and stay.

### `web/`: section navigation (`/section-nav`, DD jh1e)

Joe asked for Defect Drainer's settings sidebar in every product on 2026-12-23, and approved the design
that day. Scan of all six products' dev heads, 2026-12-23:

| Product | Today | Where |
|---|---|---|
| Defect Drainer (e0dc014) | A sticky sidebar with the section in view marked, a "Jump to" menu below 768 px, the hash following the scroll; 8 sections on Project settings | `console/src/lib/components/settings/SettingsShell.svelte`, `routes/(app)/settings/+page.svelte`, `activeSection` in `projectSections.ts` |
| Briefed (bfd-backend cb2bfe3) | A document's headings, nested, with the one in view marked: a rail, or a fold-out list on a phone | `web/src/lib/components/TableOfContents.svelte`, `scroll-spy.svelte.ts` |
| SKF Cloud (1433fcf) | None; its project page has 10 sections for an owner, 7 for a member. Adopts first (its item gi6o) | `console/src/routes/projects/[id]/+page.svelte` |
| Deploybot (3b4f755), Tutored (ttd-webapp 761415f), Tutored Ops (61460d3) | None found | |

- From DD, as it was: the sidebar, `activeSection`, a jump that holds until the person moves, landing
  after data loads, no smooth scroll with reduced motion, `replaceState` for the hash.
- Changed: plain groups of items in place of DD's stores and its Project and Org lists; `native-select`
  for the menu; the switch at 880 px of the page's column, not 768 px of the window; focus moves to the
  section after a click, as with a plain link; a page that scrolls in an element of its own works too
  (Briefed, Tutored).
- New: nothing under five items (Joe). While a linked section is held, content that loads above it no
  longer pushes it away: SKF's project page loads three sections on their own.
- Left in the products: which sections a person sees, and DD's leave guard. Briefed's
  `TableOfContents` stays: it lists a document's nested headings, not a page's sections.

### `web/`: long notices (`NoticeList` in `/notice`, DD ld6h)

Joe approved it on 2026-12-23 ("Build it"), after 15 lines in one warning filled the top of a Skill Forge
project page. Scan of all six products' dev heads, 2026-12-23, for a notice made of a list:

| Product | Today | Where |
|---|---|---|
| SKF Cloud (452d415) | One line per skill in one warning, 1 to act on and 14 expected; clashes the same way on two pages. Adopts first (its item k311) | `console/src/routes/projects/[id]/+page.svelte`, `routes/repos/[...repo]/+page.svelte` |
| Briefed (bfd-backend 56aa755) | A CV template's warnings, one line each in a grey box | `web/src/routes/library/templates/[id]/+page.svelte` |
| Defect Drainer (cdbb8df) | A save's warnings as a list under "Saved" | `console/src/lib/components/settings/SettingsSection.svelte` |
| Deploybot (3b4f755), Tutored (ttd-webapp efaac15), Tutored Ops (61460d3) | None found: their notices say one thing | |

- A component beside `Notice`, not options on it: `Notice` is a live message in one tone, and this is
  part of the page, whose look follows from what is in it. It has the same box, icon and colours.
- One foldable group, since the one page that needs it has one.
- Left in the products: which lines need action, all words and counts. Defect Drainer's stays a
  `Notice`: it answers a save, so it has to be read aloud.

### `server/webui`: the handler's neutral name (`server/v0.23.0`, DD crdq)

`server/console` served every product's built front end, consoles and end-user apps alike.
"Web UI" is now the one generic name for that front end in every product (Joe, 2026-12-19). The
package moves unchanged to `server/webui` (same `Handler`, `Options`, `Redirect`, `ByHost`,
same cache rules); `server/console` forwards to it for one release, marked deprecated, and goes
in the next server minor. Users of `server/console` at their dev heads on 2026-12-19: Deploybot
`api/internal/api/console.go` (8182bf6), DD `internal/ui/handler.go` (7c8c809), SKF
`api/internal/httpapi/console.go` (242718b), Briefed `internal/web/web.go` (ca59d99), Tutored
Ops `server/internal/app/console.go` (d7752a2); Tutored's `go/` does not use it yet.
Earlier sections and the import lists above say `server/console` as it was when written.

### `server/webui`: `NoIndex`, one way to stay out of search (DD xz5h)

Read at each product's `dev` on 2026-12-24, after Search Console reported pages of four products:

| Product | How the app stays out of search | Where |
|---|---|---|
| Tutored (ttd-backend 3fdf139) | `X-Robots-Tag: noindex`, and `Disallow: /`, which hides it | `internal/web/web.go` |
| Briefed (bfd-backend 1b2f643) | The same two | `server/internal/webui/webui.go` |
| Defect Drainer (39ad97d) | `X-Robots-Tag: noindex` on every host; `/robots.txt` gets the page | `internal/api/hosts.go` |
| Deploybot (f46dd75) | A robots tag in `app.html`; the console also serves the public site's `robots.txt` and `sitemap.xml` | `console/src/app.html`, `console/static/` |
| Skill Forge Cloud (10e8479) | A robots tag in `app.html`; `/robots.txt` gets the page | `console/src/app.html` |
| Tutored Ops | Not needed: a local tool | |

Off by default, because the same handler serves public pages on an apex host (`Prerendered`). Left
out: canonical links, sitemaps and 404 pages of the landing sites, which each site has and
`site-check` checks.

### `server/approval` and `server/toolparity`: writes that wait for the person (DD g2ic)

Joe approved the design and build on 2026-12-22, once Tutored became the second product that needs it.
Read at Briefed `dev` 3655aa3, Tutored `ttd-backend` `dev` 7b6a300 and Deploybot `dev`, 2026-12-22:

| Product | Today | Where |
|---|---|---|
| Briefed | Held as a pending change; the person approves on a page. The status is written after the tool ran, in a statement of its own | `server/internal/mcpserver/approvals.go`, migration 077, `internal/routes/toolparity_test.go` (PRs 218, 219) |
| Tutored | The assistant itself confirms a plan; its confirm already applies inside one transaction | `internal/routes/mcpconfirm.go` (DD uffa, bhfi, nt1g) |
| Deploybot | The assistant proposes a setup, the person approves it on a console page | `api/internal/api/setup_requests.go`, migration 0046; keeps its own |
| Defect Drainer, Skill Forge Cloud | MCP tools, no approval step | |
| Tutored Ops | No MCP | |

What moved: from Briefed the kinds and their defaults, the write check
(`TestEveryWriteToolIsGated`), the retry rule, the seven days and the parity check
(`TestToolParity`); from Tutored the apply inside the transaction. What changed against Briefed: the
status and the change are one transaction, so there is no `running`; `expired` is computed, not
stored; a write tool in neither list is held, not run; a person has at most 50 changes waiting. What
stays in each product: its table and Store, the tools and lists, routes, the page and its words, and
the rest of the answer an assistant gets. The error code and the tool name are the kit's constants, the
same in every product (Joe, 2026-12-22).

### `server/approval`: a choice for each connected app (DD 5y33)

Joe approved the design on 2026-12-26 (project doc "Approval choice when connecting an app"): per app and
by area, starting on "ask first", with deletes and sharing always asking. Read at each product's `dev`
on 2026-12-27:

| Product | Today | Where |
|---|---|---|
| Briefed (bfd-backend e97751c) | Three switches for the whole account (edits, deletes, creates), and four tools that always wait (`alwaysHeld`), in its own code | `server/internal/mcpserver/approvals.go`, `web/src/routes/settings/connected-apps/+page.svelte` |
| Tutored (ttd-backend bb9f799, ttd-webapp be62243) | The same three switches, on `server/approval` | `internal/routes/mcpwrites.go`, `src/routes/settings/+page.svelte` |
| Deploybot, Tutored Ops | A privileged step or a paid recording always asks; no setting | |
| Defect Drainer, Skill Forge Cloud | No change waits | |
| Marketing OS | No connected apps | |

What moved: Briefed's `alwaysHeld`, as `Gate.Always`. What is new: areas and choices for each
connection. The areas, their words, the storage and the pages stay in each product, and
`oauth/authserver` needs no change, since a product passes its own data through `Approve`.

### `server/toolparity` covers the app's screens (DD 7rnn)

`Check` compares an in-app agent with MCP, so it never reports an action that both lack. In Tutored it
missed that a connected app cannot talk to Pip. Joe approved the build on 2026-12-25. Read at each
product's `dev` that day:

| Product | Today | Where |
|---|---|---|
| Briefed (bfd-backend d288cd2) | Every `/api` route names the actions its tools do, or why none does. Each body field of a write is matched to a tool's field too | `server/internal/routes/webparity_test.go` (PR 271), `toolparity_test.go` |
| Skill Forge Cloud (8b41996) | No in-app agent. Every console route has an MCP tool or a reason, and every tool a route or a reason | `api/internal/httpapi/mcp_test.go`, `TestMCPParity` |
| Tutored (ttd-backend 3fdf139) | `Check` only; no route is compared | `internal/routes/toolparity_test.go` |
| Defect Drainer (12dad06), Deploybot (90eb252) | A console and MCP, no in-app agent and no such test | |
| Tutored Ops (bd820cd) | No in-app agent and no MCP; it does not fit | |
| Marketing OS (f7fb1c4) | No code yet | |

What moved: the third side, with a reason for each side an action lacks, and Skill Forge's case of a
product with no agent. What stays in each product: its rows, how it lists its routes and tools, and what
a reason must cite (Briefed wants a Defect Drainer item, a doc or Joe). Briefed's comparison of body
fields stays there too: it reads the fields from Briefed's own schemas, and no second product has it.

### `server/feedback`: reports to Defect Drainer (DD pl45, part of w69n)

Joe approved building the shared feedback channel on 2026-12-22 and chose that a report shows a role
only. Read at Tutored `ttd-backend` `dev` 7b6a300, Briefed `bfd-backend` `dev` 3655aa3 and the other
products' `dev`, 2026-12-22:

| Product | Today | Where |
|---|---|---|
| Tutored | The chat's `propose_report`, a card, `POST /api/reports` and the push | `internal/routes/reports.go`, `reporttool.go`, `reporttool.json` |
| Briefed | Nothing; its approved plan needs the same after Tutored's trial | DD 1f24 |
| Deploybot, Skill Forge Cloud, Defect Drainer | No report route and no intake client | |
| Tutored Ops | A local tool with no sign-in; stays out | |

What moved from Tutored: the fields, limits and error codes, the order of the checks, the push and
what counts as filed, the limit under a lock per user, storing one row per item, and the draft cutter.
`TestSendsWhatTutoredSends` holds Tutored's two recorded bodies, so Defect Drainer gets the same.

What changed against Tutored: the idempotency key hashes the user id, which it held in clear; the
reporter and the source must be declared; a 401 is `reports_unavailable` and ends the connection
(it was `report_not_sent`); a redirect is not followed; NUL and half surrogates are removed, because
Postgres refuses them after the report was filed; the send finishes when the person has gone, so a
closed connection cannot file reports that no limit counts; a stored report sent again is answered
from the table (Tutored needs a report id column), so it is not refused at the limit; the route
loses its query and fragment; the product has a daily cap (200 by default); and
a report can come from an AI app (`send_report`, client `mcp`).

Pictures (DD aixe; Joe, 2026-12-22): no product sends one with a report yet. Tutored's approved plan
(DD 491h) needs up to 4, and Briefed's report plan will use the same parts, so they are built here
once: `SendWithPictures`, and the pictures of the web `ReportCard`. They use Defect Drainer's existing
form route, `POST /api/intake`; a report without pictures goes to `/api/intake/json` as before. Metadata is
removed here because no product removes it today (Tutored's Library stores the file as it came) and a
photo's place would break the rule that Defect Drainer learns a role and never a person. Video waits.

The code per report (DD adoz; Joe, 2026-12-22: "Yes, made by Defect Drainer"): Defect Drainer makes a random
code for each report and returns it as `report_ref`; the kit hands it to the product's Store and still sends
only the role. Tutored's approved design (DD t0of) needs it for its "Who sent this?" lookup; Briefed's report plan
will use the same part.

Adding, deleting, the check, "Me too" and the approved lines (DD adoz) are new: no product has them. The requests are Defect
Drainer's (spec approved by Joe 2026-12-22, DD 7ybi); Tutored (DD t0of) is the first user. The kit names a
report by its idempotency key, never by its item, because several reports can share one. The further Store
methods are an interface of their own, so a product that only files reports changes nothing.

What stays in each product: its table and Store, the routes and who may call them, the limits'
numbers, the redaction, the extra context, the tools' descriptions, the prompt and all text.

### `server/handle`: unique names for accounts and organizations (DD fuw8)

Joe decided on 2026-12-22 that accounts, organizations and unique names live in the kit, and approved
the plan the same day: Skill Forge Cloud adopts first, Defect Drainer and Deploybot later, each on
Joe's word. This is the first of three steps; `server/org` (below) is the second and moving a project
the third. Read at each `dev`, 2026-12-22:

| Product | Today | Where |
|---|---|---|
| Skill Forge Cloud | Unique names with reserved names, GitHub proof, old names kept, one rename in 30 days | `api/internal/httpapi/orgs.go`, migration 0021 (PR 123) |
| Defect Drainer | A unique organization slug; nothing reserved, old slugs not kept | `orgs.slug` |
| Deploybot | A unique organization slug made from the user id; nothing reserved, old slugs not kept | |
| Briefed, Tutored, Tutored Ops | No organizations | |

What moved from Skill Forge Cloud, with the rules unchanged: the form of a name, the reserved names
and look-alikes, the order of the checks, the refusal codes, the 30 days and the 10 names an hour. Its
`Reserved` and `Clean` were compared with the product's own rules on 200,000 made-up names, and the
product's existing store passes `handletest.Run`. What differs: the kit decides reserved names in
Go, so a product's Store knows only who holds a name.

What stays in each product: its table and Store, the routes and rate-limit answers, the reader of
GitHub's API, its own reserved words, and the page. Names are unique within one product, not across
them (Joe, 2026-12-22). Open until Defect Drainer or Deploybot adopts: neither has GitHub sign-in, so
nobody there can prove a GitHub name.

### Verified organizations (`server/handle`'s `Verifier`, `/verified-badge`, DD ksap)

Joe approved the plan on 2026-12-24: names are first come, first served, an organization that proves a
name is its own gets a badge, takes the name from an unverified holder, and keeps it. Read at each `dev`
that day:

| Product | Names today | Where |
|---|---|---|
| Skill Forge Cloud | On `server/handle`; asks GitHub, and drops that with its own adoption of this | `api/internal/httpapi/org_store.go` (8aa52bb) |
| Deploybot | On `server/handle` since its v0.2.61, without asking GitHub | `api/internal/api/org_handle.go`, `api/internal/db/org_handles.go` (3ff79c0) |
| Defect Drainer | Its own unique slug, which cannot be changed; not on `server/handle` yet | `orgs.slug` (54640ce) |
| Briefed, Tutored, Tutored Ops | No organizations | |

No product had any of this, so nothing moved: it is new in the kit by the approved plan, because the rules
and the badge must be the same in all three. The plan expected a breaking change to `Store`. It became a
separate `VerifyStore` instead, since two products are on `Store` now and neither has to change before it
adopts.

What stays in each product: reading the proof from GitHub and checking it again each day, the operator's
page, the notice (email, banner, bell), the job that finishes takeovers, and what an old name means in its
addresses. The lock holds within one product. A domain as proof, and one product verifying for the others,
would each be one more `Kind`.

### `server/org`: accounts, organizations and members (DD fuw8)

The second step of the same plan. Read at each `dev`, 2026-12-22:

| Product | At sign-up | Creating | Roles |
|---|---|---|---|
| Skill Forge Cloud | An organization named after the login | 20 owned at most | Several owners; owners change roles, admins remove members; the last owner stays |
| Defect Drainer | None | Yes | One owner, changed by transfer; admins change roles |
| Deploybot | A personal organization, `<name>'s org` | Yes | One owner, admins and members |
| Briefed, Tutored, Tutored Ops | No organizations | | |

What moved from Skill Forge Cloud: the organization at sign-up, the limit of 20 and who may change or
remove whom. New, from the approved plan: the account is marked `personal` and keeps its one owner.
Also new is the lock: `orgtest.Run` has two owners demote each other at the same moment, and one must
be refused.

What stays in each product: its tables and Store, invitations and the members page, roles of its own
below a member (a person in one project only), deleting an organization, audit rows and all text.
Open until Defect Drainer adopts: there an admin changes roles, here only an owner does.

### `server/org`: moving a project (DD icb9)

The third step. Only Defect Drainer moves projects today (`internal/store/project_move.go`,
`internal/api/project_move.go`, `dev`, 2026-12-22); Skill Forge Cloud needs it next, so Joe approved it
for the kit with one product's code to lift and one waiting.

What moved from Defect Drainer: the order of the steps, the check that the project is still where the
person saw it, the lock against a project of the same name made at the same moment, the refusal codes
(`project_move_blocked`, `project_same_org`, `project_changed`), the tool name `move_project`,
warnings that do not stop the move, and an audit entry in both organizations. New: a preview, so that
the person sees who will not follow before confirming; one lock order for both organizations, so that
two moves in opposite directions cannot deadlock; and the roles read under that lock.

What stays in each product: which of its things block (Defect Drainer: a live intake token, a running
job, an active claim, a pull request being made), every table it rewrites, its warnings, routes, rate
limits and text. Open until Defect Drainer adopts: its answer has one field for each blocker, the
kit's has them under `blockers`.

### `server/operator`: who the product's operators are (DD njvq, step 1 of sx0m)

Four products already keep someone apart from every organization role, each in its own way. Read at each
`dev`, 2026-12-23:

| Product | Who | Kept in | Named by |
|---|---|---|---|
| Defect Drainer (cdbb8df) | Platform admin | `users.is_platform_admin`, `internal/auth/store.go` `UpsertUser` | `DEFECT_DRAINER_BOOTSTRAP_ADMIN_EMAIL`, one email, at a sign-in while there is no platform admin |
| Skill Forge Cloud (4ed3020) | Operator, a stand-in for this item | Nothing stored; `httpapi/catalog.go` `Server.operator` | `SKFCLOUD_OPERATOR_LOGINS`, GitHub logins |
| Tutored (`ttd-backend` 1878ddc) | Owner | `users.is_owner`, migration `20261223090000` | SQL by hand; no route grants it |
| Briefed (`bfd-backend` 59468f0) | Owner of the Defect Drainer connection | Nothing stored; `internal/config` | `DEFECT_DRAINER_OWNERS`, Briefed's own user ids |

Deploybot and Tutored Ops have none.

The base is Defect Drainer's: a flag on the person, set by one atomic statement at sign-in from a
setting. Two changes. The setting names provider and id, because an email address or a GitHub login can
pass to someone else. And "while there is no platform admin" became a third value of the column, unset,
because several people can be named and one whose flag was taken away must not get it back at the next
sign-in.

What stays in each product: the column and its name, the pages and what an operator may do there, and
giving or taking the flag later, for which no product has a page yet.

### `server/owner`: the one account that owns the product (DD axxt, step 1)

Joe, 2026-12-25: every product gets a page that lists its accounts, "only showed to the owner", and "owner just
one, the product owner", specified in the database. Read at each `dev`, 2026-12-25:

| Product | A list of all accounts | Who may see it, and how that is set |
|---|---|---|
| Skill Forge Cloud (500c1d3) | `/people`, with actions | Operators (`server/operator`); there can be several |
| Tutored (`ttd-backend` 3a62640) | `/settings/users`, view only | `users.is_owner`, set in SQL; nothing stops two |
| Defect Drainer (ce340f7) | none | `users.is_platform_admin`, the first person to sign in; not used for a list |
| Deploybot (57ce1a8) | none | nobody: only organization roles |
| Briefed (2259637) | none | a setting with user ids, for the Defect Drainer connection only |
| Tutored Ops (538c2b0) | none | no accounts table, so nothing to list |
| Marketing OS (f7fb1c4) | none | no code yet |

The base is Tutored's: the column, the query and the 404 (`internal/routes/ddconnect.go` `isOwner`,
`ownerOnly`). New are the index that makes the database refuse a second owner, the suite that proves it, and
the refusal to block or delete the owner's account. The limit of 1,000 accounts and the log line with only a
count are from Tutored's `internal/routes/ownerusers.go`.

It is not a flag of `server/operator`, because that one is given by a setting at sign-in and to several
people. A setting cannot promise there is one, and one that names a login or an email follows the name, not
the account.

What stays in each product: the column, its migration and the statement that sets it, the list route with
its SQL and its answer, and the page's own columns and actions. The page itself is step 2, in `web/`.

### `web/`: the Users page's list (`/users`, DD axxt, step 2)

Two products had built the page, read at each `dev` on 2026-12-25:

| | Skill Forge Cloud `/people` (500c1d3) | Tutored `/settings/users` (`ttd-webapp` 84e323c) |
|---|---|---|
| Table | the plain one, the newest 200 | `DataTable`, the newest 1,000 |
| Search | on the server, by the start of a GitHub login | in the browser, name and email |
| Fixed | login, joined | name, email, joined, last used |
| Marks | operator, blocked, deleted on a date | you, email not confirmed, being deleted |
| Its own | organizations, limits, the reason of a block | plan |
| Actions | block, unblock, delete, limits | none |

- Lifted from Tutored: `DataTable` with `FilterBar`, search and sorting in the browser, newest first, 50 a page,
  Load more on a phone, the line that says only the newest are here.
- From Skill Forge Cloud: the row's menu, `blocked`, the date of a deletion, and the line under a name (`note`).
- New: the `owner` badge, and sorting dates by the moment and not by their text.
- The words are kit text, not label props: both products already translate the kit's text that way.
- Not taken: Skill Forge Cloud's sign-up card and invitations, its dialog for the actions, and how a page waits
  for its data or says that it failed. Those stay in each product, as do the route and the tab or Settings row.

### `web/`: what changed between two texts (`/text-diff`, DD hjkd, part 1 of svqn)

A line diff had been written four times, read at each `dev` on 2026-12-25 (Marketing OS at its open pull request 20):

| Product | Today | Fate |
|---|---|---|
| Deploybot (`bot-control-plane` 2259637) | `console/src/lib/host-files.ts`: lines, folds, a cap; `FileDiff.svelte` scrolls sideways | the shape of the lines and folds is lifted; the kit view replaces it |
| Briefed (`bfd-backend` 29520dd) | `web/src/lib/text-diff.ts`: lines, then words; `DiffText.svelte` shows one run of text | its line search and word marks are lifted; the kit view replaces it where a whole text is compared |
| SKF Cloud | a line diff in Go for official skills; none on the organization skill review page, which asked for this | that page adopts it; the Go one stays |
| Marketing OS (ab15109) | its own view for a deliverable's versions | the kit view replaces it |

Defect Drainer and Tutored Ops have none. Tutored compares a learner's answer word by word and letter by
letter, which is teaching code and stays.

- Briefed's line search (Myers) and not Deploybot's table: two edits far apart in a file of 5,000 lines went over
  Deploybot's cap, and everything between them showed as changed.
- Briefed's word marks are an option, shown inside whole lines and not as one run of text.
- New: folds that open, lines that wrap, a note when only the line endings differ (Briefed left that out without a
  word), and 2,000 rows at a time.
- Left out: a Go diff for MCP tools, until a product's tool needs one.

### `server/account`: limits against robots (DD aagz, part A)

Read at each `dev` on 2026-12-26. Four products run `account`, and all four leave `Config.Limits` unset,
so they take the kit's defaults:

| Product | Answers sign-up | Limits of its own | Counts in |
|---|---|---|---|
| Deploybot (cc75f71) | the same for every address, after `Register` | 300 account mails an hour, all together | memory, one process |
| Defect Drainer (9e9c96a) | the same for every address, before `RegisterWithoutPassword` | 10 sign-ups an hour per IP | its database |
| Briefed (bb23e26) | says when an address is taken | none | its database |
| Tutored (bb9f799) | says when an address is taken | none | its database |

Skill Forge Cloud (0cdea56) signs in with GitHub only, Tutored Ops (1b7c1a4) with Google only, and
`marketing-os-kit` (f7fb1c4) has no sign-in yet, so none of them runs `account`.

No product counts a day, and only Deploybot has a total. All four send through Resend, whose free plan takes
100 mails in a UTC day and 3,000 in a month, for everything the product sends.

The kit now limits every mail `account` causes and those of `limits.Mailer`, and gives a product `mail.Limit`
for its own: Deploybot's host problems (20 a day per person and 60 an hour of its own), Skill Forge Cloud's
operator alerts and Tutored's deletion mails, the last two with no limit today. The daily numbers are the kit's
own; only the minute and hour windows come from Tutored.

### `server/mail`: one look for a product's mails (DD 58yu)

Briefed was read at its default branch and Deploybot at `dev`, on 2026-12-27; the others were not read for this:

| Product | Its mails today | Fate |
|---|---|---|
| Briefed (0b8daaf, `server/internal/signin/mail_layout.go`) | a layout of its own: logo and name, a 560 px card, title, text, button, the link again, a last line, a footer; light only | can move to the kit's: `Text`, `Button` and `Quiet` hold its words |
| Deploybot (717552b, `api/internal/account/mail.go`, `api/internal/api/problem_email_text.go`) | bare paragraphs and a link, in three languages; a list of host problems | adopts first |

- From Briefed: tables, a 560 px column, the hidden first line for the inbox, the button on a coloured cell, and the
  link again as text.
- From the design Joe approved for Deploybot (2026-12-27): the dark colours, the rows with a level, the quiet box, the
  reason and opt-out line, and who the mail was sent to.
- New: the check of the colours' contrast, one line per value, and the layout's own words in Traditional Chinese.

What stays in each product: every word of a mail, its translation, the logo and the colours. `limits.Mailer` still
sends plain text only.

### `server/humancheck`: a person or a robot (DD q203)

One product had this: Deploybot's public demo (`bot-control-plane` 9cc2e21, `demo/turnstile.go`), whose page asks
for Cloudflare Turnstile on every visit. The kit's own sign-up and reset forms, which four products run, are the
second user, by Joe's choice on the design (2026-12-26): "Yes, only when busy", then "Approve, with password reset
too".

- Lifted: the request (key and token only, never the visitor's address), the bounds on the token and the answer,
  the checks of the host name and the action, and that nobody gets in when Cloudflare cannot be asked.
- Changed: several host names; the action comes with each call, so one checker serves every form; five seconds in
  place of ten; no redirect is followed, since it would carry the key; an answer that blames the key or Cloudflare is
  an error, not a failed check.
- New: `account` asks only after a day's number of requests without a check. Deploybot's demo can move to
  `Check(ctx, "demo", token)`.
- The page's half, `web`'s `human-check`, is lifted from the same demo (`demo/web/src/lib/HumanCheck.svelte`): the
  script loaded on demand, the wording for a screen reader and giving up on a wrong key. Changed: it loads again after a
  failure, gives up after 20 s, follows the page's language and theme, and is compact where the wide box would not fit.
  New: the sign-in cards show it when the server asks, and send the form again themselves.

- `ErrSecretKey` (2026-12-27, DD foiu): Deploybot's owner saves the keys in its console (`bot-control-plane` PR 329),
  which matched the end of the error's text to tell a wrong key from an outage.

What stays in each product: the two keys, the Content-Security-Policy and the privacy policy.

### `server/signin/github`: the GitHub handshake (DD sx0m, step 2)

One product has GitHub sign-in: Skill Forge Cloud (`skill-forge-cloud` 4ed3020, `httpapi/console.go`
`authStart`, `authCallback`, `githubUser`). Deploybot uses GitHub only to connect a registry
(`api/internal/api/registry_github.go`) and Defect Drainer only to install its App. It is in the kit all
the same, by Joe's choice on the spec (2026-12-23): sign-in is the kit's job, and the Google handshake is
already there.

Lifted with the same requests, limits and answers: `allow_signup=false`, no scope, ten seconds, 64 KiB of
answer, a code of at most 200 bytes. Changed: the state cookie is signed with the product's key and
carries the PKCE verifier and `Next`, as in `signin/google`, and GitHub asks which account to use
(`prompt=select_account`, DD 698c), also as in `signin/google`. GitHub has taken PKCE (S256 only) for OAuth
apps since [July 2025](https://github.blog/changelog/2025-07-14-pkce-support-for-oauth-and-github-app-authentication/).
A login may hold an underscore, which GitHub's managed users have and Skill Forge Cloud's check refuses.

The address (`Config.Email`, DD xi9a, planned with Joe on 2026-12-25) is not lifted: Skill Forge Cloud asks
for none. Deploybot and Defect Drainer, which add GitHub sign-in next, key accounts and invitations on an
address. Only a verified primary address counts: GitHub answers a placeholder for a managed user whose
address is not verified ([its API description](https://github.com/github/rest-api-description), `/user/emails`),
and a person can [grant less than was asked](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps).

What stays in Skill Forge Cloud: the routes and their limits, the session, the remembered consent page
(`rememberNext`), and who may sign in (step 3, `server/signup`).

### `server/signin/apple`: Sign in with Apple (DD xi9a, the last step)

No product has it. Tutored needs it first, for its iPhone app and later its website. It is in the kit by Joe's
choice on the plan (2026-12-25), beside the Google and GitHub handshakes.

Read in Apple's documentation on 2026-12-25, since no product's code could be lifted:

| Fact | What the package does |
|---|---|
| When the name or address is asked for, Apple [answers with a form post](https://developer.apple.com/documentation/signinwithapplerestapi/request-an-authorization-to-the-sign-in-with-apple-server.) | `Return` keeps the form in a two-minute cookie and redirects to a GET, which carries the `SameSite=Lax` cookies. Tried in Chromium with two sites over https on 2026-12-25 |
| The [client secret](https://developer.apple.com/documentation/accountorganizationaldatasharing/creating-a-client-secret) is an ES256 token, six months at most | A fresh one for each call, good for five minutes |
| A [code](https://developer.apple.com/documentation/signinwithapplerestapi/generate-and-validate-tokens) works once, for five minutes, and its answer holds the ID token | The app sends only the code; the identity comes from Apple directly |
| Apple sends the name once, through the browser, and never vouches for it | `Identity.Name`, bounded, on the first sign-in |
| [`email_verified`](https://developer.apple.com/documentation/signinwithapplejs/authorizationi/id_token) is a boolean or a text, and some school accounts have no address | Both are read; no address is not verified |
| An app that offers account deletion [revokes the sign-in](https://developer.apple.com/documentation/technotes/tn3194-handling-account-deletions-and-revoking-tokens-for-sign-in-with-apple), as the client that got it | `Grant` holds the client and the refresh token; `Revoke` |

Considered and not chosen: a `SameSite=None` state cookie. It would reach Apple's post, but the session cookie
still would not, so a signed-in person could not add Apple. Its documentation does not mention PKCE, so none is
sent. The endpoints are the documented addresses, not a discovery document, which its documentation does not
mention either.

The button is `web/`'s, on `SignInCard` and `SignUpCard`. Apple allows no logo but its own files, which are not
the kit's to pass on under its licence, so the product passes them in.

The order and the logos are the kit's in every product since 2026-12-26 (DD wurm, edjp; Joe's choice): Google, Apple,
GitHub, then email, on both cards and on `SignInMethodsCard`, which had taken its order from the product. Apple's
[rules](https://developer.apple.com/design/human-interface-guidelines/sign-in-with-apple) allow its logo only in a
button, so its Settings row has a plain icon. GitHub's mark is `mark-github-24` of its own icon set, unchanged.

Left out until a product needs it: Apple's
[notifications](https://developer.apple.com/documentation/signinwithapple/processing-changes-for-sign-in-with-apple-accounts)
to the server when a person stops using Apple with the app or turns off mail forwarding.

### `server/signup`: who may make a new account (DD sx0m, step 3)

Skill Forge Cloud (`skill-forge-cloud` 4ed3020) lets in the GitHub logins of
`SKFCLOUD_ALLOWED_GITHUB_LOGINS` (`httpapi/console.go` `allowedLogin`), and a change needs a restart.
Defect Drainer, Deploybot, Briefed and Tutored let anyone in and have no way to stop it. The rule is new
code, asked for by Skill Forge Cloud and approved by Joe with the spec (2026-12-23). It takes no
provider's types, so the other four can use it with Google or email.

It is a decision and a contract, not a store: every product makes its account in a transaction of its own
(Skill Forge Cloud in the database function `skf.console_sign_in`), and the cap holds only when the
count, the answer and the new account share that transaction.

`allowedLogin` is also asked on every session, so taking a login off the list ends that person's access.
A sign-up rule does not do that: blocking a person (step 4) does.

### `server/standing`: blocked and leaving people (DD sx0m, step 4)

Two products each have half of it, and Skill Forge Cloud needs both before it opens sign-up:

| Product | Has | Lacks |
|---|---|---|
| Deploybot (`bot-control-plane` 67dac52) | `users.disabled_at`, checked at sign-in, on sessions and on agent connections (`api/internal/db/users.go`, `accounts.go`, `oauth.go`) | Anything that sets it; tokens of the person's organizations |
| Tutored (`ttd-backend` 1878ddc) | Deletion with 14 days to undo and an erase job (`internal/accounts/deletion.go`, `internal/routes/accountdeletion.go`) | Organizations, blocking |

Lifted from Tutored as they are: asking again keeps the first date, everything is signed out in the same
transaction, a sign-in during the wait leads only to the page with the undo, the undo ends at the date and
not when the job runs, at most 50 accounts a run within a time budget, files before rows, a failed account
waits for a later run. New: accounts that failed go behind the others and one account has a time limit, so
none can hold up the rest; organizations, tokens, blocking, the block that outlives an account, and an
operator who starts a deletion.

The kit fixes the order of the steps, as `org.Mover` does, and the product writes the SQL. A Tutored
account that is due is skipped while another run holds it; here the second run waits for the lock and
finds nobody, which gives the same result without a second kind of lock in the contract.

The web half is `/account-deletion` (step 5): `AccountDeletionWait` and `DeleteAccount` are lifted from
Tutored (`ttd-webapp` 7b406f5, `AccountDeletionWait.svelte` and `routes/settings/delete-account`), with
the organizations added. The GitHub button and the sign-up notices are in the `sign-in` entry. The
operator's People page stayed in Skill Forge Cloud until a second product needed one: `/users`, below.

What stays in each product: tables, routes, pages, mail, the schedule and the length of the wait (7 days
in Skill Forge Cloud, 14 in Tutored).

### `server/live`, `/live` and `/live-supabase`: open pages that follow their data (DD o366)

Joe asked on 2026-12-22 for an open page, Briefed's chat first, to be updated by server push, built in
the kit and adopted by the products, and chose Supabase Realtime for the products on Vercel the same
day after seeing the costs. Where an open page went stale, read at each `dev`, 2026-12-22:

| Product | Hosting | Today |
|---|---|---|
| Briefed | Vercel functions | Asks `/api/chat/thread/status` every 15 s, or 3 s while a reply runs (`web/src/lib/chat-session.svelte.ts`) |
| Tutored | Vercel functions | No timer; a chat is read again when the tab is shown (`ChatCanvas.svelte`) |
| Defect Drainer | One long-running process | One `poll()` helper (`console/src/lib/poll.ts`), 3 s to 60 s by page |
| Deploybot | Long-running process | A timer per page, 3 s to 30 s |
| Skill Forge Cloud | Long-running process | Pages load once |
| Tutored Ops | Local | Timers of 2.5 s to 4 s on job pages |

This is new code, not a lift: no product had push for people. From Defect Drainer's `poll()` it keeps
two rules, that a hidden tab does nothing and that an older read never lands after a newer one. The
kit holds the transports, the reconnecting, the folding and the timers. Each product keeps which
writes publish, its topics, who may listen, the read that follows and all words. Showing another
client's reply word by word is not in it: that would put text on the channel, so it needs private
channels and a design of its own.

### `web/`: Refresh button (`/refresh-button`, DD b0ti)

Asked for by Skill Forge Cloud on 2026-12-24: a skills list changed over MCP did not show on the open project
page. Three products already have a button that reads the page again, read at each `dev` that day:

| Product | Today | Where |
|---|---|---|
| Deploybot (3ff79c0) | `RefreshButton`: `invalidateAll`, one at a time, "Refreshing…" with a turning icon; `disabled` while it runs, and nothing says how it ended | `console/src/lib/components/RefreshButton.svelte`, `page-refresh.ts`; project, host and org pages |
| Defect Drainer (4a76f05) | A plain Refresh button on Analytics and Jobs, an icon on Defects; no sign that it runs or ended | `console/src/routes/(app)/analytics`, `jobs`, `+page.svelte` |
| Tutored Ops (61460d3) | An icon button on an image that turns while it runs | `src/lib/components/ImageItemChrome.svelte` |
| Skill Forge Cloud (8aa52bb), Briefed (76ec8c4), Tutored (7b406f5) | None for a page's data | |

- Lifted from Deploybot: the look, the words and one read at a time. Changed: `aria-disabled` in place of
  `disabled`, which drops the keyboard's focus; it says how the read ended; no turning with reduced motion.
- The read is a prop (`onrefresh`), since products read a page in different ways, so the entry needs no `$app`.
- No icon-only form: a header has room for the word, and an icon has no place to say how the read ended. Defect
  Drainer's icon on Defects and Tutored Ops' on an image stay local.

### `web/`: the contact email in the footer (`/app-footer`, DD mxg9)

Joe, 2026-12-25: "ensure all landing page sites having their email contact in the footer, and the app pages do as
well". Read that day, sites at `main` (Briefed's and Skill Forge's also at `dev`) and apps at `dev`:

| Product | Site's footer | App | App's frame |
|---|---|---|---|
| Deploybot (site 21b3f17, app e87a7d5) | has it | Privacy and Terms, no email | `AppShell` with `footer` |
| Defect Drainer (78ec36f, ce340f7) | has it | no footer | `AppShell` |
| Skill Forge Cloud (a742f46, feb4c83) | **no email** | no footer | `AppShell` |
| Briefed (a75c6d9, 2259637) | **no email**; Privacy and Terms name one | none | `/sidebar`; sign-in stands alone |
| Tutored (81432a8, 84e323c) | has it | public pages only | `/sidebar`; sign-in stands alone |
| Tutored Ops (36863f8) | no site | no footer | `AppShell`; only the operator uses it, so it needs none |
| Marketing OS (`claude/k05-shell-91lu`) | no site | language and theme only, signed out | `/sidebar`, `AppShell` for sign-in; no address yet |

- Lifted from Deploybot's footer: a wrapping line of underlined links in the muted colour, 44 px tall on a phone.
  New: the address, last. Deploybot's own copy goes when it adopts the entry.
- `AppShell` did not get an `email` prop: its `footer` already has the place, and the two sidebar apps have no
  `AppShell`.
- The sites keep their own footers. They share no template, and two of them do not use the kit.

### `server/storage`: files in Supabase Storage (DD d95l)

Three products wrote the same client for Supabase Storage's REST API, and Skill Forge Cloud needs a
fourth (its issue 164, samples on a skill's page). Read at each `dev`, 2026-12-23:

| | Tutored (`ttd-backend` 8c68d95) | Briefed (`bfd-backend` ba97fe9) | Tutored Ops (`ttd-ops-backend` bd820cd) |
|---|---|---|---|
| File | `internal/storage/supabase.go`, `list.go` | `server/internal/filestore/filestore.go` | `internal/app/publish_bucket.go` |
| Credential | Role token with the publishable key, or the service key | Role token with the publishable key; any other role refused | Role token with the publishable key |
| Upload | Overwrites, from memory | Overwrites, from memory | Overwrites, from memory, `no-cache` |
| Read | Yes | Yes | No |
| List | Folders | No | Files |
| Delete | 100 keys a request | One key, failure ignored | 100 keys a request |
| Signed download links | Yes | No | No |
| Signed upload links and claims | Yes | No | No |

The base is Tutored's. From Briefed it takes the refusal of a token for another role. New, for Skill Forge
Cloud: the upload is streamed, and refuses a taken key unless asked to overwrite.

Checked against Supabase's own server (`storage-api` v1.112.43, run locally on 2026-12-23), it answers a
read with an **expired or wrong token** as `404 NoSuchBucket`. Tutored's client reads every inner 404 as a
missing object and Briefed's reads every 400 as one, so there a dead token looks like missing files. The
kit's `ErrNotFound` is `NoSuchKey` alone.

What stays in each product: which keys exist and who may see them, the local-disk store for development,
two buckets behind one key space (Tutored), size and type checks, and upload claims. Whether signed upload
links belong here is open for Joe; only Tutored has them. With them stay the calls only that flow and the
speech cache use: an object's size and type, and whether it exists. Defect Drainer reaches its bucket
through the S3 API (`internal/objstore/s3.go`), so this is not for it.

### `server/pgdb`: one pool with small-host limits (DD 8195)

Joe, 2026-12-25: build the pool approach that helped SKF Cloud in the kit first, then every product adopts
it. SKF Cloud, Deploybot and Defect Drainer share one 768 MB host, and idle connections there kept the
memory of their last heavy read. Read on each `dev`, 2026-12-25:

| Product | Library | Most connections | Idle close | Replaced after | Where |
|---|---|---|---|---|---|
| Skill Forge Cloud (`skill-forge-cloud` 8b41996) | pgxpool | 3 live, 8 in code | 30 s | 5 min | the URL, `api/internal/store/store.go` |
| Deploybot (`bot-control-plane` ebb134c) | pgxpool | 4, or the CPU count | 30 min | 1 h | pgx's defaults, `api/internal/db/db.go` |
| Defect Drainer (`defect-drainer-control-plane` 39ad97d) | `database/sql` over pgx | no cap | never, 2 kept | never | `internal/db/configured.go` |
| Briefed (`bfd-backend` 1b2f643) | pgxpool, pooler | 1 on Vercel, else 5 | 1 s, else 10 s | 1 h | `server/internal/db/db.go` |
| Tutored (`ttd-backend` 3fdf139) | pgxpool, pooler | 1 on Vercel, else 10 | 1 s, else 10 s | 1 h | `internal/db/db.go` |
| Tutored Ops (`ttd-ops-backend` bd820cd) | pgxpool | 4, or the CPU count | 30 min | 1 h | pgx's defaults, `internal/app/db.go` |
| Marketing OS (`marketing-os-kit`) | none | | | | no database |

What moved: Briefed's and Tutored's serverless numbers, the same code twice, are `PoolOptions.Serverless`,
and SKF Cloud's live numbers, with one more connection, are the defaults. `SQLLimits` exists because Defect
Drainer, the one product with no cap, is not on pgxpool. What stays in each product: opening the pool,
schema, time zone and TLS, and per-transaction settings. The kit warns about a product's own role limit
only: a process cannot see another product's pool, so the host's total is held by the roles' limits and the
budget table in the README. Free memory is the host's to measure.

### `server/agentchat`: tools for talking to a product's agent (DD uzz2)

Joe approved the narrower design on 2026-12-25: the kit holds the contract and a check, and each product
keeps its tools. Read at Briefed `bfd-backend` `dev` d288cd2 and Tutored `ttd-backend` `dev` 3fdf139,
2026-12-25. Tutored has no such tools yet, so its column is its approved plan (DD cxi8) and its chat code:

| Part | Briefed | Tutored | Same? |
|---|---|---|---|
| Tool names, arguments, core answer fields | `internal/mcpserver/tools-list.json` | the same, by plan | yes |
| Wait of about 100 seconds, then `finished: false` | `internal/routes/mcptools_agentchat.go` | the same, by plan | yes |
| Chat storage | a row per message; the turn stores itself | one JSON list per chat, saved by the app | no |
| Running a turn | calls its own chat route in the process, reads the reply back from the database | writes to the response, stores nothing | no |
| Permission | scopes `agent:chat` and `chats:manage` | a switch in Settings (`pip_off`) | no |
| What waits | cards in the chat (`proposals`) | changes held by `server/approval` (`changes`) | no |
| Longest message | 32,000 characters | 8,000 | no |
| Answer schema | `outputSchema` and `structuredContent` | text only today; the check asks for both on these tools | no |

What moved: the contract, with Briefed's live shape as it is and its own fields optional, so Briefed's
recorded tool list passes unchanged (`testdata/briefed.json` has the schemas). Two things are new:
`changes`, named as both products' `approval_required` answers name a held change, and the code
`chat_busy`, which Briefed can add later. A shared function that runs the tools was left out: with a
store, a runner, a permission and a list of waiting changes behind callbacks it would hold almost no
logic. A third product with an in-app agent is the time to look again; Deploybot, Defect Drainer,
Skill Forge Cloud, Tutored Ops and marketing-os-kit have none (2026-12-25).

`uistream.NewRecorder` and `Text` are for a turn with no browser. `Text` comes from Tutored's
`streamedText` (`internal/routes/pipchats.go`), but puts a blank line between two text parts where that
puts a line end, because the reply is Markdown.

### `server/limits`: how much an account may keep (DD ygat)

Joe approved the plan on 2026-12-25. Read the same day at Skill Forge Cloud (`skill-forge-cloud` `dev`
90bc1a7), Briefed (`bfd-backend` `dev` 2259637) and Tutored (`ttd-backend` `dev` 3a62640):

| Part | Skill Forge Cloud | Briefed | Tutored |
|---|---|---|---|
| Limits | ten, `api/internal/httpapi/account_limits.go` | Library 50 MB, chat attachments, `internal/routes/library.go`, `uploads.go` | 100 practice drafts, `internal/routes/mcppractice.go`, `studydrill.go` |
| Who has more | operators, and a factor per person | nobody | nobody |
| Check | lock, count, compare | lock, count, compare (three copies) | count and compare in eight places, one of them under a lock |
| Refusal | 409 `limit_reached`, 429 `rate_limited` for a day | 413 `storage_quota_exceeded` | 409 `draft_limit` |
| Summary | `used` and `max` for each | none | none |

What moved: Skill Forge Cloud's list, allowance (`accountLimit`), check (`personRoom`, `usageRoom`), refusal
words and answer (`actLimits`). New: the percent and the levels, `Unlimited` in place of its switch, and a
refusal to a token that no longer says how much the owner has used. What stays in each product: its numbers,
its counting and lock, its routes, and in Skill Forge Cloud the check when an organization changes owner or a
project moves (`arrivalRoom`), until a second product has organizations with limits.

Defect Drainer has one limit, three organizations a person (`org_limit`), and Deploybot, Tutored Ops and
marketing-os-kit have none, so they take nothing now.

`Server`, `Warning` and the `get_limits` definition followed (DD gj39). `Database` is Skill Forge Cloud's
`databaseGuard` (`capacity.go`), with one difference: a size that was never read is left out, where it read
as 0. `SignUps` is new, over `signup.Rule`; Skill Forge Cloud and any product with an open sign-up have the
cap. The tool's name is Skill Forge Cloud's. Briefed and Tutored keep `get_usage` for the AI allowance beside it.

`Mailer` is the third part (DD gj39), after Skill Forge Cloud's mail about its database and its sign-up cap
(`alerts.go`, its item mu3q). New: mails to a person about their own limits, one rule for both
kinds, and a stored record, so that a restart or a second instance sends nothing twice (Skill Forge Cloud keeps
it in memory). What stays in each product: the table, the timer, the
address and, where it wants other words, the text.

`/limits-card` in `web/` is the fourth part (DD gj39). From Skill Forge Cloud (`console/src/routes/organization/+page.svelte`,
`lib/limits.ts`): the card, one row for each limit with its use and its maximum, sizes for `_bytes`, and an
unknown limit that still shows. From the meters of Briefed (`UsageMeter.svelte`, `usageTone` in `lib/usage.ts`)
and Tutored (`ttd-webapp` `main` 56f9fea, the same two files): the bar, amber from 80 % and red at 100 %,
which each wrote for itself. The card goes by the server's level. The rows are `BarList`'s. The meters in the
side menus stay in the products: they show a plan's AI allowance, with its credits and resets.

### `server/guardrail`: an agent chat under rules (DD biaj)

Joe approved the plan on 2026-12-27: the kit enforces, each product supplies its rules, and the separate topic check
runs for visitors only. Survey of the same day, on the `dev` branches of all seven products:

| Part | Tutored (`ttd-backend` bb9f799, `internal/guardrail`) | Briefed (`bfd-backend` 59ffb01, `internal/routes/ai.go`) | Deploybot (specs only) |
|---|---|---|---|
| Secrets taken out | message and tool results, by pattern | no | tool results and stored chats |
| Tool results cut and marked as data | yes, 8,000 and 6,000 characters | not marked | asked for |
| Topic | a phrase list, on every message | the prompt | a check, for visitors |
| Limits and spend | allowance through `usage` | allowance through `usage` | messages and money, for each person and each day |

Defect Drainer, Skill Forge Cloud, Tutored Ops and marketing-os-kit have no agent chat, so they take nothing now.

What moved: Tutored's patterns for secrets, its cap on a result with a note of what is missing, and its idea of marking
untrusted text. Changed: the mark carries a random id, where Tutored's fixed `<<<` and `>>>` can be written by the text inside; the
redaction reads JSON value by value, so numbers and key order stay; and more shapes are known. New, for Deploybot's two chats: the
topic check, one reply at a time, the cap on replies at once, and the spend caps with the running calls counted.

Not moved: Tutored's `ScanUserMessage`, a list of phrases that block a message. It refuses honest questions and is
easy to get around; a product that wants one gives its own patterns in `Rules.Blocked`. Its redaction of any run of 12 or more digits stays
there too (`Rules.Secrets` can hold it). What stays in each product: the topics and the numbers, the prompt, the tools
and who may call them, the stored conversation, and the model calls.

The topic check reads every history message that the model gets. In a first draft it read only the last few, cut short,
and a page could carry a request past it in a made-up history (security review of PR 295).

No real model has been behind it yet: the delay of the topic check is not measured.

## Tutored Ops, the sixth product

Tutored Ops is Tutored's operator tool for authoring course packs: pack lists and previews, an
image catalog with inspect jobs, PDF textbook ingest, audio clips and a jobs grid. Joe made it the
kit's sixth product on 2026-12-13, with a full rewrite: the backend from Fastify on Node to Go on
the kit's `server/` package, and the console from React and MUI to Svelte on the kit's `web/`
package. Both repositories are read-only from here, like the other five.

| Repository | Read at | Before (`dev` until 2026-12-13) | Now |
|---|---|---|---|
| `binartist/ttd-ops-backend` (private) | `dev` 8933391, 2026-12-15 | Fastify 5, TypeScript, Postgres plus a SQLite image index | Go module `server/` only (`go 1.25.0`, kit `server/v0.14.0`, `pgx`); Node is gone from the repository |
| `binartist/ttd-ops-console` (private) | `dev` d127058, 2026-12-15 | React 19, Vite, MUI 6 | SvelteKit static SPA on kit `web/v0.17.1`, served by the Go server |

The rewrite's plan is in the product: `ttd-ops-backend` `docs/go-rewrite/00-plan.md`. Its rules
match the other ports: contract tests first (`contract/`, recorded against Node), answers kept
exactly as Node gave them until one later contract change, shell code only from the kit by tag,
and a missing kit piece filed in the Product Kit DD project. The console still needs a pnpm
workspace outside it (`@tutored-ops/pack-schema` as `workspace:*`) to install; both repositories
now have CI (`.github/workflows/ci.yml`, on every pull request and on pushes to `dev` and `main`),
which builds that workspace from a pinned `ttd-pack-schema` commit (`ci/README.md`).

Tutored Ops is now hosted: the image runs on a Deploybot host at its own domain, with Cloudflare
Access in front and the server's own Google sign-in behind it (`ttd-ops-backend`
`docs/operations.md`, `docs/signin.md`, approved by Joe on 2026-12-14). Sign-in is for an
allow-list of operator addresses (`TTD_OPS_ALLOWED_EMAILS`), with no accounts table, roles, MCP or
password. Without the sign-in settings it starts only on a loopback address, which local
development and the contract suite use.

### Backend (`ttd-ops-backend`)

| Area | Tutored Ops | Kit part | Verdict |
|---|---|---|---|
| Access log, safety headers, JSON writer | `server/internal/app/app.go`, `health.go`, `proxy.go` | `server/httpx` (`AccessLog`, `Headers`, `WriteJSON`) | **Adopted** |
| Serving the built console | `server/internal/app/console.go` (`TTD_OPS_CONSOLE_DIR`) | `server/console` | **Adopted**; same origin, so the console needs no CORS |
| Refusal answers | `{"error": ...}` with Node's codes and some sentences (`pack required`); Fastify's own 404 and 400 bodies (`server/internal/app/answer.go`) | `httpx.WriteError` | **Divergent until after the port**, as for Tutored and Briefed (`docs/api-answers.md`); the plan moves to snake_case codes in one change with the console |
| CORS for the Vite dev server | `server/internal/app/cors.go` | none | Local; only the dev setup needs it |
| Google sign-in and sessions | `server/internal/app/auth.go`, `auth_store.go`: one gate in front of every route, session cookie `__Host-ttd_ops_session`, the allow-list checked on every request | `signin`, `signin/google`, `session`, `account`, `writecheck` | **Adopted**; the gate, allow-list and session store stay local |
| Roles, MCP, per-IP limits | none (one operator, behind Cloudflare Access) | `role`, `mcpkit`, `clientip`, `ratelimit` | **Not used** |
| Model calls | inspect through the Claude Code CLI (`inspect_claude.go`; its own cost from the CLI's `total_cost_usd`); prompt generation and PDF extract through an OpenAI-compatible API (`LLM_BASE_URL`) | `server/llm`, `usage/price` | **Divergent**: a CLI run and an OpenAI-compatible API, not the kit's Claude adapter; stays local |
| Background jobs | Postgres `jobs` (`queued`, `running`, `waiting_external`, `done`, `failed`, `cancelled`), batches, recovery at start (`inspect_recover.go`) | none | Same status words as DD's jobs, but job running is product logic: **stays local** |
| Database and migrations | `DB_*` env as in Briefed; SQL files in `migrations/`, run at start when Go runs alone | none | **Divergent**, left in each product as for the others |
| Image encoding (WebP) | `nativewebp`, `golang.org/x/image` | none | Product-only |
| Release notes | none | `release` | Not used: no What's new page or MCP |

### Console (`ttd-ops-console`)

The React console's shared pieces were copies of DD's old React console. The Svelte port takes
the kit's for each, the same way DD's Svelte console did: `app-shell`, `page-header`, `state`,
`notice`, `confirm`, `dialog`, `data-table`, `table`, `filter-bar`, `native-select`, `select`,
`sheet` with `sheet-resize`, `collapsible`, `sonner`, `theme` (with `theme-init.js` in
`static/`), `badge`, `row-action`, `pager`, `breadcrumb`, `account-menu` and the primitives (32 kit
entries at d127058, listed under "Kit versions in use"). Its own `test/kitGuard.test.ts` refuses
local copies. The former `ListPager.svelte` and `PdfCrumbs.svelte` are gone: the console uses the
kit's `Pager` and `Breadcrumbs` (`web/v0.17.0`).

Still local, each with one product:

- `MultiSelectFilter.svelte`: a multi-choice filter on the kit `select`, kept in the URL as a
  comma list, because `filter-bar` has only single choices. No other product has one yet, so it
  stays until a second does.
- `ImageQueryPalette.svelte`: the Ctrl+K query, built on the kit `dialog` and `input` rather than
  `command`, since its results come from the API as you type.
- Everything that knows packs, images, PDFs or jobs (`CardGrid`-style grids, previews, panels).

One pin differs: Tutored Ops uses Tailwind 4.1.18, where the kit and the other consoles pin
4.3.2. Raising it is Tutored Ops' change.

## CI path gates (actions/path-gates, 2026-12-19)

Every product's required CI job ran all its checks on every change, so a docs or skill edit waited
for the slowest suite. DD's `pr.yml` had grown its own inline docs-only, console and `scripts/ci`
checks; skill-forge had a Node classifier (`.github/scripts/path-gates.mjs`, PR 196). Joe asked
(Product Kit l5aa, and the thread "Add CI path maps to every repo") for one shared gate: the kit
now ships `actions/path-gates`, lifted from skill-forge's classifier, with `except` globs, the map
read from the base and a coverage mode. Each repository keeps its own map
(`.github/path-gates.json`); product-kit's is the first. The per-repo maps proposed to Joe are in
the project file `ci-path-maps/maps.md`. Facts found while mapping: web's changelog test reads the
server changelogs (product-kit), SKF's API test lists `console/src/routes`, Briefed's web test reads
`docs/survey-format.md`, and Briefed's self-hosted runner has no Node on `PATH` (a JavaScript
action runs on the runner's own Node). Deploybot and Tutored web have no check on PRs into `dev`,
so they get a map when they add one.

2026-12-20: DD, SKF Cloud and Briefed merged their maps on `actions/path-gates/v0.1.1`. Deploybot
wrote its own Go classifier (`scripts/pathgates`) for local gates, with two checks the kit lacked:
a file in groups with different skips is refused, and a top-level `checks` list catches a misspelt
skip. `actions/path-gates/v0.2.0` adds both, plus a local mode, so Deploybot can drop its copy
(Product Kit ny91).

2026-12-22 (Joe; Product Kit jumc): every product had written its own way to pick and run the gates
before a merge into `dev`. SKF Cloud (ee2b44b) had a shell block with `curl` and `jq`; Tutored
(ttd-webapp 1d049c0, ttd-backend 7eed80b) fetched the kit and read a table; Tutored Ops
(ttd-ops-backend 6367671, ttd-ops-console efef992) asked about one check at a time; DD (2d42e64) and
Briefed (3655aa3) matched files to groups by hand; Deploybot (63e3b3d) had `scripts/gates.sh
--changed` over its Go classifier. `index.mjs run` replaces the picking and running. Each product
keeps its map, now with each check's `commands`. Proofs that a check reads none of the files a group
skips stay in the product, since they depend on its code.

## Landing page check (site-check, 2026-12-23)

The five landing page sites (deploybot-site 77670f7, defect-drainer-site b7afca7, skill-forge-site
ee05019, briefed-site 0a91958, tutored-site dd33cca; Tutored Ops has none) share a stack, SvelteKit
prerendered on Cloudflare Pages, but little code, so the framework, components and scaffold stay out of
the kit. What they had each written was a test of the built pages (Product Kit 051e, Joe: "build it"):

| Check | Deploybot | DD | Skill Forge | Briefed | Tutored |
|---|---|---|---|---|---|
| Only known scripts | yes | yes | yes | no | no |
| Only known addresses | yes | yes | yes | attributes of pages | no |
| Links resolve | `/docs#…` only | anchors | sitemap and catalog | list of paths | `<a>` paths |
| Link-preview tags and picture | on the source | yes | yes | yes | in part |
| robots, sitemap, llms.txt | yes | yes | yes | llms.txt | files exist |
| Prune after the build | `postbuild.mjs` | the same | the same, keeps `search.js` | n/a | n/a |

`site-check` does all of these on every site. It checks each link and anchor, reads addresses as a
browser does, and refuses anything loaded from another site. Run on the five
builds of that day it passed four and found one fault, in the Defect Drainer site: `404.html` names its
styles as `./_app/…`, so a missing address one folder down shows a page without styles. Header,
section order, wording, video and language tests differ by site and stay there.

It is a package of its own, not part of `web`, because two of the sites use neither the kit nor
Tailwind, and a tarball rather than a file fetched by `curl`, because Cloudflare Pages runs it inside the
site's build.

The first paragraph's "components stay out" was changed on 2026-12-27: see "Landing page frame" below.

### Visit counting (2026-12-25)

Joe asked for one way to count page visits on the five sites, with GoatCounter (Product Kit 8j1p). What each had:

| | Deploybot 19cc58a | DD 3c2c969 | Skill Forge f1f16ef | Briefed 94aeb19 | Tutored dd33cca |
|---|---|---|---|---|---|
| GoatCounter | `count.v5.js` with its hash, in `app.html` | none (its work item is open) | `count.js`, not pinned, in the layout | none | none |
| Links load a new page | yes | yes | yes | no | no |
| Policy that limits scripts | none | none | `_headers` | none | in each page |

`site-check count` adds Deploybot's tag after the build, because the sites share no template to put it in: a site
gives only its code. The last two rows are why the check looks at `<body>` and at the policies. In a browser, the
tag alone missed every page opened by a link on Briefed, and counted nothing at all on Tutored.

## Landing page frame (site, 2026-12-27)

Joe asked for the scaffolding of the landing page sites to be shared (header, footer, video player, a way
back) while each site keeps its own look, and chose a package in the kit (Product Kit uosq, vtb8). This replaces
the 2026-12-23 decision to keep components out. What the five sites had:

| | Deploybot d9e338c | DD 64511c5 | Skill Forge 551eefb | Briefed b3c415d | Tutored 1699522 |
|---|---|---|---|---|---|
| Header: brand, links, Sign in, Menu at 640 px | yes | yes | yes | yes | yes |
| GitHub in the header | yes | behind a flag | yes | no (private) | no (private) |
| Header stays at the top on a computer | no | no | no | yes | yes |
| Language switch | header, links | none | none | none | footer, in the browser |
| Footer: Docs, llms.txt, legal, email, date | yes | yes | no Docs | no email | yes |
| Head tags | `SiteHead` | `Head` | `Head` | `SiteHead` | in the layout |
| Video | cover, then a frame that plays | native, drawn play sign | cover over the video | native | button and script |
| Updated date from git | committer's day | UTC, no renames, unshallows | HEAD's day | UTC, else HEAD's day | UTC, unshallows |
| Styles | Tailwind | plain CSS | plain CSS, strict policy | Tailwind | Tailwind |
| JavaScript in the browser | none | none | none | yes | yes |

Five versions of the same frame, under one written rule, with the same tests repeated in each site. The
package takes Deploybot's way to play the video (a cover laid over a `<video>` does not start it on touch
in Chrome) and Defect Drainer's way to read the date. It is not part of `web`, because two sites have no Tailwind, and its components have
their own CSS and need no JavaScript.

It was built into local copies of all five sites before release: every site built, passed `site-check` with
`frame`, and played its video at 1280 and 390 px wide. The check found the six Deploybot pages with no way back
(`/docs/security`, `/guides/defect-drainer-worker`, and install and security in both Chinese versions).

Stays in each site: the words, the sections, the pictures, the covers and films, and the look.

### Docs navigation (`DocsNav`, 2026-12-27)

Joe chose one side navigation for the docs and guide pages of all five sites (Product Kit uksu). What they had, at
the commits above (Deploybot d1605a9):

| Page | Sections | Its own list |
|---|---|---|
| Deploybot `/docs` | 7 | chips at the top |
| Deploybot `/docs/security`, `/guides/defect-drainer-worker`, Chinese install and security | 6 to 10 | none |
| Defect Drainer `/docs` | 6 | links at the top |
| Skill Forge `/docs` | 4 or 5 | none |
| Briefed `/docs` | 4 | a box of links at the top |
| Tutored `/docs` | 4 | none |

It is not `web`'s `section-nav`, which needs JavaScript and Tailwind. The mark on the section being read was CSS only
at first (`scroll-target-group`, `:target-current`), so Safari and Firefox showed none. Since `site/v0.3.0` a small
script marks it in every browser (Joe, 2026-12-27; Product Kit 6zy6); the CSS stays for a page without it. The phone list is open while its
mark is the page's `:target`, because a `<details>` would stay open over the section after a choice.

A page inside `DocsNav` has no way back (Joe, 2026-12-27; Product Kit dknb): the bar lists the docs pages on one
level, so a link "up" to one of them contradicts it. `site-check` asks for a way back everywhere else.

### Icons on the header links (2026-12-27)

Joe asked for an icon on every page link in the header, as GitHub and the language switch have, and none on Sign in,
which is an action (Product Kit jzvp). No site had any. The links at the commits above, and the icon each gets:

| Link | Sites | `icon` |
|---|---|---|
| Docs | all five (Deploybot in English) | `docs` |
| How it works | Briefed, Tutored | `steps` |
| Compare | Defect Drainer | `compare` |
| Skills | Skill Forge | `skills` |
| Install guide, using it in mainland China | Deploybot in Chinese | `install`, `region` |

An icon adds 24 px to a link. Below 800 px Deploybot in Chinese and Tutored in French then ran into the logo, so the
row shows words only from 641 to 799 px (Joe's choice), and Menu stays a word, because at 360 px its icon pushed Sign in
over the logo. `site-check` does not ask for icons: the names are typed, and a site without them is not broken.

Sister products in the footer (Joe, 2026-12-27): Deploybot, Defect Drainer and Skill Forge, the products for
engineers, list each other. Briefed and Tutored list none.

## Open questions for Joe

1. ~~**UI distribution.**~~ Decided (Joe, 2026-12-06, in the project's standing rules): products
   install `web/` from GitHub at a `web/vX.Y.Z` tag; npm only if outside users appear, and only
   after Joe decides it. Refined (Joe, 2026-12-06): from `web/v0.2.1` products install the built
   tarball attached to the tag's GitHub release, not the git dependency, because a git dependency
   needs git and a build allowance that image builds (slim images, pnpm 12) do not have.
2. ~~**shadcn ownership.**~~ Decided 2026-12-06: shared primitives live in product-kit; each
   product owns its styling and customisation.
3. **Package names.** Decided (Joe, 2026-12-06): packages are named by platform, so a later
   `mobile/` sits beside them. `go/` becomes `server/` (module
   `github.com/more-than-code/product-kit/server`) and `ui/` becomes `web/`
   (`@more-than-code/product-kit-web`), first released as `server/v0.2.0` and `web/v0.2.0`.
   The `go/v0.1.0` and `ui/v0.1.0` tags stay and get no new versions.

### `server/versions`: every save of a record (DD svqn, part 2)

Read at each `dev` on 2026-12-25 (Marketing OS at its open pull request 20):

| Product | Today | Fate |
|---|---|---|
| Tutored Ops (`ttd-ops-backend` ab8baac) | `role_play_drafts` holds the newest text and a counter; a stale save is 409 `version_conflict` with `version` | the counter becomes the version number, the refusal keeps its code and field, and old texts are kept |
| Marketing OS (ab15109) | `deliverable_versions`, numbered per deliverable, whole texts | the same shape; moves to the kit's rules and suite |
| Deploybot (2259637) | `host_file_versions`: old ones are pruned, and secrets encrypted | stays |

- The refusal is Tutored Ops' own: its code and its field, so its page and its agents see no change.
- From both: whole documents and not differences, numbers per record, the number the editor read in each save.
- New: the save runs in the product's transaction and two saves at the same moment are settled by the primary key;
  a save that changes nothing keeps nothing; restoring; `Ref` for approving one exact version; the agent beside the
  person; the suite.
- Left out: removing old versions, pictures and audio, merging two edits.

What stays in each product: the table and its SQL, the routes and who may use them, what a document holds and
whether it is valid, its states, and who approves.

### `web/`: a record's versions (`/version-history`, DD svqn, part 3)

Marketing OS (ab15109, its open pull request 20) has the one version page there is: a list, and what changed
from the version before the one shown. Tutored Ops (ab8baac) keeps only the newest text and is the next product that needs one.

- From Marketing OS: the list with who and when, its marks, and the change from the version before as the default.
- New: a note, the choice of any two versions, Restore with its question, the agent beside the person, a slot for the product's marks, older versions a
  page at a time, and that a version is read once.
- What stays in each product: the route, turning a document into text, its states and the button that approves.

### `server/comments`: threads on a record (DD svqn, part 4)

Read at each `dev` on 2026-12-25. Only Marketing OS (ab15109, its open pull request 20) has comments on a record:
`deliverable_comments`, a flat list with `shared`, true when the client sees it too, and 4,000 characters each.
Tutored Ops (ab8baac) needs them for its role-play packs. Defect Drainer's notes on an item are its history, not
a talk about a line, and stay.

- From Marketing OS: who sees a comment is a mark on it, which became an audience label on the thread; the
  length; that a client's comment is always one the client sees (its `Caller` has only that label).
- New: threads that open and close, anchors, the version and the quote, agents beside people, deleting one's
  own, counts for a list page, limits, events, the tools' contract and the suite.
- Left out: editing a comment, pictures, notifications (the product's, from `OnEvent`), and holding an agent's
  comment for approval: Joe, 2026-12-25, "Yes, comment but never approve".

What stays in each product: the tables and their SQL, the routes, what an anchor names, the audiences, who may
see a record, and telling people.

### `web/`: comments beside a record (`/comments`, DD svqn, part 5)

Marketing OS (ab15109, its open pull request 20) shows a flat list under a deliverable, with a box and the choice
whether the client sees it. No other product has comments on a page.

- From Marketing OS: the box with that choice, which became `audiences`.
- New: threads with answers under them, Close and Reopen, the button with a count beside a line, the quote with
  a note when the line changed, lines that are gone, closed threads a page at a time, and deleting one's own.
- The state is one object and not the panel's own, since the buttons beside the lines need its counts.
- What stays in each product: the six routes, what an anchor names, and where the panel stands on the page.

### `server/speech`: text to speech (DD tyjn)

Read at each `dev` on 2026-12-26:

| Product | Today | Fate |
|---|---|---|
| Tutored (`ttd-backend` 96267ee) | `internal/speech/speak.go`: OpenAI `gpt-audio-1.5` with the read-aloud checks (its PR 246) | moves to `speech/openai` after the release |
| Tutored Ops (`ttd-ops-backend`) | none yet; its approved plan records Role-play packs with OpenAI and Google voices | builds on the kit |
| The other five | a code search found none | nothing to move |

This is one product's code taken before the second had written its own: Joe approved the plan on 2026-12-26.

- From Tutored, unchanged: the instruction and its four examples, the transcript check, the too-short check, two
  tries, the token limit, and the thrown-away try in the usage. Its tests came with it.
- Changed: MP3 only; blank text, and text over 2,000 characters, is refused before it is sent; a redirect is not followed; an answer over the
  limit is an error and not cut; a request ends after 5 minutes; the usage is `price.Counts`.
- New: `speech/google`, the lists of voices, the MP3's length, and `speechtest`.
- Left out: speech to text, other formats, a language for OpenAI (it needs a new trial on real clips), prices
  (Joe: each product holds them). Azure came next, below.
- `speech/azure` (2026-12-26, Joe: "Azure and Kokoro as needed as well"): Tutored Ops uses it first, and already has
  two Azure voices in its list. No product had Azure code to lift.
- Kokoro needs no connection here. Joe has it run in a cloud session that hands the finished audio to Tutored Ops
  through its MCP tools, so its voices, its price of nothing and those tools are Tutored Ops'. `speech.Length`
  checks that audio (`ErrAudio` when it is not an MP3) and measures it.

What stays in each product: the choice of voice, the stored audio, jobs, screens, limits and price rows.

### `web/`: chat (`/chat`, DD tb3k)

Read at each `dev` on 2026-12-27. Joe approved the plan the same day; Deploybot's support agent and public demo
wait for it.

| Product | Today | Fate |
|---|---|---|
| Briefed (`bfd-backend` 59ffb01) | `web/src/lib/chat-session.svelte.ts` (1,146 lines), `components/chat/ChatMessages.svelte`, `ChatInput.svelte`, `LimitNotice.svelte` | can move to `ChatSession` and the two halves; keeps its library, attachments, quotes and approvals |
| Tutored (`ttd-webapp` be62243) | `src/lib/components/chat/ChatCanvas.svelte` (4,260 lines, the stream at 2776–2799), `ChatMessages.svelte`, `ChatInput.svelte` | the same; keeps voice, lessons and its cards |
| Deploybot (`bot-control-plane` 3ff3af3) | none; specified in `docs/spec-support-agent.md` and `docs/spec-public-demo.md` | adopts first, all of it |
| Defect Drainer, SKF Cloud, Tutored Ops, Marketing OS | no chat with an agent (DD's job chat shows a job's log) | nothing to move |

- In both: the `ai` package's `readUIMessageStream` over the product's own `fetch`, a client-made turn id, a Stop route,
  Enter to send, a box that grows, Send that becomes Stop, following the newest line until the person scrolls up.
- From Briefed: waiting out `chat_busy` after a Stop, one update a frame, the note on a reply that was cut off.
- New: the six endings under one name each, the same as `server/agent`'s; the limit that rests the box; the count of
  characters; no pictures and only allowed links by default; the panel beside the page.
- Changed: a finished tool call shows nothing without a card (Joe's progress line, DD xmbo).
- What stays in each product: storing and listing conversations, attachments, voice, quoting, the tools, their words
  and cards.

### `server/uploadlink`: files from an agent (DD sr0r)

Joe approved the plan on 2026-12-27, Tutored Ops first. Read at each `dev` on that day:

| Product | Today | Fate |
|---|---|---|
| Tutored Ops (`ttd-ops-backend` aba0d40) | `internal/app/roleplay_kokoro.go` asks for a link through an interface that nothing fills yet | adopts first |
| Skill Forge Cloud (`skill-forge-cloud` 0cdea56) | `api/internal/httpapi/org_samples.go`: a one-time code, its hash in a row; one file, 50 MB, an hour | moves when it next changes its upload code |
| Briefed (`bfd-backend` 59ffb01) | `server/internal/routes/libraryupload.go`: a signed token; one file, 3 MB, 15 minutes | the same |
| Defect Drainer (`defect-drainer-control-plane` c65508c) | `internal/mcp/uploads.go`: a random id in memory; one image, 5 MB, 15 minutes | the same; keeps its short holding area for the image |
| Tutored, Deploybot, Marketing OS | no upload by an agent (survey of 2026-12-26) | nothing to move |

- From Briefed: no table, and the check that the app is still connected. From Skill Forge Cloud: the stated size, the
  deadline for the sender, the cap on uploads at once, the limit on wrong links, and the check that the person still may. From
  Defect Drainer: the words of the tool's answer (`upload_url`, `method`, `expires_at`, `max_bytes`, `example`).
- Changed: the secret is in a header, where all three have it in the address, which hosts and proxies log. The link is
  sealed and not only signed, so it shows no ids. One link takes many files; a product that wants one keeps the
  link's id. A bad link counts against its address, but does not hold up a good one from there, since agents in one
  cloud share addresses.
- Not here: a browser that uploads straight to storage (DD pj64). Supabase makes that link, so it belongs in
  `server/storage`; it should use the same words in its answer.
- What stays in each product: the tool, who may call it, which files are accepted, the check of their content, storage,
  account limits and the record of who sent what.
