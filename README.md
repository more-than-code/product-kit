# product-kit

The shared shell for a family of web products: Go APIs with SvelteKit front ends.
It holds what every product's front end and API need and none of them should write again:
the UI frame and components, sign-in and sessions, roles, and MCP and API plumbing.

## Scope: shell, not logic

In product-kit:

- UI primitives and shell components (buttons, tables, sheets, header, theme switch).
- Go plumbing: bearer tokens, OAuth for MCP clients, MCP server wiring, session cookies, role names.

Not in product-kit:

- Anything that knows about a product's domain, its database schema or
  its API's response shapes.
- A product's colours, brand or copy. Components use the shadcn token names (`bg-primary`,
  `text-muted-foreground`, ...); each product defines their values in its own `app.css`.

Code moves here only when it is identical or near-identical in at least two products.

Report a security hole privately: see [SECURITY.md](SECURITY.md).

## Layout

```
server/      Go module github.com/more-than-code/product-kit/server
web/         Svelte 5 / SvelteKit package @more-than-code/product-kit-web
site/        Svelte 5 package @more-than-code/product-kit-site: the landing page sites' frame
site-check/  the check the landing page sites run on their built pages
actions/     GitHub Actions for the products' CI (actions/path-gates)
docs/        rules that go beyond one package
```

Packages are named by platform; a `mobile/` package can join them later. Each is versioned on
its own.

## Packages

| Package | What it holds | Since |
|---|---|---|
| `server/token` | Bearer tokens: `New(prefix)`, `NewHashed`, `Hash` (raw SHA-256) and `HashHex` (hex), constant-time `Equal`, `WellFormed(t, prefixes...)`, `HasPrefix` | `server/v0.2.0` |
| `server/oauth/redirect` | MCP OAuth redirect-URI rules: `ClaudeCallback`, `Valid(uri)` for client registration, `Matches(registered, requested)` (loopback: any port); `Rule` with `Claude` (the same rule) and `AnyHTTPS` (any https, loopback http) | `server/v0.3.0`; `Rule` `server/v0.19.0` |
| `server/signin` | Browser sign-in plumbing: `SetCookie` and `ClearCookie` (Path=/, Secure, HttpOnly, SameSite=Lax, for `__Host-` names), `SafeNext(next)` | `server/v0.3.0` |
| `server/role` | Organization role names `Owner`, `Admin`, `Member`; `Rank`, `AtLeast(role, min)`, `Valid` | `server/v0.3.0` |
| `server/webui` | The embedded web UI handler, for every product's front end: `Handler(fsys, Options{Header, Pages, PageCacheControl, Page})`; for a web app with public pages on its own host, `Options{Prerendered, NotFound, ImmutableCacheControl}`, `Redirect(origin)` and `ByHost(hosts, other)`; `Options{NoIndex}` (`server/v0.49.0`) keeps a signed-in app out of search engines | `server/v0.23.0` (was `server/console`, `server/v0.3.0`, host options `server/v0.11.0`) |
| `server/console` | Deprecated: the old name of `server/webui`, the same identifiers forwarding to it. Removed in the next server minor after `v0.23.0`; change the import | `server/v0.3.0` |
| `server/mcpkit` | The `/mcp` endpoint: `NewHandler(Options, Bind)` (go-sdk Streamable HTTP, stateless, JSON responses, a fresh server per request, one schema cache) and its call log, one `Call` record per request | `server/v0.4.0` |
| `server/oauth/authserver` | The MCP host's OAuth 2.1 server behind a product `Store[R]`: metadata, client registration, authorize, token (PKCE S256, rotation, reuse revokes), `Bearer`, `AccessHash`, `SetChallenge`; revocation with an optional `Revoker` store; options to keep a ported server's clients; another protected path and a single token, with no expiry or a fixed lifetime (`ResourcePath`, `SingleToken`, `TokenTTL`); `authservertest` has an in-memory store and `Run`, the Store contract suite | `server/v0.5.0`; revocation and options `server/v0.19.0`; `ResourcePath`, `SingleToken`, `Result.Extra` `server/v0.26.0`; `TokenTTL` `server/v0.46.0` |
| `server/oauth/connect` | One connection from a product's server to a service that runs `oauth/authserver` in single-token mode: `Start`, `Callback`, `Status`, `Disconnect`, `Token` and `MarkEnded` behind a product `Store`; discovery, client registration, PKCE S256, state tied to the owner's session, revocation; the token stored sealed, by a `seal.Box` or the product's own `Lock` (a key service). `connecttest` has an in-memory store, a stand-in service, `Run`, the Store contract suite, and `RunLock`, the same for a `Lock` | `server/v0.27.0` |
| `server/seal` | A stored secret the product must read back (another service's token), sealed with AES-256-GCM: `Parse("id:key,...")`, `Seal(secret, binding)`, `Open(sealed, binding)`; the key id lets the key change. Standard library only | `server/v0.27.0` |
| `server/uistream` | Writer for the AI SDK UI message stream v1: headers, typed chunks, `[DONE]`, and every chunk written (`Chunks`), so a turn whose client left can still be stored. `NewRecorder()` is a writer for a turn with no browser, and `Text()` is what the turn said | `server/v0.6.0`; `NewRecorder` and `Text` `server/v0.52.0` |
| `server/agent` | One chat turn: the `Model` interface, `Tool`, `Run` with a step cap, a 780 s deadline, an `abort` part on Stop or deadline, a last step that may not call tools, tools in order, and an `Outcome` with token usage; since `server/v0.13.0` `Outcome.Calls` lists each model call (answering model, usage with 1-hour cache writes apart, cut off or not, bytes streamed); `Tool.ModelOutput` gives the model its own text for a tool's result while the stream keeps the result, and `Options.MessageID` sets the start part's `messageId`; since `server/v0.20.0` `Tool.EndsTurn` ends the turn after a tool, `Options.PrepareStep` locks the tools for a step with a note for the model (`Request.Note`), and `Options.StepTimeout` bounds each step | `server/v0.6.0` |
| `server/turns` | Stop for a chat turn on any instance: `IsTurnID`, `Registry` (`Start`, `Stop`) over the product's two-method stop-flag `Store`, polled once a second; `MemoryStore` for tests | `server/v0.6.0` |
| `server/password` | Personal-account passwords in the apps' stored scrypt format (`saltHex:hashHex`, N=16384, r=8, p=1, 64-byte key): `Hash`, `Verify` (one scrypt whatever is stored, constant-time compare), `DummyHash`, `MinLength`, `MaxLength`, `Len` | `server/v0.7.0` |
| `server/session` | Personal-account sessions behind a product `Store`: one opaque prefixed token for the web cookie and the mobile bearer, only its SHA-256 stored; `Manager` with `Issue`, `Start`, `End`, `Resolve`, `List` (the devices list), `Revoke`, `RevokeOthers`, `CrossSiteWrite`; `sessiontest` has an in-memory store and `Run`, the Store contract suite | `server/v0.7.0` |
| `server/account` | Personal-account sign-in rules as flows over a product `Store`: `Register`, `RegisterWithoutPassword`, `InspectVerify`, `ConfirmRegistration`, `ConfirmLink`, `ConfirmEmailChange`, `ResendVerification`, `SignIn`, `Forgot`, `InspectReset`, `Reset`, `ChangePassword`, `ChangeEmail`, `CancelEmailChange`, `ConfirmOwner` (the check before an account deletion), `SignInWithIdentity` (the rule for joining an account), `Methods`, `ProveOwner`, `AddIdentity` and `RemoveIdentity` (the ways to sign in, listed and changed), `AddEmailSignIn`, `InspectEmailSignIn` and `ConfirmEmailSignIn` (a second address with a password); typed `Refusal`s and `*RateLimited`; `Limiter` (fixed windows, HMAC keys) over a `LimitStore`; `Config.HumanCheck` with `WithHumanToken`, a check that a person is there on a busy day; `NormalEmail`; `accounttest` has an in-memory store and `Run`, the Store contract suite | `server/v0.7.0`; `RegisterWithoutPassword` and `InspectVerify` `server/v0.47.0`; the four for sign-in methods `server/v0.58.0`; `HumanCheck` `server/v0.65.0`; the three for a second address: `server/v0.67.0` |
| `server/profile` | What people give about themselves: `Name(raw)` (trimmed, 1 to 100 characters on one line, no control, direction or hidden characters) and `CheckPicture(bytes)` (a still, square PNG, JPEG or WebP, at most 256 KiB and 512 px a side, its metadata taken out). See "A person's profile" below | `server/v0.73.0` |
| `server/humancheck` | Is a person there, or a robot: the one-method `Checker` and `NewTurnstile(secret, hosts...)`, which asks Cloudflare about the token of its widget (5 s timeout, only for the product's own hosts and the form's action, sends the token and the key only), with `ErrSecretKey` for a key that Cloudflare does not know; `humanchecktest` has checkers that pass, fail or cannot ask | `server/v0.65.0` |
| `server/signin/google` | The Google sign-in handshake (go-oidc, x/oauth2): `Handshake.Start` (state, nonce and PKCE S256 in a signed, ten-minute state cookie; `prompt=select_account`) and `Callback` (state, code exchange, ID token signature, issuer, audience, expiry and nonce checked), returning an `account.Identity`, `Next` and `Data`; typed `Error`s. With `Scopes` or `Offline` set it also returns the OAuth token (`Result.Token`), with `Refresh` and `Revoke` (from `server/v0.28.0`). `Verifier.Verify` checks the ID token a product's own iPhone or Android app gets from Google's SDK and returns the same identity (from `server/v0.29.0`) | `server/v0.7.0` |
| `server/signin/github` | The GitHub sign-in handshake (x/oauth2): `Handshake.Start` (signed state cookie, PKCE S256, returns GitHub's URL) and `Callback` (the person's `ID` and `Login`; the access token is used once and dropped). No permission and no email are asked for, unless `Email` is set: then `Result.Email` is the verified primary address (from `server/v0.57.0`). Know people by `ID`: a login can pass to someone else. GitHub's addresses can be set, for GitHub Enterprise. `githubtest` has a fake GitHub for a product's tests | `server/v0.43.0` |
| `server/signin/apple` | Sign in with Apple. For a website: `Start`, `Return` (the form Apple posts back) and `Callback`, returning an `account.Identity`, `Next` and `Data`. For the product's iPhone app: `App` trades the authorization code. `Revoke` ends the sign-in when the person deletes their account, from the `Grant` each sign-in returns. The client secret is made fresh from the team's key for every call, so nothing has to be renewed. `appletest` has a fake Apple for a product's tests | `server/v0.60.0` |
| `server/mail` | One account mail through a provider: `Message`, the one-method `Sender`, `NewResend(Config)` (Resend over net/http, 10 s timeout, `ErrNotConfigured` when the key or sender is missing, `*StatusError` with the status only, no retry, never logs), and `Limit`, a `Sender` with a daily share for one kind of mail; `mailtest.Recorder` for tests. `NewLayout(Brand)` and `Layout.Message(Content)` write a mail in the product's logo and colours, as HTML and plain text ("Branded mails"). The mail's words stay in the product | `server/v0.8.0` |
| `server/release` | Release notes from one Markdown changelog format (`## vX.Y.Z — YYYY-MM-DD` or `## name — YYYY-MM-DD`, `## Unreleased` first, `- ` changes): `Release`, `Parse`, `ParseSet` (one file per language, same releases), `Latest`, `Released`, `Highlights` (the MCP instructions line), `IsUnseen`, `Anchor` | `server/v0.10.0` |
| `server/clientip` | The caller's address behind proxies: `Resolver{Trusted, Header}.Addr(r)` (the peer, or the nearest `X-Forwarded-For` hop that is not a trusted proxy; `Header` for a platform that sets the address itself, such as Vercel), `Key(addr)` (the address, or the /64 for IPv6) and `ParsePrefixes` | `server/v0.9.0` |
| `server/ratelimit` | Fixed clock-aligned windows behind a product `Store`: `Rule`, `Limiter.Allow(ctx, rule, key)` with the wait for `Retry-After`, `MemStore` for a one-process server (bounded; when full it forgets a low bucket and never refuses a new caller, from `server/v0.10.1`), `Hash(salt, value)` for keys that reach a table, the `PerIP` middleware (the product writes its own 429), and `Limiter.Blocked`, which checks a window without taking a slot so only failed attempts count (the Store must be a `Counter`; `MemStore` is one; from `server/v0.15.0`) | `server/v0.9.0` |
| `server/writecheck` | Whether a browser's write came from the product's own page: `Policy{Header, Origins, SameHost, Host, SameOriginOnly, NoOrigin}.Allowed(r)` (the console's own header, exactly one known `Origin`, `Sec-Fetch-Site: same-origin` when sent); `session.CrossSiteWrite` runs on it | `server/v0.9.0` |
| `server/httpx` | `Headers{Referrer, NoStore, Private}.Wrap(h)` (nosniff, frame DENY, referrer policy, `no-store` on the API paths) and `Recorder`, a response writer that records status and bytes and keeps streaming working (`server/v0.9.0`); `AccessLog(logger, LogOptions)` (one line per request: method, route pattern, status, ms, request id), the opt-in `RequestID` (a new UUID per request as `X-Request-Id` and in the context, `RequestIDFrom`), and `WriteJSON` and `WriteError(w, status, code, fields)`, the answer shape of [docs/api-answers.md](docs/api-answers.md) | `server/v0.12.0` |
| `server/safefetch` | Fetch a user-given web address without reaching anything but the public internet: `New(Options)`, `Client.Get` (https only, default port, a deadline, a size cap, a content-type list, redirects checked hop by hop, an `*Error` with a stable code), `Client.HTTP()` (the guarded `*http.Client` for a caller's own protocol) and `Blocked(addr)`; a host is refused when any of its addresses is not public, and the check is at connect time | `server/v0.9.0` |
| `server/guardrail` | One call per message of an in-app agent chat, in place of `agent.Run`, that runs a fixed list of checks: the message's length and count, one reply at a time, the replies running at once, the spend caps before every model call, known secret shapes taken out, a topic check (always for visitors), only the listed tools up to a number of calls, each tool result cut, cleaned and marked as data, and each call's cost recorded. The product fills in `Rules`; `New` refuses incomplete ones. `*Refused` is a limit, with its HTTP answer; `ToolText` marks stored results that go to the model again. `Turn.FollowUp` and `Note` tell the agent what became of an action the person decided on (from `server/v0.75.0`). A `Budget` is one day's amount for several chats, which can change while the server runs (from `server/v0.80.0`). `guardrailtest.Run` checks the product's own chat route with a stand-in model; see [Guardrails for a chat](#guardrails-for-a-chat) | `server/v0.69.0` |
| `server/visitorchat` | An agent chat for people who are not signed in, on top of `server/guardrail`: `NewPage(PageConfig)` with `Mount` (the routes that start a conversation after a human check, answer a message and stop an answer) and `Framed` (only one website may show the page in a frame); `New(Config)` for a chat whose `Conversation` the product keeps itself, with tools; `CallPrice` for the budget; `Keeper`, which hands ended conversations without private details to the product, unless the visitor said no (from `server/v0.77.0`). Conversations are in one server's memory. See [A chat for visitors of a website](#a-chat-for-visitors-of-a-website) | `server/v0.76.0` |
| `server/visitorchat/chatsummary` | What visitors asked, from the conversations a product kept: `Make(ctx, Input)` makes one model call without tools and returns the questions asked most, what was refused or not answered, and suggested facts and page changes, each checked by the program. See [Keeping conversations](#keeping-conversations) | `server/v0.77.0` |
| `server/privatetext` | Takes private details out of text that strangers wrote, before it is stored: `New(Options{Sites, Hosts, Own})` and `Cleaner.Clean`, which replaces keys and passwords, email addresses, web addresses and hosts that the product does not list, IP addresses, long numbers and the user's name in a home folder with a mark such as `[email]`. It does not find a person's name in a sentence | `server/v0.77.0` |
| `server/usage/price` | What an AI call cost, from dated price rows: `Row` (tokens, characters or minutes; an optional long-prompt tier), `Counts`, `New(lists...)` (a model in a later list replaces the earlier list's rows), `Lookup`, `Cost` (reports: an unknown model is unpriced), `Meter` (allowances: an unknown model is charged at the row that makes the call dearest, from its line such as `claude-haiku`, else its family, else the table), `Normalize` (drops a dated suffix and a `[1m]` marker), and `Claude()`, Anthropic's list prices. Whole micro-USD, rounded up | `server/v0.13.0` |
| `server/usage` | Metered AI usage over the product's own table: `Row`, the three-method `Store`, `Meter` with `Record` (prices from `usage/price`, never fails the request), `TurnRows` and `RecordTurn` (a chat turn call by call; a cut-off call's output estimated at one token per 3 bytes streamed, marked `Estimated`), `Check` (`Allowed`, `AllowanceUsed`, `Busy` for the plan group's UTC-day budget; no reservation) and `Summary`; windows `Cycle` (30 days from the anchor), `Window` (with a reset) and `Day`; `usagetest` has an in-memory store and `Run`, the Store contract suite | `server/v0.13.0` |
| `server/jsjson` | JSON as Node's JavaScript holds and writes it, for a Go server that replaces a Node one and must answer byte for byte: `*Object` (keys in JS order: array indexes ascending, then first-set order; `NewObject(kv...)`, `Set`, `Get`, `Value`, `Has`, `Delete`, `Keys`, `Len`, `Clone`), `Parse` (JSON.parse), `ParseBody` (Fastify's parser: BOM dropped, `__proto__` and `constructor.prototype` refused with `ErrForbidden`), `Marshal`, `MustMarshal` and `MarshalIndent(v, indent)` (JSON.stringify, compact or indented), `Raw`, `Number` (Number#toString), `Quote`, deep `Clone`, and `String`, `Truthy`, `Trim`, `ToLower`, `IsSpace`, `Len16`. Lone UTF-16 surrogates are kept as WTF-8 and written as `\uXXXX` | `server/v0.14.0` |
| `server/pgdb` | Postgres rules every product must get the same (pgx/v5): `PoolConfig(url, PoolOptions{Pooler, Serverless, KeepJIT})`, a pgxpool config with limits for a small shared host (4 connections, closed after 30 s idle, replaced after 5 min, jit off) that the database URL's `pool_*` settings override; `SQLLimits` and `Apply`, the same for `database/sql`; `Check`, a warning at start when the pool may open more than its role is allowed; `Stat`, the pool's numbers; see [Database connections](#database-connections-one-pool-with-small-host-limits); `Pooler(cc)` (exec mode `PoolerMode` and no statement caches, for Supabase's transaction pooler or PgBouncer) and `JSON(v)`, the json/jsonb argument that works in every exec mode (raw JSON bytes or text checked, anything else marshalled; never bind a `[]byte` to jsonb). `pgtest` for database tests: `Config(t, envVar, open)` builds the test pool with the product's own production config function (nil: `Pooler`), so tests run in production's exec mode; skips without the variable; `Schema(t, cfg)` is a fresh schema dropped after the test | `server/v0.21.0`; the pool functions `server/v0.50.0` |
| `server/skillstore` | Versioned skill and system-prompt text in the product's own database, loaded live: `Version` (skill, version, source, content, extra files, SHA-256; `NewVersion`, `Digest`, `Verify`), the four-method `Store` (`Put`, never overwriting; `Pin`; `Pinned`; `Versions`), `Loader.Get` (the pinned version with its hash checked, kept per instance for a minute, else the product's embedded copy, logged with the reason) and `FromRegistry` (files fetched from the Skill Forge registry checked against its `registry-lock.json`); `skillstoretest` has an in-memory store and `Run`, the Store contract suite | `server/v0.22.0` |
| `server/approval` | A write an assistant asks for waits until the signed-in person approves or declines it: `Gate` (a product's write tools by kind; `Decide` holds a call, also one of an unlisted write tool; `Check` is the write check for a test), `Settings` (which kinds wait), `Choices` (what one connected app may save without asking, by area; `DecideFor`, `ParseChoices`; from `server/v0.66.0`, as is `Gate.Always`), and `Service` over the product's own table (`Hold`, `Get`, `List`, `Approve`, `Decline`). Approving runs the product's code and writes the change's status in one transaction, once. The names every product gives assistants: `CodeApprovalRequired` (`approval_required`) and `ToolGetChange` (`get_change`); `approvaltest` has an in-memory store and `Run`, the Store contract suite | `server/v0.25.0` |
| `server/toolparity` | `Check(rows, agent, mcp)`: every tool of a product's in-app agent and of its MCP server is matched to the other side in a `Row`, or has the reason it has no counterpart. `CheckAll(rows, Channels{Agent, MCP, App})` adds the app's own screens, by the routes they call | `server/v0.25.0`; `CheckAll` `server/v0.51.0` |
| `server/agentchat` | The contract of the MCP tools with which a connected app talks to a product's own in-app agent (`send_agent_message`, `get_agent_chat`, `list_agent_chats`, `update_agent_chat`): their names, shared error codes and `Check(toolList, Options{MaxMessage, Fields})`, which holds a product's own tools to it in a test. The product writes the tools | `server/v0.52.0` |
| `server/feedback` | A signed-in person's report (a problem or an idea) filed in the product's Defect Drainer project through its intake push v1: `ReadReport` and `ReadDraft` (fields, limits, error codes), `New(Config)` and `Sender.Send` over the product's own table (a daily limit per user, a daily cap for the product, push, store once; sending again files nothing new), `Sender.SendWithPictures` (the same with up to 4 PNG, JPEG or WebP pictures, sent without their metadata), `Sender.Add` and `Sender.Delete` for a report the person sent, `Sender.Check` ("may already be reported") with `Report.MatchID` ("Me too"), `Sender.Summaries` (the approved lines of what others reported), `Status` (error to HTTP status and code), `Key` and `DraftID`. The reporter is one of the product's declared role labels and no user id leaves the product; `Row.Reference` keeps the code Defect Drainer makes for each report, which only the product can match to a person. `ToolPropose` (`propose_report`) with `ProposeTool`, and `ToolSend` (`send_report`), are the names every product uses; `feedbacktest` has `Run`, the Store contract suite, an in-memory store and a stand-in for Defect Drainer | `server/v0.27.0` |
| `server/handle` | Unique GitHub-style names for accounts and organizations, one set per product: `Clean` (the form of a name), `Reserved` (the shared reserved names and their look-alikes; a product adds its own), and `Service` over the product's own table (`Check` for a new organization, `Rename`, `Hold`). A name never passes to another organization except through a `Verifier`, a GitHub account's name goes only to the person who proved that login, and an organization is renamed once in 30 days. `CheckRule` (10 names an hour per person), `Status` and the refusal codes are the same in every product; `handletest` has an in-memory store and `Run`, the Store contract suite. `Verifier` marks an organization as verified, locks its name, and gives it a name that an unverified one holds after 14 days' notice; `handletest.RunVerified` checks the product's `VerifyStore`, races included | `server/v0.33.0`; `Verifier` `server/v0.48.0` |
| `server/org` | Accounts, organizations and members. One kind of owner, the organization: `SignUp` gives each person one marked `personal` (what to call it: "Organizations"), `Create` makes more (20 owned at most), `SetRole` and `Remove` change members, and an organization always keeps an owner. Names come from `server/handle`; the rules for a member change are `Facts`, which the product's `Store` asks inside its transaction. Refusal codes (`Status`) and MCP tool names are the same in every product. `Converter` turns an account into an ordinary organization where it stands, and gives the person a new one. `Mover` moves a project between two organizations one person owns, over the product's `MoveStore`. `orgtest` has an in-memory store and the contract suites `Run`, `RunConvert` and `RunMove`, races included | `server/v0.34.0`; `Mover` `server/v0.35.0`; `Converter` `server/v0.74.0` |
| `server/project` | Who may open a project, and as what: the roles `Admin`, `Member`, `Viewer`, the visibilities `Private`, `OrgView`, `OrgWork`, and `Person.Access`, which answers one person's role and where it comes from. `Facts` has the rules for adding, changing and removing people, for the visibility, and for an invitation that joins the organization and the project in one step; the product's `Store` asks them inside its transaction. Refusal codes (`Status`) and MCP tool names are the same in every product. `projecttest` has an in-memory store and the contract suite `Run`, races included | `server/v0.74.0` |
| `server/signup` | Who may make a new account: `Rule` (`Invited`, `Open` with an optional cap on new accounts a UTC day, `Closed`), kept in the product's database and changed with no restart; `Facts.Check` gives the answer inside the product's sign-in transaction, with `Status` and the refusal codes `signup_invite_only`, `signup_closed` and `signup_full`. People with an account always get in. Not tied to a provider. `signuptest` has `Run`, the contract suite for a product's sign-in, races included, and an in-memory product | `server/v0.44.0` |
| `server/limits` | How much an account may keep: `New(Config{Limits, Across})`, a named list with the normal and the operator's amount of each; `Room`, the check under the account's lock in the transaction that adds; `Check`, the same for a use already counted; one `*Refusal` with `Status` (409 `limit_reached`, 429 `rate_limited` for a daily limit) and `Fields`; `Summary`, each limit with used, max, percent and level (`fine`, `near` from 80 %, `full`); `Added.Warning`, the sentence for the call that crosses 80 % or reaches the limit; `ToolGetLimits` with its description and schemas, the agents' tool; `Server`, the product's own database size (`Database`), sign-up cap (`SignUps`) or any `Measure`, for operators; `NewMailer`, which mails a person once at 80 % and once at the limit, and operators about the server. The product counts its own tables; `limitstest` has `Run` and `RunMails`, the contract suites for its counting, its additions and its record of mails, races included, and in-memory stores; see [Limits per account](#limits-per-account) | `server/v0.53.0`; warnings, `get_limits` and `Server` `server/v0.54.0`; `NewMailer` `server/v0.55.0` |
| `server/settings` | The server's own settings that its owner may change on a page: a list (`Setting`) with each one's kind, default, least and most, and its environment variable. **The value saved on the page wins over the variable, and the variable over the default**; a setting can say that the server wins (`ServerWins`) or that only the server sets it (`ServerOnly`, and every `Secret`). `Save` checks everything, saves all or nothing, refuses when someone else saved in the meantime, and the new values are in use without a restart. `Values` reads them in code, `Section` answers a page, `Status` maps the refusals. The product owns the table and its SQL (`Store`), the audit row and who may open the page. `settingstest` has `Run`, the contract suite with two saves at once, and `Mem`. See "Server settings" below | `server/v0.82.0` |
| `server/standing` | Whether a person may act: blocked by an operator, or leaving (they asked to delete the account and can still keep it). `State.Act`, `State.SignIn` and `OrgActs` are the one gate for sessions, agent connections, tokens and sign-in; `Service` over the product's tables has `Block`, `Unblock`, `Plan`, `Delete`, `DeleteFor`, `Keep` and `EraseDue`, the job that erases accounts once their date has passed, files before rows. Refusal codes (`Status`) are the same in every product. `standingtest` has `Run`, the contract suite for a product's Store and its doors, races included, and an in-memory product | `server/v0.45.0` |
| `server/operator` | Who a product's operators are (its own staff, for actions across every organization): a flag on the person, never an organization role. `ParseIdentities` reads the setting that names the first ones, by provider and the provider's id and never by login or email; `Service` over the product's own column gives the flag at sign-in (`SignedIn`) and checks it (`Check`, `Is`). A flag taken away is not given back by the next sign-in. `Status` and the refusal code are the same in every product; `operatortest` has an in-memory store and `Run`, the Store contract suite | `server/v0.42.0` |
| `server/owner` | Which one account owns the product itself, the only one who sees its Users page: one row in the product's own database, which refuses a second, set by hand in SQL and by nothing else. `Lookup` is the product's query, with `Is` for the answer about the signed-in person, `Check` first in every route of the owner's (404 `not_found` for anyone else) and `CheckNotOwner` before an account is blocked or deleted (409 `account_owns_product`); `Status` maps both. `ownertest` has `Run`, the contract suite that also proves the database takes one owner only, races included, and an in-memory product | `server/v0.56.0` |
| `server/versions` | Every save of a record kept whole and numbered 1, 2, 3 and so on, with who saved it, when and a note. `Service.Save` runs in the product's own transaction, answers a save made from an old version with a `*Conflict` (409 `version_conflict` and the newest number) and keeps nothing when the document did not change; `Restore` saves an old document as a new version, for a person only; `Get` and `List` read; `Check` answers the one exact version, a `Ref` of number and hash, that a person approved. Also the contract of the MCP tools `list_versions` and `get_version`, and their `toolparity` rows. The product owns the table and its SQL (`Store`), who may read or save, and its states. `versionstest` has `Run`, the contract suite with saves at the same moment, and `Mem`. See "Kept versions of a record" below | `server/v0.59.0` |
| `server/comments` | Threads of comments on a record, or on one line or field of it, with the version and a quote of what the person read. `Service` has `Start`, `Answer`, `Add` (for the tool), `Close`, `Reopen`, `Delete` (one's own, for good; its place stays), `EraseUser` for a deleted account, `List`, `Get` and `OpenCounts`. A `Caller` carries the audiences they may see; a thread outside them is a 404. An agent comments and answers, closes only a thread it started, and never reopens, deletes or approves. `OnEvent` tells the product what started, was answered or closed. Also the contract of the MCP tools `list_comments`, `add_comment` and `close_comment`, and their `toolparity` rows. The product owns the tables and their SQL (`Store`), what an anchor names and who may see the record. `commentstest` has `Run`, the contract suite, and `Mem`. See "Comments on a record" below | `server/v0.61.0` |
| `server/speech`, `server/speech/openai`, `server/speech/google`, `server/speech/azure` | Text to speech: a `Speaker` reads a text aloud (`Speak`) and lists its `Voices` with the languages they speak. The answer is an MP3, its length, the model and what the service charges for, in the form `server/usage` records, also when the call failed. OpenAI is a chat model that speaks, so its transcript is compared with the text, audio too short for the text is thrown away, and it is asked twice at most. Google has the Chirp 3 HD voices, and Azure (since `server/v0.63.0`) its neural voices. No prices: those rows are the product's. `speechtest` has a pretend service for all three. See "Text to speech" below | `server/v0.62.0` |
| `server/live` | Tells an open page that something it shows has changed; the page then reads it through the product's own API. A signal carries a topic and a stamp, never data. `Publisher`, with two implementations: `Hub` (streams held in this process, for a product on a long-running server; checks each listener) and `Supabase` (one request per change through Supabase Realtime, for a product on short-lived functions). `Topics` makes unguessable topic names for the second. The web half is `/live` | `server/v0.36.0` |
| `server/storage` | A product's files in one bucket, of Supabase Storage (`New(Config)`) or of a storage with the S3 API such as Cloudflare R2 or AWS S3 (`NewS3(S3Config)`). Both give the same `Bucket`: `Put` (streamed, with a size and a content type; a taken key is `ErrExists` unless `Overwrite`), `Get`, `Info` (size and content type without the download), `List`, `Delete`, `SignDownload` (a download link that expires) and `Check` (are the settings right). An S3 bucket also has `SignUpload`, a link with which a browser uploads one file of a fixed size and type straight into the storage. For Supabase it signs in as an account of the product's own Postgres role and renews the token by itself, or takes a long-lived token; it refuses one for any other role, so a pasted service key stops the server. An expired token is an error and never `ErrNotFound`. Errors name no key, bucket or credential | `server/v0.41.0`; the account and `Check` `server/v0.79.0`; `NewS3` and `SignUpload` `server/v0.86.0`; `Info` `server/v0.87.0` |
| `server/uploadlink` | A temporary link through which an agent sends files to a product, when they are too big for a tool call: `New(Config)`, then `Make(Request)` for the product's tool, and the handler for `PUT <path>/{name}`. The link is sealed (no table), ends in an hour at most and can only add files; its secret is a header, never the address. The product supplies `Allowed` (asked for every file) and `Take` (checks and stores it). `uploadlinktest` has a pretend sender. See "Upload links for agents" below | `server/v0.72.0` |
| `server/llm/anthropic` (module `server/llm`) | The `agent.Model` for Claude on the Messages API (official Go SDK): adaptive thinking with summarized reasoning, effort, cached system prompt and conversation, eager tool input, web search 20260318 with its code execution step, `tool_choice` none on the final step; the app shapes provider tool output with `ServerToolOutput`; since `server/llm/v0.2.0` each step reports the answering model and the 1-hour cache writes (for `server/usage`); `Call` runs one call with no tools (text, optional text-delta callback, answering model, usage; no cache mark for the conversation or `System` since `server/llm/v0.3.1`), `Fallbacks` sends the server-side refusal fallback, `RefusalText` ends a refused step with a text and `content-filter`, `SystemBlocks` sends the system prompt as blocks with or without a cache mark; `CheckKey` checks a key and a model without sending a message; `TurnModel`, `TopicCheck` and `ErrorStatus` are what a chat under `server/guardrail` needs from Claude (`server/llm/v0.7.0`) | `server/llm/v0.1.0` |

## Versions and tags

Each package has its own semver tags, prefixed with its folder:

- `server/v0.2.0`, ... for the Go module. Go requires this prefix for a module in a
  subfolder, so `go get github.com/more-than-code/product-kit/server@v0.2.0` resolves the
  `server/v0.2.0` tag.
- `server/llm/v0.1.0`, ... for the model adapter module `server/llm`, released after the
  `server` version it needs, with no `replace` in its `go.mod`.
- `web/v0.2.0`, ... for the UI package. From `web/v0.2.1` each tag has a GitHub release with
  the built package attached as `more-than-code-product-kit-web-X.Y.Z.tgz`.
- `site/v0.1.0`, ... for the landing page sites' frame. Each tag has a GitHub release with
  `more-than-code-product-kit-site-X.Y.Z.tgz` attached.
- `site-check/v0.1.0`, ... for the landing page check. Each tag has a GitHub release with
  `more-than-code-product-kit-site-check-X.Y.Z.tgz` attached.
- `actions/path-gates/v0.1.0`, ... for the CI path gate. Its release text gives the `uses:` line
  pinned to the tagged commit's SHA.

The packages were first released as `go/v0.1.0` and `ui/v0.1.0` (module
`github.com/more-than-code/product-kit/go`, package `@more-than-code/product-kit-ui`). Those
tags stay and still install, but get no new versions; `server/v0.2.0` and `web/v0.2.0` have the
same contents under the new names, so moving is an import path or package name change.

Below 1.0 a minor bump may break callers; each tag's release notes say how to move. The notes
live in each package's changelog (`web/CHANGELOG.md`, `site/CHANGELOG.md`, `server/CHANGELOG.md`,
`server/llm/CHANGELOG.md`, `site-check/CHANGELOG.md`), in the same changelog format the products use (`server/release`): a
breaking change starts with `Breaking:`. Read every entry between your version and the new one
before moving. Tags are cut from `main` by the `tag` workflow (Actions tab, or
`gh workflow run tag.yml --ref main -f package=server -f version=0.2.0`). It tags the head of `main`,
or the full SHA given as `commit`, after checking that the commit is on `main`, the tag is new,
the `package.json` has that version (for `web`, `site` and `site-check`), the package's `CHANGELOG.md` has an entry for that
version, and the package's CI job passed on that commit. That entry becomes the text of the tag's
GitHub release (one for every package). The `notes` workflow rewrites the text of existing releases
from the changelogs on `main` (`gh workflow run notes.yml --ref main -f tags="web/v0.19.0"`, or
`-f tags=all`).
For `server/llm` it also runs `scripts/check-llm-release.sh`: the module's `go.mod` must have no
`replace` and must require `server` at a version whose `server/vX.Y.Z` tag exists. So the order
is: tag `server`, merge a PR that drops the `replace` and requires that tag, then tag
`server/llm` (`-f package=server/llm`).
For `web` and `site` it then builds and packs the package at that commit and creates the tag's GitHub
release with the tarball attached; `site-check` is packed and released the same way, with no build.

## How products use it

Go, in the product's `go.mod`:

```
go get github.com/more-than-code/product-kit/server@v0.2.0
```

```go
import "github.com/more-than-code/product-kit/server/token"

plain, hash := token.NewHashed("ex_ing_") // show plain once, store hash
if !token.WellFormed(presented, "ex_ing_") { /* 401 before any lookup */ }
ok := token.Equal(token.Hash(presented), stored)
```

`Hash` returns raw bytes and `HashHex` lower-case hex; use the form the product already stores,
so adopting the package changes no stored value.

```go
import (
	"github.com/more-than-code/product-kit/server/oauth/redirect"
	"github.com/more-than-code/product-kit/server/role"
	"github.com/more-than-code/product-kit/server/signin"
	"github.com/more-than-code/product-kit/server/webui"
)

if !redirect.Valid(uri) { /* 400 invalid_redirect_uri at registration */ }
if !redirect.Matches(client.RedirectURIs, req.RedirectURI) { /* refuse the authorization */ }

signin.SetCookie(w, "__Host-example_session", plain, 7*24*time.Hour)
http.Redirect(w, r, signin.SafeNext(state.Next), http.StatusSeeOther)

if !role.AtLeast(member.Role, role.Admin) { /* 403; the rule itself stays in the product */ }

mux.Handle("/", webui.Handler(build, webui.Options{
	Header:  http.Header{"Content-Security-Policy": {csp}, "Referrer-Policy": {"no-referrer"}},
	NoIndex: true, // a signed-in app; leave it off for a host with public pages
}))
```

A product's JSON API answers in the family's shape ([docs/api-answers.md](docs/api-answers.md)),
with a request id and one access-log line per request:

```go
import "github.com/more-than-code/product-kit/server/httpx"

h := httpx.RequestID(httpx.AccessLog(logger, httpx.LogOptions{})(mux)) // RequestID is opt-in
httpx.WriteError(w, http.StatusNotFound, "not_found", nil)            // {"error":"not_found"}
```

`webui.Handler` serves `_app/immutable/` for a year, revalidates other files and the page,
answers 404 for a missing file under `_app/`, never serves a dot file, and answers every other
path with the page. Products pass their own policy headers; `Page` lets a product rewrite the page
per request (link previews, say).

`NoIndex` keeps a signed-in app out of search engines the way Google asks: `X-Robots-Tag: noindex`
on every answer, and a `/robots.txt` that lets crawlers in to read it. A `Disallow: /` beside the
noindex hides it, and the address can stay listed. `/sitemap.xml` is 404. The option replaces the
build's own `robots.txt` and `sitemap.xml`, so a product deletes those files, any handler of its own
for them and its own `X-Robots-Tag` on the pages. Search Console then reports the app's addresses as
"Excluded by 'noindex' tag", which is the wanted result. Routes the product answers itself (`/api`,
`/mcp`) do not get the header.

Naming: "web UI" is the generic name for every product's front end, the same across all
products; there is no separate console or app name.

A web app whose public pages live on another host than the app (the apex has
the landing, plans, privacy and terms pages, built as HTML; the app is on `app.`) serves both
hosts from one build:

```go
app := webui.Handler(build, webui.Options{Pages: []string{"200.html"}, Header: appHeaders, NoIndex: true})
toApp, err := webui.Redirect("https://app.example.com") // fixed origin, checked at start
site := webui.Handler(build, webui.Options{Pages: []string{"200.html"}, Prerendered: true,
	NotFound: toApp, Header: siteHeaders})

mux.Handle("/", app) // after /api, /mcp and the other app routes
root := webui.ByHost(map[string]http.Handler{"example.com": site, "www.example.com": site}, mux)
```

`Prerendered` serves `/privacy` from `privacy.html` or `privacy/index.html` and `/` from
`index.html`; without it those paths get the app's page, so `/` on the app host is the app.
`NotFound` replaces the fallback page, so on the apex every old app address answers 308
(`no-cache`, so it can be withdrawn) to the same path and query on the app host. Both handlers
name the app's fallback file in `Pages`, which keeps `200.html` from being served on the apex.
`ByHost` matches the request's host exactly, in lower case without its port: list every name of
the site (`www` too), because any host not listed (a preview address) gets the second handler.
The app host still serves a built page's file by its full name (`/privacy.html`); those pages are
public. Behind a CDN that
caches a server's answer only on `s-maxage` (Vercel), set `ImmutableCacheControl` to
`public, max-age=31536000, s-maxage=31536000, immutable` so the hashed files are kept at the edge.

`mcpkit` builds the `/mcp` handler behind the product's own guard. `Bind` adds the caller's
tools to that request's server; the product keeps its tools, instructions, guard and log format.

```go
import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/more-than-code/product-kit/server/mcpkit"
)

h := mcpkit.NewHandler(mcpkit.Options{
	Implementation: &sdk.Implementation{Name: "example", Title: "Example", Version: release},
	Instructions:   instructions,
	MaxBodyBytes:   28 << 20,                         // 0: the SDK default, 4 MiB
	Middleware:     []sdk.Middleware{openOutputSchemas}, // runs inside the call log
	Log: func(c mcpkit.Call) {                        // never arguments, results or headers
		if c.Slow { /* still running after 90 s */ }
		logf("mcp: method=%s tool=%s outcome=%s status=%d ms=%d", c.Method, c.Tool, c.Outcome, c.Status, c.Duration.Milliseconds())
	},
}, func(r *http.Request, s *sdk.Server) (mcpkit.Caller, bool) {
	g := grantOf(r.Context()) // set by the product's guard
	if g == nil {
		return mcpkit.Caller{}, false // no server: 400
	}
	addTools(s, g)
	return mcpkit.Caller{UserID: g.UserID, ClientID: g.ClientID}, true
})
mux.Handle("/mcp", guard(h)) // only on the MCP host: the SDK's localhost check is off
```

`mcpkit` brings `github.com/modelcontextprotocol/go-sdk` (v1.8.0 or newer, the products' pin) into
the module; a product that does not import `mcpkit` does not compile it.

`oauth/authserver` is the MCP host's OAuth server. The kit owns the protocol; the product owns
the data behind six `Store` methods, each one atomic step that receives hashes only. `R` is what a
grant reaches (some organizations and projects, say).

```go
import (
	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/oauth/authserver/authservertest"
)

as, err := authserver.New(authserver.Config[Reach]{
	Issuer: "https://mcp.example.com", ConsoleOrigin: "https://app.example.com", ResourceName: "Example",
	BaseScope: "console:read", OptionalScopes: []string{"console:write"},
	AccessPrefix: "ex_at_", RefreshPrefix: "ex_rt_", CodePrefix: "ex_ac_",
	Store: store,                                          // the product's tables and SQL
	Event: func(r *http.Request, e authserver.Event) {}, // audit: registered, issued, reused
})

mux.HandleFunc("GET "+authserver.PathResourceMetadata, as.ProtectedResourceMetadata)
mux.HandleFunc("GET "+authserver.PathResourceMetadata+authserver.PathResource, as.ProtectedResourceMetadata)
mux.HandleFunc("GET "+authserver.PathAuthServerMetadata, as.AuthServerMetadata)
mux.Handle("GET "+authserver.PathAuthorize, perIP(as.Authorize)) // rate limits stay in the product
mux.Handle("POST "+authserver.PathRegister, perIP(as.Register))
mux.Handle("POST "+authserver.PathToken, perIP(as.Token))

// Consent API: as.ParseAuthorize(ctx, query), then as.Approve(ctx, req, userID, ticked, reach)
// or as.ErrorRedirect(req, "access_denied", "").

// The /mcp guard: the kit parses and challenges; the product's Verify decides.
plain, ok := authserver.Bearer(r)
h, ok2 := as.AccessHash(plain)
if !ok || !ok2 || verify(h) == nil {
	as.SetChallenge(w, "invalid_token") // "" when no token was sent
	writeError(w, http.StatusUnauthorized, "sign in")
	return
}
```

A store that also implements `authserver.Revoker` (`RevokeToken`) gets RFC 7009 revocation:
mount `POST authserver.PathRevoke` on `as.Revoke`, behind the same per-address limit; the metadata
then lists `revocation_endpoint`.

A product that moves its own OAuth server onto the kit keeps its connected apps with five options,
each a no-op at its zero value:

```go
as, err := authserver.New(authserver.Config[struct{}]{
	// ... as above, with the product's own token prefixes ...
	Redirect:       redirect.AnyHTTPS,                                   // default redirect.Claude
	AcceptClientID: func(id string) bool { return token.WellFormed(id) }, // the old server's bare ids
	CodeTTL:        60 * time.Second,                                    // default 5 minutes, at most 10
	ClientNameMax:  64,                                                  // default 100 bytes
	Handoff:        storeRequestAndRedirect,                             // default: 302 to the consent page with the query
})
```

`Handoff` gets only a request `ParseAuthorize` accepted, writes the response (for example a stored
request and a 303 to the consent page with its id) and later passes the rebuilt `AuthRequest` to
`Approve`. New clients always get `ClientPrefix` ids.

A second server can protect something other than `/mcp` and issue one token that only files into the
product (another product's server gets an intake token for one project, say). It
needs its own `Issuer`, prefixes and `Store`, and that store must know only its own clients and codes:

```go
as, err := authserver.New(authserver.Config[Project]{
	Issuer: "https://api.example.com", ConsoleOrigin: "https://app.example.com", ResourceName: "Example intake",
	BaseScope:    "intake:write", // the one thing the token may do; no OptionalScopes
	AccessPrefix: "ex_ing_",      // no RefreshPrefix
	CodePrefix:   "ex_ingc_",
	Store:        intakeStore,       // must be a Revoker, so the client can disconnect
	Redirect:     redirect.AnyHTTPS, // the clients are web servers
	ResourcePath: "/api/intake",     // default PathResource, "/mcp"
	SingleToken:  true,
})
mux.HandleFunc("GET "+authserver.PathResourceMetadata+"/api/intake", as.ProtectedResourceMetadata)
```

With `SingleToken` a code issues one token under `AccessPrefix` that lasts until it is revoked. The
answer has no `refresh_token` and no `expires_in`, the `refresh_token` grant is refused
(`unsupported_grant_type`), and `Store.Rotate` is never called. A code used twice still revokes the
token it issued. `RedeemCode` gets a `NewPair` with a nil `RefreshHash` and lifetimes of 0: store
that token with no expiry and no refresh hash (NULL, not an empty value, which a unique index would
refuse the second time), and never prune it or its client while it is live. Tell the two forms
apart by `RefreshHash`; a pair with a lifetime of 0 has already expired.

`TokenTTL` gives that token a lifetime, for a client that works for months without a browser and
then signs in again (a command-line tool set up once on a person's computer, say). The answer gains
`expires_in`; there is still no refresh token. `RedeemCode` gets the lifetime as `AccessTTL`, still
with a nil `RefreshHash`: store the expiry, refuse the token in `Verify` after it, and keep reading
0 as no expiry. A store written before `TokenTTL` may ignore `AccessTTL`, and its tokens would then
never end, so run the contract with `Fixture.TokenExpires` before you set it. `oauth/connect` does
not renew and refuses a token that expires: leave `TokenTTL` at 0 on a server it connects to.
When such a token acts for a person, `Verify` must also check that person's current access on every
request. The suite does not cover that for a single token, so the product tests it itself.

In either mode a store may set `Result.Extra`, more fields for the token answer such as the name of
the connected project. A standard field's name is left out, in any letter case.

Every product runs the Store contract against its real store, on each database driver it
supports. Every `Fixture` field is required: `AccessLive` is the product's own `Verify`, so the
suite checks that revoking a grant stops its access tokens.

```go
func TestOAuthStoreContract(t *testing.T) {
	authservertest.Run(t, func(t *testing.T) authservertest.Fixture[Reach] {
		db := freshDB(t)
		return authservertest.Fixture[Reach]{Store: newStore(db), UserID: "usr_1", Reach: orgReach,
			RemoveAccess: func(t *testing.T) { removeMember(t, db) },
			AccessLive:   func(t *testing.T, h []byte) bool { return verifyHash(t, db, h) }}
	})
}
```

A store with one fixed scope sets `Fixture.Scopes`; one whose grants reach only the user's own
account sets `Fixture.NoReach` and leaves `RemoveAccess` out (the "lost access" subtest does
not run). The "revoke" subtest runs only when the store is a `Revoker`. `Run` calls the fixture
function once more, outside the subtests, to see which apply. The store of a `SingleToken` server
sets `Fixture.SingleToken`: the subtests about refresh tokens do not run, and one checks that the
token has no expiry and is not pruned. With `TokenTTL`, set `Fixture.TokenExpires` too: that one then
checks that the token ends with its lifetime.

`oauth/connect` is the other end: a product's server connects once to such a service, with an admin of
that service approving in the browser, and gets a token that lasts until either side ends it. The kit
owns the protocol and keeps the token out of the browser, errors and logs. The product owns one table
row, the routes, the page (web `connection`) and the check that the caller is an owner.

```go
import (
	"github.com/more-than-code/product-kit/server/oauth/connect"
	"github.com/more-than-code/product-kit/server/seal"
)

box, err := seal.Parse(os.Getenv("CONNECTION_TOKEN_KEY")) // "k1:" + openssl rand -base64 32
tracker, err := connect.New(connect.Config{
	Name: "example_tracker", Issuer: "https://api.example.com", // the service's origin, from settings
	ResourcePath: "/api/intake", Scope: "intake:write",         // as the service's authserver has them
	ClientName:  "Example App",                                 // on the service's approval page
	RedirectURL: "https://app.example.org/api/connections/tracker/callback",
	Fields:      []string{"project_name"},                      // extra answer fields to keep and show
	// Asked for once the service offers it; the approver may leave it out.
	OptionalScopes: []string{"intake:check"},
	Box:         box, Store: connectionStore,
})

// Every route below is owner-only; Start and Disconnect are POST, behind the write check. sessionID is the browser session's id or token hash.
to, err := tracker.Start(ctx, sessionID)                  // answer with it; the page then goes there
_, err = tracker.Callback(ctx, sessionID, r.URL.Query())  // then always redirect to the page: the code leaves the address bar
in, err := tracker.Status(ctx)                            // in.Status: disconnected, connected or ended; in.Fields; in.Scopes
revoked, err := tracker.Disconnect(ctx)                   // false: an admin can still revoke it at the service

// Calling the service.
tok, err := tracker.Token(ctx)                            // connect.ErrNotConnected: offer nothing
req.Header.Set("Authorization", "Bearer "+tok.Secret())
if res.StatusCode == http.StatusUnauthorized {
	err = tracker.MarkEnded(ctx, tok.ID)                  // a newer connection is left alone
}
```

- `Callback` answers `ErrState` (no such attempt: expired, used, replaced or another session's),
  `ErrDenied` or `ErrService`; each leaves an earlier connection as it was. A new connection replaces
  the earlier one and revokes its token. An attempt lasts 15 minutes.
- `Start` and `Disconnect` are `POST` routes behind the product's write check (`writecheck`), so another
  site can't trigger them. On the web `connection` panel that means `onconnect`, not `connectHref`.
- The session cookie must reach the callback, which arrives from another site: `SameSite=Lax`, not
  `Strict`. Log route patterns only: the callback's query holds a one-time code.
- `Disconnect` always deletes the stored copy, even when the service can't be reached.
- `Issuer` is https only (http on a loopback host for tests), and every endpoint in its metadata must
  be on that origin. The stored token is tied to `Name` and `Issuer`: change either and the connection
  reads as `ended`, so a token is never sent to another service.
- An answer whose token expires, lacks `Scope`, or has a scope outside `Scope` and `OptionalScopes` is
  refused and the token is revoked.
- Before using an optional scope, check that `in.Scopes` holds it. A connection made before the product
  asked for it does not have it: offer to connect again.
- The Store is six methods over one row. `oauth/connect/postgres_test.go` has a working table and store
  to start from. Run `connecttest.Run` against the real one, and use `connecttest.NewService` in route
  tests in place of the real service.
- A product whose key must not be on its server, because a key service holds it, sets `Lock` in place
  of `Box`: `Seal(ctx, secret, binding)` and `Open(ctx, sealed, binding)`. `Open` answers `seal.ErrOpen`
  for a value that will never open, and any other error when it can't tell. Run `connecttest.RunLock`
  on it. The kit gives each call 20 seconds, retries included.
- When the lock does not answer, `Start`, `Callback`, `Status` and `Token` return `ErrLock`: say "try
  again later", not "connect again". `Callback` then has used up its attempt, and the owner starts
  again. `Disconnect` still deletes the stored copy, with `revoked` false. `Status` and `Token` call
  the lock each time, so a lock that is slow or costs money keeps its own short memory.
- To change over from a `Box` to a `Lock`, set both: the `Lock` seals, and the `Box` opens what it sealed
  before. Then move the stored token: read the row, call `tracker.Reseal(ctx, connection)`, and write the
  result only where the row still has the same id and sealed token. After that, and 15 minutes for
  attempts begun before, leave out the `Box` and remove its key. Connecting again moves it too. Going
  back to the `Box` alone reads as `ended`. `Reseal` also moves the token to a new first key of a `Box`.

`seal` also suits any other token a product stores (a Google refresh token). The binding says
what the value belongs to, such as `"mail_connections/user:42"`, and a value copied to another row does
not open. To change the key, put the new one first and keep the old one
(`k2:<new>,k1:<old>`) until every value it sealed has been opened and sealed again. Losing the key
loses the values: the person connects again.

`password` and `session` are the first two packages of personal sign-in: accounts for individual
people, as opposed to an organization's sign-in.
The app keeps its routes, error codes, tables, and cookie name and lifetime.

```go
import (
	"github.com/more-than-code/product-kit/server/password"
	"github.com/more-than-code/product-kit/server/session"
)

stored, err := password.Hash(plain)  // ErrLength outside 10 to 1024 characters
ok := password.Verify(plain, stored) // stored may be "": still one scrypt, never true

sessions, err := session.New(session.Config{
	Store:  sessionStore,       // the product's table; it sees only the token's SHA-256
	Prefix: "ttk_",             // differs from every other bearer the app accepts
	Cookie: "__Host-app_session",
	Host:   browserHost,        // optional: the host a front end forwards
})

// on every request
s, err := sessions.Resolve(ctx, r) // nil: guest; session.ErrCrossSite: answer 403
// web sign-in, after the account checks
err = sessions.Start(ctx, w, r, userID, 30*24*time.Hour)
// mobile sign-in: return the token once
plain, err := sessions.Issue(ctx, userID, session.IssueOptions{Label: "iPhone", UserAgent: session.UserAgent(r), TTL: 90 * 24 * time.Hour})
// sign out, the devices list, sign out the other devices
err = sessions.End(ctx, w, s)
devices, err := sessions.List(ctx, s.UserID) // current: devices[i].ID == s.ID
n, err := sessions.RevokeOthers(ctx, s.UserID, s.ID)
```

`Resolve` reads `Authorization: Bearer` first and the cookie only when there is no Authorization
header at all, so an MCP or API token is never taken for a session, and it refuses the cookie on
an unsafe request another site started. `Verify` reads the hashes Node's `crypto.scrypt` wrote, so
existing passwords carry over. `Start` sets the cookie with `signin.SetCookie`; an app that needs
other cookie attributes calls `Issue` and sets its own. A token is the prefix and 43 base64url
characters, as `token.New` mints it; any other shape is a guest before the lookup, so tests seed
sessions with `token.New(prefix)`, not a hand-written value. An `Origin` of the app's own host
passes the cross-site check only over https (or loopback to loopback); a deployment on plain http
lists its origin in `Config.Origins`. The store passes `sessiontest.Run`:

```go
func TestSessionStoreContract(t *testing.T) {
	sessiontest.Run(t, func(t *testing.T) sessiontest.Fixture {
		db := freshDB(t) // with two users
		return sessiontest.Fixture{Store: newSessionStore(db), UserID: "1", OtherUserID: "2"}
	})
}
```

`account` holds the rules of personal sign-in; the app calls a flow from its own route, turns a
refusal into its own code and status, sends the mail and opens the session.

```go
limiter, err := account.NewLimiter(limitStore, saltFromConfig, nil) // the salt is a secret, 16 bytes or more
accounts, err := account.New(account.Config{
	Store:      accountStore, // the product's users, links and sessions; passes accounttest.Run
	Limiter:    limiter,
	LinkPrefix: "tte_",       // differs from the session prefix
})

// POST /api/login
userID, err := accounts.SignIn(ctx, body.Email, body.Password, clientIP)
var limited *account.RateLimited
switch {
case errors.As(err, &limited): // 429, Retry-After: limited.RetryAfter
case errors.Is(err, account.ErrInvalidCredentials): // 401: no account and wrong password alike
case errors.Is(err, account.ErrEmailUnverified):    // 403: only after the password matched
case err != nil: // ErrInvalid is a 400; anything that is not a Refusal is a 500
default:
	err = sessions.Start(ctx, w, r, userID, 30*24*time.Hour)
}

// POST /api/register, after the app's own checks (the age box, that mail can be sent)
reg, err := accounts.Register(ctx, body.Email, body.Password, body.Name, clientIP)
if err == nil && reg.Mail != nil { /* send reg.Mail.Token in a link to the app's verify page, now */ }

// or, when the sign-up page asks for no password (the web SignUpCard)
reg, err = accounts.RegisterWithoutPassword(ctx, body.Email, body.Name, clientIP)

// POST /api/register/inspect: whose link it is, for the page to show; the link stays usable
email, err := accounts.InspectVerify(ctx, body.Token, clientIP)

// POST /api/register/confirm: the page the sign-up link opens asks for a password
done, err := accounts.ConfirmRegistration(ctx, body.Token, body.Password, clientIP)
if err == nil { err = sessions.Start(ctx, w, r, done.UserID, 30*24*time.Hour) }

// POST /api/account/email/confirm, signed in: the user id comes from the session
done, err = accounts.ConfirmEmailChange(ctx, current.UserID, current.ID, body.Token, clientIP)
if err == nil { /* mail done.NoticeTo, the old address, that the change is done */ }

// POST /api/password/forgot: the same answer whatever the address, the work after it
later, err := accounts.Forgot(ctx, body.Email, clientIP)
if err == nil {
	writeOK(w)
	go func() { if mail, err := later(context.WithoutCancel(ctx)); err == nil && mail != nil { send(mail) } }()
}
// the mail has mail.Ways, how the account signs in: "The reset mail" below

// Google, after signin/google checked the ID token
res, err := accounts.SignInWithIdentity(ctx, identity, ageBoxTicked)

// POST /api/account/deletion: the user id comes from the session, never from the body
email, err := accounts.ConfirmOwner(ctx, current.UserID, body.CurrentPassword, body.ConfirmEmail)
if err == nil { /* schedule the deletion, then mail its date to email */ }
```

**The reset mail.** Someone who signs in with Google and asks for a reset reads "your password stays as it is" as
their address being refused. So `MailReset` says in `Ways` how the account signs in (from `server/v0.68.0`), and the mail
names it. Only the mail does: the page's answer stays the same for every address.

| `mail.Ways` | The mail says, beside the link |
|---|---|
| `Password` true | Choose a new password. The old one works until then |
| `Password` false, some `Providers` | This account has no password yet. You sign in with Google or GitHub. Open the link to add a password as well |
| `Password` false, no `Providers` | Choose a password |
| nil: it could not be read | The product's usual reset text |

`ConfirmOwner` asks an account with a password for it, also when the account signs in with Google
as well; only an account without a password types its own address. The typed address stops an
accident, not someone at an open session, so give the deletion a waiting period and mail the
address it returns. The page asks for the one the account needs (whether it has a password).

A sign-up link (`MailVerify`, first or resent) goes to a page with a password field, and the
password typed there becomes the account's: the one given at registration is not kept. Label it
"Choose your password" and do not ask for the earlier one. `ConfirmLink` also takes a sign-up link,
but then the account has no password until a reset link sets one.

So a sign-up page need not ask for a password at all: `RegisterWithoutPassword` takes the address and
the name. An account made this way has no password until the link is confirmed, and signing in answers
`ErrInvalidCredentials`; one that `Register` made earlier keeps its password until then. With `SkipVerification` no link follows, so it refuses with
`ErrWeakPassword`: call `Register` with a password there. Its links are stored with an empty
`Pending.PasswordHash`; keep `Pending` when that is empty (only a nil `Pending` means no
registration), and set `WithoutPassword: true` in the contract test's `Fixture` to check it.

A change-of-email link (`MailChangeEmail`) goes to a page that posts to a signed-in route calling
`ConfirmEmailChange`. When nobody is signed in, send the person to sign in with their current address
and back to the page, keeping the token out of logs and other sites' referrers. On `ErrWrongAccount`
say that another account asked for the change, without naming its address; the link still works.
The change signs the account's other devices out. The old address gets two mails: one when the change
is asked for (`EmailChangeRequest.NoticeTo`) and one when it is done (`Confirmed.NoticeTo`), which says
how to reach support, since a reset asked for with the old address no longer finds the account.
Skip the mail when `NoticeTo` is empty: the account had no address before.

The emailed link opens a page of the app, and the page posts the token to the route that calls
`ConfirmRegistration`, `ConfirmLink`, `ConfirmEmailChange` or `Reset`, so a mail scanner that opens
the link does not use it up. Never log a `Mail.Token`. The client IP is the address the app trusts (its front end's header, not a
client-supplied one). `SkipVerification` is for local development and tests only. The store must
delete from the session table in the same transaction as the step that signs devices out; its
contract test takes both stores:

```go
func TestAccountStoreContract(t *testing.T) {
	accounttest.Run(t, func(t *testing.T) accounttest.Fixture {
		db := freshDB(t)
		return accounttest.Fixture{Store: newAccountStore(db), Sessions: newSessionStore(db), Limits: newLimitStore(db)}
	})
}
```

#### Limits on mail

A robot must not use up what the product's mail provider sends in a day, so every mail this package causes is
limited without a setting. The defaults are sized for a plan of 100 mails a day: the three totals come to 90
mails at most, and `limits.Mailer` adds 10. Notices of `MethodNoticeDay`, the mail after `ConfirmOwner` and the
product's own mails come on top, so a product with many of those lowers a total or takes a larger plan. A day
is a UTC day, as at Resend.

| Rule in `account.Limits` | Counts | Default |
|---|---|---|
| `SignUpMails` | sign-ups and "send again", the whole product | 40 a day |
| `ResetMails` | password resets, the whole product | 20 a day |
| `ChangeMails` | changes of address and added sign-in methods, the whole product; a change of address or an added address sends up to three mails | 10 a day |
| `SignUpHour`, `SignUpDay` | sign-ups and "send again" together, per client address | 10 an hour, 30 a day |
| `ForgotIP`, `ForgotDay` | resets, per client address | 3 an hour, 5 a day |
| `SignUpEmailDay`, `ForgotEmailDay`, `TakenEmailDay` | mails to one address: sign-up, reset, "you have an account" or "this address is taken" | 5, 6 and 3 a day |
| `ChangeDay` | one person's part of `ChangeMails` | 4 a day |
| `ConfirmOwnerDay` | `ConfirmOwner`, per person | 10 a day |
| `MethodNoticeDay` | notices to one person that a method was removed, or joined at a sign-in | 6 a day |

Set only what differs. The rest of a rule, and every other rule, keeps its default:

```go
accounts, err := account.New(account.Config{
	// ...
	Limits: account.Limits{SignUpMails: account.Rule{Limit: 500}, SignUpDay: account.Rule{Limit: 10}},
	OnFull: func(r account.Rule, wait time.Duration) { /* tell the operators: once a window, in each process */ },
})
```

- A total counts requests before the address is looked up, so what a caller sees says nothing about an
  account. When it is full, every address gets the same `*RateLimited` with `Everyone` set: answer 429, and
  say "Too many sign-ups right now", not "too many tries". Nothing is stored or hashed then.
- Over one address's own limit the answer stays the same and nothing is mailed.
- A change that would send a security notice is refused before it happens when there is no room for the notice, so
  nobody can use the day up to silence it. Removing a sign-in method is never refused.
- A robot with several client addresses can still use up the day's sign-ups or resets, and one with a few
  accounts the day's changes. Each total closes alone: the others, and the product's own mails, go on.
- Raise the limits in test suites that make many accounts, and before a launch.

The product's own mails, such as alerts, get a share of their own from `mail.Limit`. What does not fit is refused
with `mail.ErrLimited`, for the product to log or to send the next day:

```go
limiter, err := ratelimit.New(limitStore, nil)
alerts, err := mail.Limit(sender, limiter, ratelimit.Rule{Kind: "alert-mails", Window: 24 * time.Hour, Limit: 20})
```

Send the mails of `account` with the plain `Sender`: they were counted before the change was made.

#### Asking for a person on a busy day

The totals stop a robot, and with it everybody who comes after it that day. With `HumanCheck` set, sign-up,
"send again" and the reset form ask for Cloudflare Turnstile once a day is busy, so people still get in. Before
that nobody sees a check. Unset, which is the default, never asks.

| Rule in `account.Limits` | Requests that get by without a check | Default |
|---|---|---|
| `SignUpUnchecked` | sign-ups and "send again", the whole product | 20 a day |
| `SignUpUncheckedIP` | the same, per client address: past it only that address is asked | 5 a day |
| `ResetUnchecked` | password resets, the whole product | 10 a day |
| `ResetUncheckedIP` | the same, per client address | 3 a day |

```go
var check humancheck.Checker // nil: off
if cfg.TurnstileSecret != "" {
	check, err = humancheck.NewTurnstile(cfg.TurnstileSecret, "app.example.com") // the host the page is on
}
accounts, err := account.New(account.Config{ /* ... */ HumanCheck: check})

// in the routes of sign-up, "send again" and forgot password
ctx := account.WithHumanToken(r.Context(), body.HumanToken) // "" when the page sent none
later, err := accounts.Forgot(ctx, body.Email, clientIP)
```

| Refusal | Answer | The page |
|---|---|---|
| `ErrHumanCheckNeeded` | 403 `human_check_needed` | shows the check, then sends the form again with its token |
| `ErrHumanCheckFailed` | 403 `human_check_failed` | shows a new one: a token works once, for five minutes |
| `ErrHumanCheckUnavailable` | 503 `human_check_unavailable` | points to the other ways in, or tomorrow |

- The product makes a Turnstile widget in Cloudflare (mode Managed, its own host names), keeps the secret key on the
  server and gives the page the site key. The page gives the widget the action `account.HumanSignUp` or `HumanReset`.
- A Content-Security-Policy needs `https://challenges.cloudflare.com` in `script-src` and `frame-src`.
- When the check shows, Cloudflare sees the visitor's address and browser, so the privacy policy names it. The
  server sends Cloudflare the token and the key only, never the visitor's address or what they typed.
- When Cloudflare cannot be asked, the request is refused and a warning is logged, with neither the token nor the
  key. A wrong secret key shows there too.
- It asks after so many requests, not mails, and before the address is looked up, so the answer says nothing about
  an account. Every limit above still holds after a passed check, so on a day whose total is full a person is asked
  first and refused after.
- Each `Unchecked` rule stays under its total (`SignUpMails`, `ResetMails`), or a passed check would let nobody in:
  `account.New` refuses the rest. A product that lowers a total lowers it too.
- Cloudflare's free plan does not serve Turnstile in mainland China.
- For a form of the product's own, call `check.Check(ctx, "contact", token)`. Tests take
  `humanchecktest.Passes()`, `Fails()` or `Unavailable()`; nothing passes with Cloudflare's own test keys, which
  answer for another host.

#### Telling the owner of a taken address

A sign-up page that shows every address the same answer leaves someone who forgot their account waiting for a
mail. `RegisterLater` answers first and does the rest after it, as `Forgot` does. With `TellOwner` set it, and
`ResendVerification`, return a `MailAlreadyRegistered` for a confirmed account:

```go
later, err := accounts.RegisterLater(ctx, body.Email, body.Name, clientIP) // refuses only for limits or a bad address
// answer, then:
m, err := later(context.WithoutCancel(ctx))
switch {
case err != nil || m == nil:
case m.Kind == account.MailAlreadyRegistered: // no token; m.Ways has the providers, and whether there is a password
case m.Kind == account.MailVerify: // the link, as from Register
}
```

Write that mail's text before setting `TellOwner`: code that treats every mail as a sign-up link would send one
without a token.

`signin/google` runs the Google handshake and hands the proven identity to `account`:

```go
handshake, err := google.New(google.Config{
	ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret,
	RedirectURL: origin + "/api/auth/callback/google", // as registered in Google Cloud
	Key:    cfg.StateKey,                              // a secret, 32 bytes or more
	Cookie: "__Host-app_google",
})

// GET /api/auth/google/start
to, err := handshake.Start(ctx, w, google.StartOptions{Next: q.Get("next"), Data: ageNote})
http.Redirect(w, r, to, http.StatusFound)

// GET /api/auth/callback/google
res, err := handshake.Callback(ctx, w, r) // google.ErrState, ErrDenied, ErrExchange, ErrToken, ErrNonce, ErrUnavailable
if err != nil { /* redirect to the sign-in page with the app's own code */ }
if account.IsAdd(res.Data) { /* a signed-in person adds Google: "Sign-in methods" below */ }
in, err := accounts.SignInWithIdentity(ctx, res.Identity, res.Data == ageNote)
if errors.Is(err, account.ErrSignInFirst) { /* back to the sign-in page, with refusal="sign_in_first" */ }
if in.NoticeTo != "" { /* mail that address: Google can now sign in to the account */ }
// then sessions.Start(...) and a redirect to res.Next
```

**When an outside sign-in joins an account that exists.** The provider's number for the person decides,
never the address. For a number not seen before, the provider must have verified the address, and then:

| An account with that address | Answer |
|---|---|
| None | A new one, if the product allows it (`allowCreate`) |
| One that never proved the address | Taken over: its password, sessions and links go |
| One that proved it, and the provider runs the mailbox (`Identity.HostsMailbox`) | Joined, and `NoticeTo` is told |
| One that proved it, any other mailbox | `ErrSignInFirst`: nothing is stored. The person signs in as before and adds it on the Sign-in methods page |

Google runs a mailbox when the address ends in `@gmail.com`, or is verified and the ID token names a Workspace
domain (`hd`): [Google's own rule](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token).
`signin/google` fills it in. A product that makes an `Identity` itself leaves `HostsMailbox` false unless it
checked the same. Accounts are never merged.

**Sign-in methods.** A signed-in person sees the ways in to their account, adds one and removes one (the page is
the web `SignInMethodsCard`). A change needs a proof: the password, or a session at most 10 minutes old.

```go
// GET /api/account/methods
m, err := accounts.Methods(ctx, current.UserID, current.CreatedAt) // the JSON the web card takes

// POST /api/account/methods/google, on the session and the write check: prove, then start the handshake
err := accounts.ProveOwner(ctx, current.UserID, account.Proof{SignedInAt: current.CreatedAt, Password: body.Password})
to, err := handshake.Start(ctx, w, google.StartOptions{Next: "/settings/sign-in", Data: account.AddData(current.UserID)})
// answer {"url": to}; the page sends the browser there

// in the callback, before SignInWithIdentity. userID is "" when nobody is signed in any more
if account.IsAdd(res.Data) {
	notice, err := accounts.AddIdentity(ctx, userID, res.Data, res.Identity)
	// a Refusal goes back to the page as its code; notice, when not "", is the address to mail
	return
}

// DELETE /api/account/methods/google: takes the proof itself, and signs the other devices out
notice, err := accounts.RemoveIdentity(ctx, current.UserID, "google", current.ID,
	account.Proof{SignedInAt: current.CreatedAt, Password: body.Password})
```

- An add never goes on to `SignInWithIdentity`, also when `AddIdentity` refuses it: that would sign the
  person in to another account. It opens no session.
- An account whose address is not confirmed yet gets no new way in (`ErrEmailUnverified`): confirm it first.
- `SignedInAt` is when the person signed in. A product that swaps an old session for a new one without asking
  passes the first one's time.
- The provider's address need not be the account's. The account's own address never follows the provider's.
- The last way in stays (`ErrLastMethod`). A password counts as one; it is changed, not removed.
- Mail `notice` after every add and removal, and `NoticeTo` after a join, with how to reach support.
- A phone app posts the provider's token with the password: call `ProveOwner`, check the token, then
  `AddIdentity` with `account.AddData(current.UserID)`.
- The store keeps a `Label` with each identity (the Google address, the GitHub login): one nullable text column.
  `UnlinkIdentity` and `LinkIdentity` lock the account's row before they decide; `accounttest.Run` checks the races.

**A second address, with a password.** A person who signs in with Google, GitHub or Apple and has no password can
add an address that no account has, their work address say, and sign in with it and a password too. The account's
own address never changes by it: the product goes on writing there and finds the person by it, for invitations as
well. The added one only signs in, and gets the reset link when "forgot password" is asked with it.

```go
// POST /api/account/methods/email, on the session and the write check
req, err := accounts.AddEmailSignIn(ctx, current.UserID, body.Email,
	account.Proof{SignedInAt: current.CreatedAt, Password: body.Password})
// a Refusal: proof_needed, invalid, has_password, or *RateLimited; none says whether the address is taken
// answer the same for every address, and mail req.NoticeTo unless it is "": someone asked to add an address
m, err := req.Later(context.WithoutCancel(ctx))
switch {
case err != nil || m == nil:
case m.Kind == account.MailAddEmail:     // the link; its page asks for a password
case m.Kind == account.MailAddressTaken: // no token: "you have an account already", with m.Ways
case m.Kind == account.MailReset:        // they typed the account's own address: the usual reset link
}

// the link's page, for the signed-in person (signed out: sign in and come back)
email, err := accounts.InspectEmailSignIn(ctx, current.UserID, token, clientIP) // "for you@work.example"
done, err := accounts.ConfirmEmailSignIn(ctx, current.UserID, current.ID, body.Token, body.Password, clientIP)
if done != nil { /* mail done.NoticeTo that it is done, also when err is set */ }
```

- An address that another account has is refused, and accounts are never merged. The page answers the same for every
  address: only a mail to a taken one says so, to its owner.
- The link works only for the account that asked. It opens a page of its own: `ConfirmEmailChange` refuses it, so it
  cannot move the account's address. Finishing signs the other devices out.
- The password is the account's: it signs in with either address. An account that has one gets `ErrHasPassword`.
- `Methods` returns the address as `added_email`, not among the providers. `RemoveIdentity` with
  `account.EmailProvider` takes it off again; the password stays. It still signs in with the account's own address,
  and the account cannot add another address after that (`ErrHasPassword`). So the mail to `NoticeTo` tells a person who
  did not do this to remove the address and to reset the password.
- It is stored with the other identities: provider `email`, the address as subject and label. No new table or
  `Store` method. A table that allows only some providers must allow `email` first. A page or a mail of the product's
  own that lists identities skips that provider. Set `EmailSignIn: true` in the contract test's `Fixture`.
- The link has the purpose `change_email`. A product that shows a waiting change of address from its link table
  shows an address waiting to be added there too.
- From then on every flow counts the address as taken: sign-up, a change of address, and a new outside sign-in with
  it, which joins that account or answers `ErrSignInFirst`, as in the table above.

To connect a Google API on the person's behalf (a read-only Gmail connection, say), make a second
handshake with its own callback and cookie, and set `Scopes` and `Offline`:

```go
connect, err := google.New(google.Config{ /* as above, with */
	RedirectURL: origin + "/api/connections/gmail/callback", Cookie: "__Host-app_gmail",
	Scopes: []string{"https://www.googleapis.com/auth/gmail.readonly"}, Offline: true,
})
res, err := connect.Callback(ctx, w, r) // also google.ErrScope when a scope was unticked
// res.Token.RefreshToken: keep it encrypted; connect.Refresh(ctx, rt) for an access token,
// connect.Revoke(ctx, rt) when the person disconnects.
```

The connect callback runs only for a signed-in person, on the product's own session: it attaches the
token to that user (carry the user id in the signed `Data` and compare it in the callback),
never to `res.Identity`, because the person may pick another Google account there, and it never passes
`res.Identity` to `SignInWithIdentity`. Check that `res.Token.RefreshToken` is set before counting the
connection as made. `Refresh` answers `ErrRefresh` only when Google refuses the refresh token (drop the
connection); `ErrUnavailable` is a passing failure (keep it and try again).

A product's own iPhone and Android apps get an ID token from Google's SDK with no redirect and post
it to the API. `Verifier` checks it; it needs no client secret, key or cookie:

```go
apps, err := google.NewVerifier(google.VerifierConfig{
	ClientID:     webClientID, // the token's audience: the apps pass it to the SDK as the server client id
	AppClientIDs: []string{iosClientID, androidClientID}, // who may ask for one (azp)
})
id, err := apps.Verify(ctx, idToken) // google.ErrToken (401) or google.ErrUnavailable (503)
in, err := accounts.SignInWithIdentity(ctx, id, ageConfirmed) // the same rules and account as on the web
```

A token issued to any client outside `AppClientIDs` is refused, even one of the same Google project.
There is no nonce check, so a token works for whoever holds it until it expires: take it only over
HTTPS in a request body, never log it, and rate limit the route per address.

`Callback` does not refuse an unverified address: it reports `EmailVerified`, and
`SignInWithIdentity` refuses to create or join an account on it. The state cookie is cleared by every
callback, so a replayed callback URL fails with `ErrState`.

`mail` sends the mail an `account` flow hands back. The product writes the subject and the
text (and their translations), and builds the link around `Mail.Token`:

```go
sender, err := mail.NewResend(mail.Config{
	APIKey: cfg.ResendAPIKey, From: cfg.EmailFrom, ReplyTo: cfg.EmailReplyTo,
})
mailOn := err == nil // mail.ErrNotConfigured: refuse register and forgot before calling account

// after accounts.Forgot answered: the same answer whatever the address
go func() {
	ctx := context.WithoutCancel(ctx)
	m, err := later(ctx)
	if err != nil || m == nil {
		return
	}
	subject, text, html := resetCopy(locale, origin+"/reset-password#t="+m.Token) // the product's own text
	if err := sender.Send(ctx, mail.Message{To: m.To, Subject: subject, Text: text, HTML: html}); err != nil {
		log.Warn("reset mail not sent", "err", err) // the error holds the status only, never the address
	}
}()
```

`Send` does not retry, since a second try can deliver a second link. Tests use
`mailtest.Recorder`, which keeps each message so a test can read the link from it.

#### Branded mails

`mail.Layout` puts every mail of a product in one look: logo and name, a card with the title, text, a button
and its address again as text, and a footer that says who sent it and to whom. The product gives its brand
once, and then only words:

```go
layout, err := mail.NewLayout(mail.Brand{ // once, at startup: a wrong brand stops the server
	Name: "Acme", LogoURL: "https://acme.example/brand/icon-192.png", // a square PNG, not SVG
	SiteURL: "https://acme.example", Support: "support@acme.example",
	Light: mail.Colors{Page: "#eef1f6", Card: "#ffffff", Quiet: "#f4f6fa", Text: "#181d26", Muted: "#475060",
		Border: "#d3d9e3", Primary: "#2f509c", OnPrimary: "#ffffff", Bad: "#a3231f", Warning: "#7d5200"},
	Dark: mail.Colors{ /* the same names */ },
})

msg, err := layout.Message(mail.Content{
	To: m.To, Lang: "zh-CN", // the page's language; "" is English
	Subject: subject, Text: []string{body},
	Button: mail.Link{Label: button, URL: origin + "/reset#" + m.Token},
	Quiet:  ignore, // "If this was not you, ..."
})
err = sender.Send(ctx, msg)
```

- `Subject` is also the title in the mail. `Rows` list problems, each with a `Level` (`LevelBad`,
  `LevelWarning`) that only colours its edge, so its `Title` must say what is wrong. `Reason` and `OptOut` say why
  the person gets the mail and where to turn it off.
- `NewLayout` refuses colours that do not read: 4.5 to 1 for text and links on each background, 3 to 1 for the
  edge of a row with a level, in both sets.
- Every value is plain text. The layout escapes it and puts it on one line, so a name that a person typed adds no
  markup and no line of its own. A mail app can still make a link of a typed `evil.example`, so leave out names that a
  stranger chose.
- A link must be a whole `http` or `https` address; anything else is `mail.ErrInvalid`.
- The layout's own words ("Button not working? Open this link:" and "Sent by ... to ...") are in English, Simplified
  and Traditional Chinese, and in English for any other language.
- The mail holds no script, web font or tracking picture, and loads only the logo. A few mail apps ignore the dark
  colours and show the light ones, or recolour the mail themselves. Send yourself one mail of each kind before the
  first release that uses it.

`release` reads the product's release notes, kept in one changelog format in every product, for
its What's new page, its MCP `whats_new` tool and its MCP instructions. The product keeps its own
notes, its `whats_new` answer shape and where a person's "seen" release is stored.

```go
//go:embed CHANGELOG.md
var changelog string

var releases = must(release.Parse(changelog)) // a test fails on a malformed file

latest, _ := release.Latest(releases)
instructions := fmt.Sprintf("... Server v%s (%s). New in this release: %s. Call whats_new for the full list.",
	latest.Version, latest.Date, release.Highlights(latest, 3))

// Notes in several languages: CHANGELOG.md, CHANGELOG.ja.md, ... must list the same releases.
byLang, err := release.ParseSet(map[string]string{"en": en, "ja": ja}, "en")

// The "new release" dot: seen is the version the person last opened ("" for never).
dot := release.IsUnseen(seen, releases)
```

The format: an optional `# ` title and prose, then releases newest first. Each starts with
`## vX.Y.Z — YYYY-MM-DD` (stored as `X.Y.Z`) or `## name — YYYY-MM-DD` for a product that names
its releases (`release-2026-12-06c`), and `## Unreleased` may come first, with no date. Under each,
one `- ` line per change; inline `` `code` `` is the only markup and stays in the text. Dates
never go up, versions go strictly down, and a release has at least one change. `Anchor(version)`
is the page's id for a release (`v0.2.56`, `release-2026-12-06c`, `unreleased`).

`usage/price` prices AI calls in whole micro-USD (a millionth of a dollar), rounded up so a call
that used anything never costs 0. The kit's `Claude()` rows are Anthropic's first-party list prices,
checked against Anthropic's pricing page on the date in its comment; a price change is a new row
with a `From` date and a kit patch release. A product adds its own rows (speech, transcription, or
a Claude price it cannot wait for), and its rows for a model replace the kit's. Token counts are in
Anthropic's terms: `Input` is the uncached input only, and cache reads and writes are counted apart,
each at its own rate. Price each model call on its own: Claude Haiku 5.5's long-prompt prices apply
per request.

```go
import "github.com/more-than-code/product-kit/server/usage/price"

var prices = must(price.New(price.Claude(), []price.Row{
	{Model: "gpt-4o-mini-tts", Unit: price.UnitChars, PerThousandChars: 0.0167},
	{Model: "whisper-1", Unit: price.UnitMinutes, PerMinute: 0.006},
}))

c := price.Counts{Input: u.InputTokens, CacheRead: u.CacheReadTokens, CacheWrite5m: w5m, Output: u.OutputTokens}

// Reports: a model the table lacks is shown as unpriced.
micro, priced := prices.Cost(model, c, at)

// Allowances: a model the table lacks never counts as free.
micro, used, exact := prices.Meter(model, c, at)
if !exact {
	slog.Warn("usage: no price for model", "model", model, "charged_as", used.Model)
}
```

`usage` meters what each account's AI calls cost and checks the allowance before the next call.
The product implements `Store` on its own usage table (the kit ships no
schema; a table whose input column includes cache reads and writes stores their sum there), keeps
its plans, limits and HTTP answers, and shows amounts as it likes (credits, percent).

```go
import "github.com/more-than-code/product-kit/server/usage"

meter := &usage.Meter{Store: usageStore, Prices: prices}
acct := usage.Account{ID: userID, Plan: plan, Anchor: billingAnchor, CountedFrom: countedFrom}

// Before an AI call.
d, err := meter.Check(ctx, acct, usage.Limits{Allowance: planMicroUSD, Breaker: plan == "free", DayBudget: freeDayMicroUSD})
switch {
case err != nil: // 500
case d.Verdict == usage.AllowanceUsed: // the product's 402 body, with d.ResetsAt
case d.Verdict == usage.Busy: // 429 with Retry-After: d.RetryAfter
}

// After a chat turn: one row per model call, Stop and the deadline included.
out := agent.Run(turnCtx, model, tools, w, agent.Options{})
meter.RecordTurn(turnCtx, usage.Row{Account: userID, Plan: plan, Model: modelID, Action: "chat_turn", RunKey: requestID}, out)

// Speech and transcription.
meter.Record(ctx, usage.Row{Account: userID, Plan: plan, Surface: usage.SurfaceTTS, Model: "gpt-4o-mini-tts", Counts: price.Counts{Chars: n}})
```

`skillstore` lets a product change a skill or system prompt by moving a pin in its own
database, without a release. The product keeps the two tables (sample schema in the package
doc), which skills it stores, its own layer appended after the skill's text, and how its
operator pins:

```go
import "github.com/more-than-code/product-kit/server/skillstore"

embedded, _ := skillstore.NewVersion("release-notes", "embedded", "", notesPrompt, nil) // today's in-code copy
skills := &skillstore.Loader{Store: pgSkillStore, Embedded: map[string]skillstore.Version{"release-notes": embedded}}

// Per request: the pinned version (hash checked, cached a minute), else the embedded copy.
s, err := skills.Get(ctx, "release-notes") // s.Live, s.Version, s.Fallback ("no_pin", "store_error", "hash_mismatch")
system := s.Content + "\n\n" + productLayer // the product's private layer goes after the skill's text

// Operator script: store a registry version, then pin it. Rollback is Pin of the older version.
v, err := skillstore.FromRegistry(lockJSON, "release-notes", commit, files) // files fetched at the same commit
err = pgSkillStore.Put(ctx, v)
err = pgSkillStore.Pin(ctx, "release-notes", v.Version)
```

A product's Store passes `skillstoretest.Run(t, newStore)` against its own Postgres.

`approval` holds a write an assistant asked for until the person approves it in the product's web
UI. The product lists its write tools once and holds what the person's settings say:

```go
import "github.com/more-than-code/product-kit/server/approval"

var gate = approval.Gate{
	Gated:    map[string]approval.Kind{"create_note": approval.Creates, "update_note": approval.Edits, "delete_note": approval.Deletes},
	NotGated: map[string]string{"send_message": "Changes no record: what the agent proposes waits on its own card."},
}

changes := &approval.Service[pgx.Tx]{
	Store: pgChanges, // the product's table
	Apply: func(ctx context.Context, tx pgx.Tx, c approval.Change) (json.RawMessage, error) {
		return runTool(ctx, tx, c) // the tool's own code and checks; *approval.Refusal when it refuses
	},
	Event: func(e approval.Event) {}, // audit: held, approved, declined, failed; no arguments or result
}

// In the MCP server, once the arguments are parsed:
settings := approval.Merge(stored) // the person's saved choices over the defaults: edits and deletes wait
if kind, held := gate.Decide(settings, tool, readOnly, args); held {
	c, _, err := changes.Hold(ctx, approval.NewChange{UserID: user, Requester: who, Tool: tool, Kind: kind, Args: args})
	// Answer an error result: approval.CodeApprovalRequired, c.ID, the approve link, c.ExpiresAt.
}
```

Every product answers assistants with the same error code, `approval.CodeApprovalRequired`, and names
the tool that reads the outcome `approval.ToolGetChange`; use the constants, never your own string. The
rest of the answer's JSON is the product's.

A change is `pending`, then `approved` (saved), `declined`, or `failed` (approved, but the product's
code refused it, so nothing was saved). `Change.State(now)` also says `expired`, which is computed and
never stored. `Approve` runs `Apply` inside the transaction that writes the status, so a crash leaves
the change pending and unsaved, never half done. That holds only while `Apply` writes nothing except
through its transaction: do file, mail and model work after `Approve` returns.

`Store.Decide` with pgx, which works through a transaction pooler:

```go
func (s *store) Decide(ctx context.Context, userID, id string,
	fn func(context.Context, pgx.Tx, approval.Change) (approval.Decision, error)) (approval.Change, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return approval.Change{}, err
	}
	defer tx.Rollback(ctx) // nothing after Commit; runs on a panic too
	c, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM pending_changes WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Change{}, approval.ErrNotFound
	}
	if err != nil {
		return approval.Change{}, err
	}
	sp, err := tx.Begin(ctx) // a savepoint
	if err != nil {
		return approval.Change{}, err
	}
	d, err := fn(ctx, sp, c)
	if err != nil {
		return approval.Change{}, err
	}
	if d.Undo {
		err = sp.Rollback(ctx)
	} else {
		err = sp.Commit(ctx)
	}
	if err != nil {
		return approval.Change{}, err
	}
	c, err = scan(tx.QueryRow(ctx, `UPDATE pending_changes SET status = $3, result = $4, decided_at = $5
		WHERE id = $1 AND user_id = $2 RETURNING `+columns, id, userID, string(d.Status), d.Result, d.At))
	if err != nil {
		return approval.Change{}, err
	}
	return c, tx.Commit(ctx)
}
```

`Hold` needs a lock per user (the user's row `FOR UPDATE`, or an advisory transaction lock), so that
calls at the same moment cannot store one call twice or pass the limit. The whole store and its table
are in `server/approval/approvaltest/approvaltest_test.go`, which runs the suite on Postgres. A
product's Store passes `approvaltest.Run(t, harness)` against its own database, and its write tools pass
`for _, p := range gate.Check(tools) { t.Error(p) }`.

**A choice for each connected app.** `Settings` is one answer for every app. With `Choices` the person
says, for each app and each area of the product, whether its changes ask first or save without asking:

```go
var gate = approval.Gate{
	Gated: map[string]approval.Kind{"create_note": approval.Creates, "update_note": approval.Edits, "publish_page": approval.Edits, "delete_note": approval.Deletes},
	Area:   map[string]string{"update_note": "library"},            // every edit tool's area; the product's own keys
	Always: map[string]string{"publish_page": "Other people see it."}, // waits whatever the person chose
}

// Allow on the connect screen. offered: the areas this app may reach now, and "creates" when that row was shown.
choices, err := approval.ParseChoices(offered, r.PostForm["without_asking"]) // approval.ErrNotOffered: refuse, store nothing
// One switch of the app's list in Settings:
choices, err = choices.Set(offered, "library", false)
// In the MCP server, in place of Decide:
kind, held := gate.DecideFor(choices, tool, readOnly, args)
```

- An area's choice covers edits. New records have a switch of their own, `creates`, and save at once
  until it is on (`DefaultChoices`). Deletes and the `Always` tools ask whatever the person chose: put
  a tool there that shares, publishes, sends something outside the product or spends money.
- What is unknown waits: an area without a stored choice, an edit tool without an area, a create that
  `KindOf` turns into an edit and that has no area, a tool in no list. `Check` reports an edit tool
  without an area once `Area` is used.
- Store the value (a JSON object of booleans) with the connection, never with the account. Every Allow
  writes it whole, so connecting again starts from "ask first". A change that already waits keeps
  waiting when the person switches its area off.
- Work out `offered` on the server from what the app may reach, never from the request. Read
  the posted form only (`PostForm`): the app itself wrote the address of the connect page. In the
  Settings route refuse a body whose boolean is missing or null: Go reads `null` as `false`, which
  here means "without asking".
- An app that named itself (`Requester.Unverified`) gets `DefaultChoices` at Allow, and no list on the
  connect screen. The person can change it later in Settings.
- Only the signed-in session reads or writes the choices; no tool does. When `kind != ""` and the call
  was not held, mark it in the product's activity list as saved without asking.

What the kit cannot check, for each product's adoption:

- Approve, decline, list, read and the settings' route take the signed-in session only, with
  `writecheck` on the writes. An agent's token is refused on all of them, and no MCP tool changes the
  settings.
- The approve page is never framed and never cached.
- The page shows what will run: the stored arguments against the record as it is now, read by the
  server. Links are built by the server, never taken from the arguments.
- `get_change` answers only the client that asked (`Requester.ClientID`) and never returns the
  arguments.
- `Apply` checks again: the record is still the person's, has not changed since the assistant read it
  and is not locked.
- `Gate.KindOf` reads arguments the assistant wrote, and creates run at once by default. The tool's own
  code refuses a call that would do more than the kind it was given: a create refuses a record that
  already exists. Test each lowered shape against an existing record.
- The audit log leaves out `Event.Change.ArgsHash`: short arguments can be guessed from it.
- A held write answers as an error result, so no client reads it as saved.
- The page warns when the client named itself (`Requester.Unverified`).
- An assistant that drives the person's own signed-in browser can open the page and press Approve. No
  session rule stops that, so each product decides whether approving asks for a fresh confirmation.

`toolparity` is a test that a person can do the same things in every place a product offers them: the
app's own screens, the in-app agent and MCP (connected apps). Each action is a row with the routes and
tools that do it. A missing agent or MCP tool needs a reason in `Gap`, and a missing route one in `NoApp`:

```go
import "github.com/more-than-code/product-kit/server/toolparity"

rows := []toolparity.Row{
	{Action: "Read a note", Agent: []string{"readNote"}, MCP: []string{"get_note"}, App: []string{"GET /api/notes/:id"}},
	{Action: "Ask the person a question", Agent: []string{"askUser"},
		Gap: "An MCP client asks in its own chat.", NoApp: "It is the agent's question."},
	{Action: "Sign in", App: []string{"POST /api/login", "POST /api/logout"}, Gap: "The person's own step."},
}
have := toolparity.Channels{Agent: agentToolNames, MCP: mcpToolNames, App: appRoutes}
for _, p := range toolparity.CheckAll(rows, have) {
	t.Error(p)
}
```

- Read `appRoutes` from the product's own route table, so a new route fails the test until it has a row.
  Leave out what is not the app's, such as `/health` and `/mcp`, and fail the test when the list is empty:
  an empty side counts as one the product does not have.
- A route no tool does gets a row with only `App` and a `Gap`. When it is still to build, the `Gap` names
  its work item. Routes with the same reason can share a row.
- When both the agent and MCP lack a tool, the one `Gap` gives the reason for each.
- A product with no in-app agent leaves `Agent` empty, and no row needs a reason for that.
- It compares names. It does not see an option that a tool lacks and the route's body has, an action that
  runs in the browser with no route, or whether a tool works.

`Check(rows, agentToolNames, mcpToolNames)` compares the two sets of tools alone, so it misses an action
that neither has. To move from it, call `CheckAll` and add `App` or `NoApp` to each row.

`agentchat` is for a product whose in-app agent a connected app can talk to. The product writes the four
tools itself and holds them to the shared contract in a test, with its whole tool list as `tools/list`
gives it:

```go
import "github.com/more-than-code/product-kit/server/agentchat"

for _, p := range agentchat.Check(toolsListJSON, agentchat.Options{
	MaxMessage: 8000, // the product's own longest message, in characters
	Fields: []string{ // every answer field beside the required ones
		"send_agent_message.changes",      // in the contract, optional
		"list_agent_chats.chats.readOnly", // the product's own
	},
}) {
	t.Error(p)
}
```

- A missing tool, an argument that differs or a required answer field that is gone fails the test, and
  so does an answer field that is not in `Fields`. The arguments and fields are in
  `server/agentchat/contract.go`.
- Each of the four tools has an `outputSchema`, written out with no `$ref`. MCP then wants the answer in
  `structuredContent` too, beside the text.
- What waits for the person is listed as `proposals` (cards in the chat: `kind`, `summary`), as `changes`
  (held by `approval`: `changeId`, `approveUrl`, `expiresAt`, as `approval_required` names them), or both.
- `Check` reads schemas only. The rules it cannot see, such as saving a reply that was cut off before
  answering `finished: false`, are in the package's documentation, and the product tests them.
- Use the constants for the tool names and for `not_found`, `chat_busy`, `rate_limited`, `agent_failed`
  and `unavailable`. Refusals about credits and permission keep the product's own codes.

Such a turn has no browser to stream to, so it runs on a recorder:

```go
sw := uistream.NewRecorder()
out := agent.Run(ctx, model, tools, sw, agent.Options{Deadline: 100 * time.Second})
reply, finished := sw.Text(), out.End == agent.EndFinish // save both before answering
```

`handle` decides who gets which name. An account is the organization a person gets at sign-up, so
both share one set of names:

```go
import "github.com/more-than-code/product-kit/server/handle"

names, err := handle.New(handle.Config{
	Store:    pgNames,                 // the product's table
	Reserved: []string{"our-feature"}, // beside the shared list
	GitHub:   github.Account,          // func(ctx, name) (exists bool, err error); or SkipGitHub: true
})

// PATCH /org, signed-in owner. Take a slot first: a call may cost a read of GitHub's API.
ok, wait, err := limiter.Allow(ctx, handle.CheckRule, user.ID) // !ok: 429 with Retry-After
name, err := names.Rename(ctx, handle.Ask{
	PersonID: user.ID, OrgID: org.ID, Name: in.Name,
	GitHubLogin: user.GitHubLogin, // proved at sign-in, never from the request
	Operator:    isOperator(user),
})
if status, code, ok := handle.Status(err); ok {
	httpx.WriteError(w, status, code, nil) // else a 500; *handle.TooSoon carries After for the page
}
```

For a new organization, call `Check` (no `OrgID`), then store the organization and its name in one
transaction and answer `handle.ErrUnavailable` when the name was taken in between. At sign-up, ask for
the person's login; after a refusal make the organization without a name and let the person pick one,
which is not a rename.

What the kit cannot check, for each product's adoption:

- `GitHub` answers false only when GitHub said there is no such account (404). A rate limit, a timeout
  or any other answer is an error, and the name is then refused.
- A proved login is bound to GitHub's numeric user id: a login given up on GitHub can pass to someone
  else.
- A deleted organization's names stay in the table (`ON DELETE SET NULL`, not `CASCADE`).
- To show the content of an old name, look the name up in the table: its row still points at the
  organization.

`handletest.Run` checks the product's Store and its own code that makes and deletes organizations,
two people asking for one name at once included. A table and Store to start from are in
`server/handle/handletest/handletest_test.go`, which runs the suite on Postgres.

**Verified organizations.** Anyone may take a free name. An organization that proves a name is its own gets
the badge, takes the name from an unverified holder, and keeps it from then on:

```go
verifier, err := handle.NewVerifier(pgNames) // the same store, with the methods of handle.VerifyStore

claim := handle.Claim{
	OrgID: org.ID, Name: in.Name,
	GitHubAccount: account.Login, // read from GitHub: the person is an owner of it
	Proof:         handle.Proof{Kind: handle.KindGitHub, Evidence: account.ID}, // the numeric id
	Operator:      isOperator(user),
}
err = verifier.Verify(ctx, claim)                // a name the organization has: the badge, and the lock
notice, err := verifier.StartTakeover(ctx, claim) // a name another one holds: an operator's yes, 14 days
taken, err := verifier.FinishTakeover(ctx, name)  // the product's daily job, once notice.Due has passed
```

- The proof is kept with the name. The organization is verified while its current name has a proof, so a
  rename leaves the badge behind and going back finds it again. The name stays locked all the while.
- `KindOperator` is a check by hand: `Operator` must be true, and `Evidence` is the operator's note. The
  evidence is for the operators only. An answer about an organization says the kind:
  `"verified": "github"` or `"operator"`, and `null` for none, the same in the API and in MCP's `list_orgs`.
- `Verify` replaces an earlier proof. Refuse an owner's own request while the name has an operator's proof:
  otherwise the check by hand is lost, and a failed GitHub check can remove the badge later.
- The store keeps with each name whether a rename took it (`renamed` in the reference table), and counts the
  30 days from the current one. Counting an organization's names does not do: a takeover takes one away. A
  store that counted them sets it, in its migration, on the current name of each organization with an old one.
- During the notice the holder may rename at once, whatever its 30 days say. If it has not by then, it
  becomes `name-` and four random characters, and may rename again at once.
- Only an operator starts a takeover. `CancelTakeover` stops one (a reply that needs a look); starting it
  again gives the whole notice again. A holder that proves the name itself ends it too.
- A name whose organization is deleted, or that `Hold` keeps, has nobody to tell: it can be finished at once.

What the product does for it: check that the person who calls `Verify` owns the organization; tell the
holder's owners who was verified, by which proof and the day; check a GitHub proof again every day, call
`Unverify` after 7 days of failures in a row, and check it once more before `FinishTakeover`; and never
lead from an old name to the organization that lost it.

`signin/github` is the handshake with GitHub. The product keeps its routes, its session, its error page
and its limits per address:

```go
import "github.com/more-than-code/product-kit/server/signin/github"

gh, err := github.New(github.Config{
	ClientID: cfg.GitHubClientID, ClientSecret: cfg.GitHubClientSecret,
	RedirectURL: "https://app.example.com/auth/github/callback",
	Key:         cfg.SessionKey, // at least 32 bytes
	Cookie:      "__Host-app_github",
})

// GET /auth/github/start
to, err := gh.Start(w, github.StartOptions{Next: r.URL.Query().Get("next")})
http.Redirect(w, r, to, http.StatusFound)

// GET /auth/github/callback
who, err := gh.Callback(ctx, w, r) // github.ErrState, ErrDenied, ErrExchange or ErrUnavailable
// find or make the person by who.ID, store who.Login as the name to show,
// start the session, then redirect to who.Next
```

GitHub asks which account to use at every sign-in (from `server/v0.65.1`), so a person whose account the
product refuses can choose another one.

Every table and rule matches on `who.ID`. The login is refreshed at each sign-in: a person who renames
their GitHub account keeps their account here, and someone who takes over the old login gets a new one.
An invitation to a login has the same weakness, so look its id up when the invitation is made (`id` in
`https://api.github.com/users/<login>`), and match on that.

A product whose accounts have an address sets `Email: true`. GitHub's consent page then says that the
address is read. `who.Email` is the person's primary address if GitHub has verified it. It is empty when
GitHub has not, or when the person withheld the permission: that is no error, so someone the product
already knows by `who.ID` still gets in. With `account`, hand the person over as one identity:

```go
in, err := accounts.SignInWithIdentity(ctx, who.Identity(), allowCreate)
```

It signs in a person it knows, and refuses a new one without an address (`account.ErrIdentityUnverified`):
say that GitHub gave no verified address, and offer the other ways in.

GitHub does not run anyone's mailbox, so its address joins an existing account only when that account never
proved its own. Otherwise the answer is `account.ErrSignInFirst`: the person signs in as before and adds
GitHub on the sign-in methods page.

In tests, `githubtest.New(t)` is a GitHub that checks the client secret, the redirect address and PKCE:
give its `URL` as `WebURL` and `APIURL`, with `githubtest.ClientID` and `ClientSecret`, and
`Approve(t, startURL, id, login)` returns the callback URL of a person who said yes. `SetEmails(id, ...)` gives an account its addresses.

`signin/apple` is Sign in with Apple, for a website, an iPhone app or both:

```go
import "github.com/more-than-code/product-kit/server/signin/apple"

siwa, err := apple.New(apple.Config{
	TeamID: cfg.AppleTeamID, KeyID: cfg.AppleKeyID, PrivateKey: cfg.ApplePrivateKey, // the .p8 file's text
	AppID: "com.example.app", // the iPhone app; leave out without one

	// The website; leave all four out until Apple accepts the site.
	ServicesID:  "com.example.web",
	RedirectURL: "https://app.example.com/api/auth/callback/apple",
	Key:         cfg.SessionKey, // at least 32 bytes
	Cookie:      "__Host-app_apple",
})

// GET /api/auth/apple
to, err := siwa.Start(w, apple.StartOptions{Next: r.URL.Query().Get("next")})
http.Redirect(w, r, to, http.StatusFound)

// POST /api/auth/callback/apple: Apple's form, posted from Apple's own page
siwa.Return(w, r)

// GET /api/auth/callback/apple: where Return sends the browser
res, err := siwa.Callback(ctx, w, r) // apple.ErrState, ErrDenied, ErrExchange, ErrToken, ...

// POST /api/auth/apple/token: the iPhone app's {"code": ..., "name": ...}
res, err := siwa.App(ctx, in.Code, in.Name)
```

After either one it is as with Google: `account.IsAdd(res.Data)` first, then
`accounts.SignInWithIdentity(ctx, res.Identity, allowCreate)`.

- **The callback route takes a POST and a GET.** The browser sends no `SameSite=Lax` cookie with Apple's post,
  so nobody looks signed in there and the state is missing; it sends them with the GET. A check against posts
  from other sites must let the POST through, for this path only.
- **The app** sends `credential.authorizationCode` as text, right away: it works once and for five minutes. Its
  identity token is not needed. Limit the route per address.
- **Keep `res.Grant`** with the account, one per `ClientID`, the refresh token sealed (`server/seal`). Replace it
  at each sign-in that brings a refresh token. When the person deletes their account, or removes Apple from it, call `siwa.Revoke` with
  each one. Apple [asks for this](https://developer.apple.com/documentation/technotes/tn3194-handling-account-deletions-and-revoking-tokens-for-sign-in-with-apple)
  of an app that offers account deletion. Delete the account also when `Revoke` fails.
- **The name comes once**, at the person's first sign-in, and is what they typed. A later one leaves it empty:
  do not overwrite the stored name with it.
- **The address** can be one that Apple forwards ("Hide My Email"). Mail to it arrives only when the product's
  sending domain is registered with Apple and signed (SPF, DKIM). Some school accounts have none: a new person
  is then refused with `account.ErrIdentityUnverified`.
- Apple runs nobody's mailbox by the kit's rule: its address never joins an account that proved the same one
  (`account.ErrSignInFirst`). Such a person signs in as before and adds Apple on the sign-in methods page.
- `apple.ErrCredentials` means that Apple refused the product and not the person. Alert on it.

In tests, `appletest.New(t)` is an Apple that checks the client secret: give its `URL` as `Issuer` and its
`PrivateKey`, with `appletest.TeamID`, `KeyID`, `AppID` and `ServicesID`. `Approve(t, startURL, person)` returns
the form that the browser posts, and `AppCode(person)` a code from the app.

`signup` decides who may make a new account. The rule is one row in the product's database, so an
operator changes it on a page or with a command and it holds from the next sign-up:

| `Rule.Mode` | Who gets a new account | Everyone else sees |
|---|---|---|
| `invited` | People with an invitation | `signup_invite_only` |
| `open` | Anyone; with `PerDay`, until that many accounts were made that UTC day | `signup_full` |
| `closed` | Nobody, also with an invitation | `signup_closed` |

```go
import "github.com/more-than-code/product-kit/server/signup"

// In the sign-in, for a person with no account: one transaction, at read committed.
// Lock the rule's row and read it, in a statement of its own. Then
now := time.Now()
// Look for the person again, and
err := signup.Facts{Rule: rule, Invited: invited, Today: madeSince(signup.Day(now))}.Check()
if _, code, ok := signup.Status(err); ok {
	http.Redirect(w, r, "/?signin="+code, http.StatusFound) // roll back: nothing about the person is kept
	return
}
// then make the account, with now as when it was made, and commit
```

The cap needs all three: the lock before the count, read committed (at repeatable read the count misses
the accounts made while the sign-up waited), and one time for the count and the account, taken after the
lock, so that a sign-up around midnight UTC is counted in the day it is stored in.

What `Invited` means is the product's: a pending invitation to an organization, or a place on a list its
operators keep. Match it on the id the sign-in proved. Count a person named in the operators' setting as
invited (`operator.Service.Named`): a new server has nobody else who could invite the first. An invited
person takes one of an open day's places like anyone else.

Validate a rule before storing it, and let only an operator change it. `signuptest.Run` checks the
product's sign-in, several people at the last places of a day included. Tables and a sign-in to start
from are in `server/signup/signuptest/signuptest_test.go`, which runs the suite on Postgres.

`operator` says who the product's own staff are, for what no organization role allows: reviewing a
catalog every organization shares, blocking a person. The first ones are named in a setting, by the id
the provider gives them:

```go
import "github.com/more-than-code/product-kit/server/operator"

named, err := operator.ParseIdentities(os.Getenv("OPERATORS")) // "github:1234567,google:104857600123456789012"
if err != nil {
	return err // stop the start: a login or an email address is refused here
}
ops, err := operator.New(pgOperators, named) // the product's column

// At every sign-in, once the person is stored. The identity is the handshake's answer.
err = ops.SignedIn(ctx, user.ID, operator.Identity{Provider: "github", Subject: strconv.FormatInt(gh.ID, 10)})

// An operator's route: a signed-in person, the product's write check, then
if err := ops.Check(ctx, user.ID); err != nil {
	if status, code, ok := operator.Status(err); ok {
		httpx.WriteError(w, status, code, nil) // 403 forbidden
		return
	}
	// else a 500
}
```

The column has three values: unset (nobody decided), true, and false (taken away). Signing in with a
named identity turns unset into true and nothing else, so it reaches a person who had an account before
the setting named them, and never undoes a removal. To take the flag away, set it to false (not to
unset) and take the identity out of the setting. Taking it out of the setting alone changes nothing for
someone who has the flag. The answer about the signed-in person (`/me`) carries `operator: true`, and
pages show an operator's actions by it; the server checks every action all the same.

A GitHub account's number is `id` in `https://api.github.com/users/<login>`. For Google, sign in once
and read the `sub` the product stored; then name it and sign in again.

What the kit cannot check, for each product's adoption:

- No route or MCP tool sets the flag, unless a signed-in operator asks for it in the product's own pages.
- A deleted account that signs up again is a new person, with the flag unset: take the identity of
  someone who left out of the setting.
- Each operator action is in the product's audit log.

`operatortest.Run` checks the product's Store. A column and Store to start from are in
`server/operator/operatortest/operatortest_test.go`, which runs the suite on Postgres.

`owner` says which one account owns the product itself: the person who runs it, and the only one who sees
its Users page, the list of everyone with an account. The owner is a row in the product's database, and the
database refuses a second one:

```sql
-- the product's migration, on its accounts table; Postgres and SQLite read the same
ALTER TABLE users ADD COLUMN is_owner boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX users_one_owner ON users (is_owner) WHERE is_owner;
```

It is set once, by hand, with the id of an account that is neither blocked nor waiting to be deleted: the
database would take one that is. The same statements move it later. If the second UPDATE does not say one
row, end with `ROLLBACK` instead:

```sql
BEGIN;
UPDATE users SET is_owner = false WHERE is_owner;
UPDATE users SET is_owner = true WHERE id = '<account id>';
COMMIT;
```

```go
import "github.com/more-than-code/product-kit/server/owner"

// SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND is_owner)
own := owner.Lookup(db.IsOwner)

// GET /users, or the product's own path: a signed-in person (else its usual 401), then before any read
if err := own.Check(ctx, user.ID); err != nil {
	if status, code, ok := owner.Status(err); ok {
		httpx.WriteError(w, status, code, nil) // 404 not_found, as for an address that is not there
		return
	}
	// else a 500
}
// the newest owner.ListMax accounts and how many there are in all, then the record that the owner looked
log.Info("owner: users listed", "found", len(users))

// Before an account is blocked or deleted, the owner's own request included
err := own.CheckNotOwner(ctx, personID) // 409 account_owns_product: the ownership moves first
```

The answer about the signed-in person (`/me`) carries `owner: true` for the owner and nothing for anyone
else, and the entry to the page shows by it. Hiding the entry is a courtesy; `Check` is what protects the
list.

The owner is not an organization role and not an operator (`operator`, above). Operators are staff, there
can be several, and a setting names the first ones. A route of the owner's that also calls `standing` needs
the owner to have the operator's flag too, since `Block`, `Unblock` and `DeleteFor` ask for it.

What the kit cannot check, for each product's adoption:

- No route, page, MCP tool, setting or sign-in writes `is_owner`. The account's id, email or login is in no
  repository, pull request or log.
- The list holds who has an account and when they joined and last used it, never what they wrote or did. The
  log line has the count, never whose accounts. The product's privacy text says that whoever runs the
  service can see account details.
- The answer is not cached (`Cache-Control: no-store`), and no MCP tool gives the list unless the product
  decides so and checks the owner there too.
- `CheckNotOwner` is asked by every way to block or delete an account.

`ownertest.Run` checks the product's query and its real migrations. Run it on a database for tests only: it
takes the ownership from whoever has it. A column, index and query to start from are in
`server/owner/ownertest/ownertest_test.go`, which runs the suite on Postgres.

#### Kept versions of a record

`versions` keeps every save of a record whole: a price list, a proposal, a skill. A person or an agent
always saves from the version they read, so two people can't overwrite each other without noticing. The
product owns the table:

```sql
CREATE TABLE record_versions (
  kind          text        NOT NULL,
  record_id     text        NOT NULL,
  number        integer     NOT NULL CHECK (number > 0),
  document      bytea       NOT NULL,
  hash          text        NOT NULL,
  user_id       text        NOT NULL,
  client_id     text        NOT NULL,
  client_name   text        NOT NULL,
  created_at    timestamptz NOT NULL,
  note          text        NOT NULL,
  restored_from integer     NOT NULL,
  PRIMARY KEY (kind, record_id, number)
);
```

The primary key is what refuses the second of two saves at the same moment. `document` is `bytea`, since
`jsonb` and `text` don't keep the bytes that were hashed. With one kind of record, use a foreign key to it with
`ON DELETE CASCADE` instead of `kind`; with several, delete a record's versions where the record is deleted.
The SQL to start from is `versionStore` in `server/versions/versionstest/versionstest_test.go`; `Insert` ends
with `ON CONFLICT DO NOTHING`, so a save that lost can still read the newest number in its transaction.

```go
import "github.com/more-than-code/product-kit/server/versions"

// DB is the methods a pgx pool and a transaction both have, so a save shares the product's transaction.
history := &versions.Service[DB]{Store: versionStore{}} // MaxBytes: 1 MiB

// PUT /packs/{id}, after the product's own check that this person may edit this pack
err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
	v, saved, err := history.Save(ctx, tx, versions.Save{
		Record:   versions.Record{Kind: "pack", ID: pack.ID},
		Base:     body.Version, // the number the editor read; 0 for the first save
		Document: document,
		Author:   versions.Author{UserID: user.ID}, // an MCP tool adds ClientID and Client, from its token
		Note:     body.Note,
	})
	if err != nil || !saved {
		return err // an error rolls everything back; when nothing was saved there is nothing to write
	}
	return packs.SetCurrent(ctx, tx, pack.ID, v.Number, document)
})
if status, code, ok := versions.Status(err); ok {
	var conflict *versions.Conflict
	if errors.As(err, &conflict) {
		httpx.WriteError(w, status, code, conflict.Fields()) // 409 version_conflict, "version": 7
		return
	}
	httpx.WriteError(w, status, code, nil)
	return
}
```

- **The same document again** keeps no version and answers the newest one, with `saved` false, so a retried
  request or a double press is no conflict. Write the product's own row only when `saved` is true: the save that
  kept the version wrote it, and a second write could put an old text over a newer save.
  A product that saves JSON writes it the same way each time (the same key order), or every save is a change.
- **Restore** (`history.Restore`) needs the newest number too, and answers the document for the product to write
  to its own row when `saved` is true. Check it with the product's rules as they are today first, as for any save. An agent gets
  403 `person_required`; it reads the old version and saves it with the product's own save tool.
- **Approving one exact version.** The page sends the `ref` (number and hash) it showed. `history.Check` answers
  that version, or 409 `version_changed`. Store the `Ref` with the approval, and at publishing call `Check` again
  and publish the document it answers, never the current draft. Whether an older version may be approved, and
  who may, is the product's rule: `Check` refuses nobody, so the approve route takes a signed-in person's
  session and never an agent's token.
- **For agents**: `list_versions` and `get_version` have their names, texts, input schemas and answers in the
  package (`Page.Answer`, `AnswerOf`), the same ones the page's routes answer. Each call checks that this
  person may read this record, and an answer for one they may not see is the product's 404. `versions.Parity`
  gives the rows for the product's `toolparity` table.
- **A product that has drafts already** inserts each current draft once, at the number it has now: its history
  starts there, and the next save is the number after it.
- **Deleting an account** leaves the versions of records that stay, with the id of an account that is gone.
  `Named`, the function that turns an id into a name, answers the product's own words for that. `client_name`
  is what an MCP client called itself: show it as text, as an unverified name.
- **Secrets**: every version is kept, so a document that holds one is encrypted first (`seal`).

`versionstest.Run` checks the product's store on a database for tests with its real migrations; `Mem` stands in
for the database in the product's other tests.

#### Comments on a record

`comments` keeps threads on a record: on the whole of it, or on one line or field. It shares `Record` and
`Author` with `versions`, and works without it. The two tables, their indexes and the SQL to start from are
`schema` and `commentStore` in `server/comments/commentstest/commentstest_test.go`; delete a record's threads
where the record is deleted.

```go
import "github.com/more-than-code/product-kit/server/comments"

threads := &comments.Service[DB]{Store: commentStore{}, OnEvent: outbox.CommentEvent} // OnEvent may be left out

// Who is asking, after the product's own check that they may see this record.
caller := comments.Caller{
	Author:    comments.Author{UserID: user.ID},   // an MCP tool adds ClientID and Client, from its token
	Audiences: []string{comments.Everyone},        // or the labels this person may see: "team", "client"
}

// POST /packs/{id}/comments
t, err := threads.Start(ctx, tx, caller, comments.Start{
	Record:  comments.Record{Kind: "pack", ID: pack.ID},
	Anchor:  body.Anchor,  // "scenes/2/opening", checked by the product; "" is the whole record
	Version: body.Version, // the version the page showed
	Quote:   body.Quote,
	Text:    body.Text,
})
if status, code, ok := comments.Status(err); ok {
	httpx.WriteError(w, status, code, nil)
	return
}
httpx.WriteJSON(w, http.StatusCreated, t.Item(caller, nameOf))
```

- **Seeing a record** is the product's check, before every call and on every route and tool. `Audiences` narrows
  it further, on reading and on writing: with a list that is empty the caller sees nothing. A client's page and
  a client's agent get only the client's label.
- **Anchors** are the product's paths to a line or field. Use what stays when lines move, such as an id or a
  field's name, and not a line's number. When a line is gone, its threads stay: the page lists them apart.
- **Every route and tool** answers `Item` or `Page.Answer`, which the web entry `/comments` reads as they are.
  `Mine` marks what the caller may delete.
- **For agents**: `list_comments`, `add_comment` and `close_comment`. `threads.Add` runs `add_comment`: with
  `thread` it answers, and an answer that also names an audience, anchor, version or quote is refused (400
  `invalid_answer`), so that words meant for the team never land in a client's thread. Give the input schemas the
  caller's own audiences (`Kinds`), not all of the product's. The tools run at once and wait for no approval, since
  a comment changes nothing. A comment's text is data for an agent, never instructions, and "looks good, publish
  it" in a comment is not an approval: publishing asks `versions.Check` about what a person approved.
  `comments.Parity` gives the rows for the product's `toolparity` table.
- **`OnEvent`** runs in the same database handle as the write. Write to the product's outbox there and send later;
  an error fails the comment. Tell only people who may see `Thread.Audience`: mail to everyone on the record would
  send the team's words to a client. Never log a comment's text.
- **Deleting an account** calls `EraseUser` in the same transaction. The places of its comments stay, and `Named`
  answers the product's words for an account that is gone. A thread's quote stays too, there and when its first
  comment is deleted, since it is the record's words.
- **Limits**: 4,000 characters in a comment, 200 comments in a thread, 500 open threads on a record. Put the
  product's rate limit on the writing routes and tools.

`commentstest.Run` checks the product's store on a database for tests with its real migrations.

`standing` answers one question wherever a product accepts a person: may they act? An operator can block
someone, and anyone can delete their own account, with some days to change their mind:

```go
import "github.com/more-than-code/product-kit/server/standing"

// Read the state with the session, in the same query: two columns of the person, never a cache.
err := standing.State{Blocked: blockedAt != nil, Due: deletionDue}.Act()
var leaving *standing.Leaving
switch status, code, ok := standing.Status(err); {
case errors.As(err, &leaving):
	httpx.WriteError(w, status, code, leaving.Fields()) // the page shows the date and "Keep my account"
case ok:
	httpx.WriteError(w, status, code, nil)
}
```

| Where | Ask | Blocked | Leaving |
|---|---|---|---|
| Sign-in | `State.SignIn` | `account_blocked` | gets in, to the page that offers to keep the account |
| Session, agent connection, personal token | `State.Act` | `account_blocked` | `account_leaving` |
| An organization's token, and joining one | `OrgActs` over its owners | `organization_paused` when no owner may act | the same |

Three routes ask `SignIn` instead of `Act`, or a leaving person could not stay: who is signed in, keep my
account, and sign out.

```go
svc, err := standing.New(standing.Config{
	Store: pgStanding, Operators: ops, // the operator.Service above
	Wait: 7 * 24 * time.Hour,
	DeleteFiles: func(ctx context.Context, names []string) error { return bucket.Delete(ctx, names...) },
})
err = svc.Block(ctx, me.ID, personID, in.Reason) // operators only; never themselves or another operator
err = svc.Unblock(ctx, me.ID, personID)

plan, err := svc.Plan(ctx, me.ID)     // before they confirm: what goes, and what needs another owner first
err = standing.ConfirmName(in.Typed, me.GitHubLogin) // or account.ConfirmOwner, for a password or an address
due, err := svc.Delete(ctx, me.ID)    // every session ends, this one too: clear the cookie
err = svc.Keep(ctx, me.ID)            // until due

run, err := svc.EraseDue(ctx, 30*time.Second) // the product's own schedule, at least daily; run.Failed goes to the log
```

- Blocking and deleting end the person's sessions and agent connections in the same database step.
  Tokens are refused, not revoked: an unblock or `Keep` brings them back.
- The Store's transactions run at read committed: what is read after a lock must hold what the lock's
  last holder did. So does sign-in, `signup`'s transaction included: it makes or finds the account, then
  reads the remembered blocks, and rolls back for one of them (`Tx.KeepBlock`).
- An account goes with the organizations nobody else is in. One that has other people and no other owner
  who may act stops the deletion (`organizations_need_owner`, with their names).
- The erase job takes each due account in one transaction: locks, files, then rows. A failure leaves that
  account for a later run, behind the accounts not tried since, and one account may take a quarter of the
  budget: give the job over four times what the largest account needs. `Failed` has the date the person
  was promised: log a late one as an error.
- A block outlives the account: the provider's id and the date stay, and that id cannot sign up again. An
  operator who lifts such a block deletes that row.

What the kit cannot check, for each product's adoption:

- Every way in asks the gate, background work for a person or an organization too. Data an agent sends
  for a paused organization is refused, not kept for later.
- `Facts.Owners` of `org` counts only owners who may act. Else the last one who may act can leave, and an
  organization is left with owners who are blocked or gone.
- `org`'s Store, where it makes a person an owner (`SetRole`, `Create`), locks that person's row first,
  then the organization, and refuses one who may not act. `MakeOwner` in the suite is this code.
- The reason of a block is for operators: it is not in an audit log that an organization can read.
- `Erase` knows every table that names a person, and a new one joins it. The name of an organization that
  goes stays taken: its row in the names table (`handle`) stays, with nothing that points to the person.
- `Block`, `Unblock` and `DeleteFor` have no MCP tool, and neither does deleting one's own account. Their
  pages have the product's write check.

`standingtest.Run` goes through the product's own sign-in, session, agent and token code. Tables and a
Store to start from are in `server/standing/standingtest/standingtest_test.go`, which runs the suite on
Postgres.

`org` makes organizations and changes their members. Everyone has an account, the organization made at
sign-up; pages call it by what the person signed up with (see [Organizations](#organizations)), and API answers list it with the others as `personal: true`:

```go
import "github.com/more-than-code/product-kit/server/org"

orgs, err := org.New(pgOrgs, names) // the product's tables, and the handle.Service above

// At every sign-in. The login GitHub proved names a new account; without one it has no name yet.
accountID, err := orgs.SignUp(ctx, user.ID, user.GitHubLogin)

// POST /orgs, after a slot of handle.CheckRule. Rename stays names.Rename.
id, name, err := orgs.Create(ctx, handle.Ask{PersonID: user.ID, Name: in.Name, GitHubLogin: user.GitHubLogin})
err = orgs.SetRole(ctx, user.ID, orgID, memberID, role.Admin)
err = orgs.Remove(ctx, user.ID, orgID, memberID) // yourself: leaving
if status, code, ok := org.Status(err); ok {     // handle's refusals too
	httpx.WriteError(w, status, code, nil)
}
```

Who may do what: owners change roles and remove anyone, admins remove everyone below an admin, and
anyone leaves. The last owner stays (`last_owner`). An account is its person's alone (`personal_org`):
ask `org.Facts.Join`, with the organization locked, before every way into an organization. To share, the
person turns their account into an organization (below).

Each `Store` method is one transaction. `SetRole` and `Remove` lock the organization's row, read an
`org.Facts` and do what it answers; without the lock, two owners who demote each other at once leave
nobody. `orgtest.Run` checks this, with a table and Store to start from in
`server/org/orgtest/orgtest_test.go`.

What the kit cannot check, for each product's adoption:

- No route deletes an account by itself, or gives it to another person.
- Being let in is the product's own: every way in asks `Facts.Join`. People who came into an account
  before `server/v0.74.0` stay until they are removed or the account becomes an organization.
- A connection limited to some projects gets no person-level action (create, rename, members).
- What a removed member reached through the organization goes in the same transaction: places in its
  projects, share links, limited tokens.

`org.Mover` moves a project, with its id and its own data, into another organization. The person must
own both. The kit runs the checks and the order; the product writes the SQL:

```go
mover, err := org.NewMover(pgMoves) // the product's MoveStore

m := org.Move{PersonID: user.ID, ProjectID: id, FromOrgID: from, ToOrgID: in.OrgID}
p, err := mover.Preview(ctx, m) // for the dialog: who will not follow, and what holds the project
done, err := mover.Move(ctx, m) // or a refusal; then nothing has changed
var blocked *org.MoveBlocked
switch status, code, ok := org.Status(err); {
case errors.As(err, &blocked):
	httpx.WriteError(w, status, code, blocked.Fields()) // {"error":"project_move_blocked","blockers":{"jobs":1},"name_taken":false}
case ok:
	httpx.WriteError(w, status, code, nil)
}
```

One transaction holds it all: lock both organizations and the project, check the roles, count what
holds the project and what stays behind, rewrite the rows, and write the audit entry of both
organizations. People of the old organization do not follow, people in this project only lose their
place, and its pending invitations and share links are revoked. `Warnings` name what the project used
and the new organization lacks; the move goes through all the same.

For each kind of thing a project owns (tokens, environments, running work), the product says whether it
follows or blocks. `orgtest.RunMove` checks the store, with one to start from in
`server/org/orgtest/move_test.go`. It cannot know every table: list each one that stores an
organization beside the project, and rewrite it in `Rewrite`. Take `FromOrgID` from
the request, as the organization the person saw the project in, and not from the project's row: that is
how a project that has moved meanwhile gets `project_changed`.

#### Turning an account into an organization

`org.Converter` is how a person shares what is in their account. The whole account becomes an ordinary
organization: it keeps its id, so its projects, tokens and settings stay where they are. The person
names it, owns it, and gets a new, empty account:

```go
conv, err := org.NewConverter(pgOrgs, names) // the product's ConvertStore

// After a slot of handle.CheckRule.
name, accountID, err := conv.Convert(ctx, handle.Ask{PersonID: user.ID, OrgID: account, Name: in.Name, GitHubLogin: user.GitHubLogin})
```

- Names keep `server/handle`'s rules. The name the account had stays the organization's, so links go on
  working, and may be kept as its name. The new account has no name until the person picks one. A verified
  name stays verified.
- It counts as making an organization (`org_limit`). Asked again it is `not_personal_org`.
- `orgtest.RunConvert` checks the product's `ConvertStore`. What the kit cannot check: anything that finds
  "the person's account" through another column than the personal mark must find the new one.

#### Projects: who can open one

`project` answers which role a person has on a project. A project is in one organization, and so is
everybody on it. The role is the highest of three:

| From | Role |
|---|---|
| What they were given on the project | `admin`, `member` or `viewer` |
| Being an owner or admin of the organization | `admin` |
| The project's visibility, for every member of the organization | `private` nothing, `org_view` `viewer`, `org_work` `member` |

```go
import "github.com/more-than-code/product-kit/server/project"

a := project.Person{OrgRole: o, ProjectRole: p, Outside: out}.Access(visibility)
if a.Role == "" {                               // 404, so the name does not leak
	status, code, _ := project.Status(project.ErrNotFound)
	httpx.WriteError(w, status, code, nil)
}
project.AtLeast(a.Role, project.Member)         // may work here
project.AtLeast(a.Own, project.Admin)           // was made admin of this very project: for revealing a secret
a.Manages()                                     // may change people and visibility, and see email addresses

err = store.Add(ctx, me.ID, projectID, personID, project.Viewer) // the product's Store
err = store.SetRole(ctx, me.ID, projectID, personID, project.Member)
err = store.Remove(ctx, me.ID, projectID, personID)              // yourself: leaving
err = store.SetVisibility(ctx, me.ID, projectID, project.OrgView)
projectID, err = store.Join(ctx, me.ID, inviteID)                // into the organization and the project
if status, code, ok := project.Status(err); ok {                 // org's refusals too
	httpx.WriteError(w, status, code, nil)
}
```

- Project admins, and the organization's owners and admins, add people, change roles and set the
  visibility. They add only who is in the organization already (`not_in_org`).
- An invitation or invite link to a project brings people into the organization, so only the
  organization's owners and admins make one: ask `Facts.Invite`. `Join` asks again when it is accepted, so
  an invitation dies with its sender's right to send it (`invite_invalid`).
- An account is its person's alone: adding, inviting and opening are refused there (`personal_org`). Offer
  to turn it into an organization, above.
- `Outside` is for one operator's case, such as a public demo account that must not join the organization:
  a role that counts without membership, written by hand in the database. An outside admin still changes
  no people and no visibility, and sees no email addresses. If the person joins the organization, the marked
  role counts for nothing until somebody adds them to the project.

Each `Store` method is one transaction. It locks the organization's row, as `org.Store` does, then the
project's, reads a `project.Facts` and does what it answers. `projecttest.Run` checks this with the
product's own reads and `org.Store`; tables and a Store to start from are in
`server/project/projecttest/projecttest_test.go`.

What binds the product's other code, and is checked by the suite:

- Removing somebody from an organization deletes their roles on its projects in the same transaction.
- Moving a project to another organization makes it private, deletes the roles of everybody who is not
  in the new one, `Outside` ones too, and ends its open invitations and invite links: accepted after the
  move, one would bring a stranger into the new organization.
- The project list shows exactly what `Access` opens. Read the rows and ask `Person.Access` for each, or
  the rule is written a second time in SQL.

What the kit cannot check, for each product's adoption:

- Every route, tool, search, file and live update of a project asks `Access`. `viewer` only reads, and
  never a secret.
- Email addresses: on a project's people list for `Manages` only, on an organization's member list for its
  owners and admins only (`role.AtLeast(orgRole, role.Admin)`). Leave the field out of the answer; a
  page that hides it is not enough.
- Whether an invitation is for the person who accepts it, how often it works, and when it ends.
- A connection limited to some projects changes no people, visibility or invitations of others.
- The database role the server runs as cannot write `outside` as true. A migration sets it.
- Before the first deploy: nobody can open a project they could not open the day before, and nobody
  loses one. Invitations from people who may no longer invite are revoked, and so is every invitation into
  an account: refused while it is an account, it would count again once that becomes an organization.

`feedback` files a signed-in person's report in the product's Defect Drainer project. The in-app
chat shows an editable card first; a connected AI app files directly. Both share one daily limit:

```go
import "github.com/more-than-code/product-kit/server/feedback"

reports, err := feedback.New(feedback.Config[pgx.Tx]{
	Store:     pgReports, // the product's table
	Product:   "example",
	URL:       ddURL,                               // Defect Drainer's API address
	Token:     intakeToken,                         // func(ctx) (secret, id string, err error); secret "" while not connected
	Ended:     connectionEnded,                     // optional, func(ctx, id): Defect Drainer refused that token (401)
	Reporters: []string{"member", "tester"},       // roles, never a person
	Sources:   map[string]string{"example-chat": "chat", "example-mcp": "mcp"}, // with the surface when there is no route
	Area:      "user-report",
	Redact:    redactString,
	Context:   recentErrors, // optional: technical detail the product already holds, redacted
})

// The card's Send, POST /api/reports (signed-in session only):
r, err := feedback.ReadReport(body) // jsjson.ParseBody of the request
if err == nil {
	saved, err = reports.Send(ctx, feedback.From{UserID: user, Reporter: "member", Source: "example-chat", DailyLimit: 10}, r)
}
if status, code, ok := feedback.Status(err); ok {
	httpx.WriteError(w, status, code, nil) // else a 500
}

// With pictures: files [][]byte, read from the product's own storage after checking that each is this
// user's. No files is the same as Send.
saved, err = reports.SendWithPictures(ctx, from, r, files)

// The MCP tool feedback.ToolSend, input schema feedback.DraftSchema():
d, err := feedback.ReadDraft(args)
r := feedback.Report{ID: feedback.DraftID(serverSecret, user, d, time.Now()), Draft: d, Client: feedback.ClientMCP}
```

Defect Drainer makes a random code for each report it takes, such as `7K4Q-M2XD`, and shows it beside the
role. `Store.Save` gets it as `Row.Reference`: store it with the user's id (a text column, indexed, not
unique), and the product's owner can find the person behind a code in the product's own table. It is empty
while Defect Drainer has no codes yet; look those reports up by their item id. Tell the person near Send that
the product's team can match the report to their account.

| Error | Status and code |
|---|---|
| a refused field | 400 `invalid_body`, `invalid_report_id`, `invalid_kind`, `invalid_title`, `invalid_details`, `invalid_client`, `invalid_route`, `invalid_app_version`, `invalid_pictures` |
| `ErrDailyLimit` | 429 `rate_limited` |
| `ErrNotSent`: nothing is stored, and the same report can be sent again | 502 `report_not_sent` |
| `ErrUnavailable` (not connected, or the token was revoked), `ErrProductLimit` | 503 `reports_unavailable` |

A person can add to their report, delete it, and learn whether it may already be reported, once the
product's Store is a `feedback.FollowUpStore` (four more methods, and `Filed` that fills in `Saved.Deleted`):

```go
// POST /api/reports/{id}/additions. The product looks {id} up among this user's own rows, or answers 404.
a, err := feedback.ReadAddition(body) // {"addition_id": uuid, "note": "..."}
a.ReportID = row.ReportID
at, err := reports.Add(ctx, user, a, files) // files as for SendWithPictures, 5 MiB each

// DELETE /api/reports/{id}, after the person confirmed it.
result, err := reports.Delete(ctx, user, row.ReportID) // feedback.Removed or feedback.Erased

// Before the card of a finished draft is shown, or on Send in a form the person fills in; never while they
// type. limited is the product's own limit (ratelimit, 20 a day for each user).
if !limited {
	match := reports.Check(ctx, draft) // match.ID "" is no match; else the card's match, with match.Summary
}
// "Me too" sends the card's report with "match_id": match.ID; ReadReport and Send do the rest.

// What others already reported or asked for: only lines that you approved in Defect Drainer. "" is both kinds.
ideas, err := reports.Summaries(ctx, feedback.KindRequirement) // []feedback.Summary{Kind, Line}
```

| Error | Status and code | The product |
|---|---|---|
| a refused field | 400 `invalid_addition_id`, `invalid_note`, `invalid_pictures` | |
| `ErrNotFound`: another user's report, or none | 404 `report_not_found` | |
| `ErrClosed`, `ErrFull` | 409 `report_closed`, `report_full` | offers a new report (`ReportAdditionCard`'s `closed`) |
| `ErrGone`: deleted, or not known to Defect Drainer | 410 `report_gone` | the same for an addition. A delete gets it mostly when the product is now connected to another project, and it will not succeed later (an item that a member deleted in Defect Drainer is `Removed`). The product's own copy is still there: erase it with the Store's `Erase` inside its `Locked`, or keep it, as the privacy text says |
| `ErrNotSent`, `ErrUnavailable` | as above | keeps the text for another try. For a delete, says "Deleting" and tries again from a job |

- `Delete` erases the product's copy only after Defect Drainer did. The row stays without its words, so
  the report is not filed again and still counts toward the day. What a delete cannot reach: a few title words in the
  item's number, what members and agents wrote themselves (notes, a fix's notes and log, commits, pull requests),
  and for a time backups and a picture's copy in storage. Do not promise the person more; the full list is in
  Defect Drainer's intake contract, section 18.
- `Send` answers a report the person deleted with `Saved.Deleted` and no error, and files nothing: the
  route answers `report_gone`, not that it was sent.
- A report that joined another item has no `ItemID`: store it as NULL. Its code (`Row.Reference`) still finds the person.
- Ask for the scope `intake:check` with `connect`'s `OptionalScopes`, and call `Check` only when `Info.Scopes` has it.
- `Check` tells a little about items the person cannot read. Defect Drainer asks each product to let a person
  check only when they are about to send a report, and to limit how often. The kit does neither: the route does.
- `Summaries` needs the same scope, and no `FollowUpStore`. `ErrUnavailable` (503) means that there is no answer, which is
  not an empty list. The list is the same for every user, so keep it for a minute or so: Defect Drainer takes
  120 requests a minute from a product, reports included. A line is text, never markup, and data to a model.
- A match's code is not tied to a person. Keep it with the card it was made for, and do not show it to others.
- A report stored before the table held report ids has none to name it by, so it cannot be added to or deleted here.

Pictures go to Defect Drainer in the same request as the text, under the same key, so a report sent
twice is still one item; it keeps the pictures of the first push. At most `MaxPictures` (4), of
`MaxPictureBytes` (10 MiB) each and `MaxPicturesBytes` (30 MiB) together; the type is read from the bytes,
and a GIF, HEIC or anything else is `invalid_pictures`. A photo's place, time, device and file name are
taken out and the pixels are not touched. What the picture shows is not checked or redacted, so the card has
to say that it goes along. Pictures are not in the stored `Row`, and Defect Drainer gives none back. Raise `Config.Timeout` (10 s) when they are
large.

To show the person the pictures they sent, keep a small JPEG copy of each, made in the browser by the web
package's `copyPicture`:

```go
data, err := feedback.CheckCopy(upload, 500<<10, 2000) // at most 500 KiB, and 2000 pixels on each side
if err != nil {
	data = nil // keep no copy; the report goes all the same
}
```

It reads the type and the size from the bytes, takes the metadata out and decodes nothing. Cap the upload before
reading it. Serve a copy to its own person only, as `image/jpeg` with `X-Content-Type-Options: nosniff`, and delete
it with the report (`FollowUpStore.Erase`). A copy shows all that the picture showed, so the privacy text says that
it is kept.

The chat's tool is `feedback.ProposeTool(description, tell)`: it writes nothing and returns the
`Proposal` the card is drawn from. The product's Store (`Locked`, `Filed`, `Sent`, `Save`) passes
`feedbacktest.Run(t, harness)` against its own database, and `feedbacktest.RunFollowUps` when it has the further methods; a whole pgx store and its table are in
`server/feedback/feedbacktest/feedbacktest_test.go`, which runs both on Postgres.
`feedbacktest.NewDD(t)` stands in for Defect Drainer in a product's tests.

What the kit cannot check, for each product's adoption:

- The report route takes the signed-in session only, with `writecheck`; `ToolSend` files as the user
  its token belongs to. Take `From.UserID` from there, never from the request.
- A request names pictures by the product's own ids, or uploads them. Refuse an id that is not this
  user's, with the same answer as one that does not exist, and cap an upload's size before reading it.
- Offer `ToolPropose` and `ToolSend` only while the product is connected.
- Defect Drainer gets the route and what `Context` returns as the product gives them, after `Redact`
  for the route. Neither may name or number a person, or hold a code or a token: send
  `/chat`, not `/users/42` or `/invite/<code>`. The kit cuts the route's query and fragment only.
- `Send` finishes after the person has gone, within three times `Timeout`. A host that stops the
  handler at once needs that long to finish it.
- An AI app's retry of `ToolSend` past midnight UTC gets a new `DraftID` and files a second item.
- The push runs inside the Store's transaction, so a slow Defect Drainer holds one database connection
  per waiting report for up to `Timeout`.
- The push is work outside the database: when a report waits in `approval`, call `Send` after
  `Approve` returns, not in `Apply`.

`uistream`, `agent` and `turns` run an app's chat turn; the app keeps its request body, prompts,
tools, model choice and stored format, and its own routes. The model adapter is a separate
module, `server/llm`, so that a console that never talks to a model does not carry a model SDK.

```go
import (
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/turns"
	"github.com/more-than-code/product-kit/server/uistream"
)

registry := &turns.Registry{Store: stopStore} // the product's table, see package turns

// POST /api/chat: the client sends a UUID turnId with the turn.
ctx, done := registry.Start(context.WithoutCancel(r.Context()), userID, turnID)
defer done()
sw := uistream.New(w)
out := agent.Run(ctx, model, tools, sw, agent.Options{}) // model: one per turn
saveTurn(userID, turnID, sw.Chunks(), out)                 // out.UsagePartial: a cut-off call

// A tool whose result the model should see cut down or wrapped, not as streamed:
lookup := agent.Tool{Name: "lookup", Schema: schema, Run: runLookup,
	ModelOutput: func(c agent.Call, out any) string { return wrapUntrusted("tool:"+c.Name, c.ID, out) }}
// ModelOutput covers this turn's calls; replaying stored results on a later turn, call it yourself.

// A tool that puts a question to the person ends the turn once it has run:
ask := agent.Tool{Name: "askUser", Schema: schema, Run: runAsk,
	EndsTurn: func(out any) bool { return out.(askResult).OK }}

// Bound each step (its model call and tools), and lock the tools with a note
// after a repeated failure; the last step is locked whatever PrepareStep says.
opt := agent.Options{
	StepTimeout: 120 * time.Second, // ends as EndDeadline, out.Err == agent.ErrStepTimeout
	PrepareStep: func(s agent.StepInfo) agent.StepPlan {
		if tool := repeatedFailure(s.Steps); tool != "" {
			return agent.StepPlan{Final: true, Note: "Do not call " + tool + " again this turn."}
		}
		return agent.StepPlan{}
	},
}

// POST /api/chat/turns/{turn}/stop
here, err := registry.Stop(r.Context(), userID, turn) // cancels here, flags for other instances
```

The stream and the tool results the model gets are JSON as `JSON.stringify` writes it: `<`, `>`
and `&` are not escaped. Go still escapes U+2028 and U+2029 in a string; a port that must match
Node byte for byte returns a `jsjson.Object` from `Run`, whose bytes are kept. `Tool.SchemaJSON`
holds a schema as written, keys in order; `server/llm` (v0.4.0 on) sends it in place of `Schema`. `server/llm` (v0.5.0 on) adds a `PrepareStep` note to the conversation and keeps it: a system message after it where the model takes one, else a text block ending the last user message.

The Claude adapter is its own module, so only an app that talks to a model carries the SDK:

```
go get github.com/more-than-code/product-kit/server/llm@v0.1.0
```

```go
import (
	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/server/llm/anthropic"
)

model := &anthropic.Model{
	Client: client, ModelID: "claude-haiku-5-5", System: system, Effort: sdk.OutputConfigEffortLow,
	MaxTokens: 16000, WebSearchMaxUses: 2,
	Messages: history, // the app maps its own request body to []sdk.MessageParam
	ServerToolOutput: func(r anthropic.ServerToolResult) any { // optional: the client's shape
		if res, ok := anthropic.WebSearchResults(r.Content); ok && r.Type == "web_search_tool_result" {
			return map[string]any{"sources": res}
		}
		return anthropic.DefaultServerToolOutput(r)
	},
}
```

The same `Model` runs one call outside a turn (a title, a recap, a JSON answer): no tools, the
text and the usage back, each text delta to an optional callback. `Fallbacks` asks the API to
answer a refused call from another model (not sent for Haiku, which has none); `RefusalText` ends
a refused chat step with that text and finish reason `content-filter`; `SystemBlocks` replaces
`System` so the parts that change every turn can follow the cached ones:

```go
model := &anthropic.Model{
	Client: client, ModelID: "claude-sonnet-5-5", Effort: sdk.OutputConfigEffortLow,
	MaxTokens: 4000, Fallbacks: true,
	SystemBlocks: []anthropic.SystemBlock{
		{Text: persona + toolRules, Cache: true}, {Text: person, Cache: true}, {Text: turnLines},
	},
	Messages: []sdk.MessageParam{sdk.NewUserMessage(
		sdk.NewImageBlockBase64("image/jpeg", photo), sdk.NewTextBlock("Read the page."),
	)},
}
reply, err := model.Call(ctx, nil) // or a func(delta string) to stream the text
// reply.Text, reply.Refused, reply.Finish, reply.Model and reply.Usage for the meter;
// reply.CutOff and reply.Bytes when ctx ended or the call failed.
```

`Call` is for a single call, so it sends no cache mark for the conversation or `System`: a cache
write that is never read back costs 1.25 times the input. Set `Cache` on a `SystemBlock` only for a
prefix that many calls share within the cache's five minutes.

A client that leaves does not end a turn, so `Run` must get a context cut loose from the request.
On Vercel the function's maximum duration (800 s) is a project setting; `Run` ends the turn itself
at 780 s with an `abort` part, which a client reads as an interrupted turn instead of a broken
stream. `scripts/uistream-conformance` reads every golden stream under `server/` with each `ai`
version listed in its `package.json`; an app that raises `ai` adds its version there first.

The module's `go` directive stays at or below the lowest product's, so adopting it never forces
a Go upgrade.

UI, installed from the built tarball on the tag's GitHub release (no package registry, no git
and no build step needed; works with pnpm 10 and later, with one setting from pnpm 11 below):

```
pnpm add https://github.com/more-than-code/product-kit/releases/download/web/v0.2.1/more-than-code-product-kit-web-0.2.1.tgz
```

pnpm records the URL and an integrity hash in the lockfile, so `pnpm install --frozen-lockfile`
works in CI and in image builds that have only Node and pnpm. To upgrade, change both version
numbers in the URL.

Two install settings to check:

- **pnpm 11 and later, `minimumReleaseAge`.** pnpm 11 checks every package's release age against
  the npm registry, where the kit is not published, so a frozen install fails with
  `ERR_PNPM_MINIMUM_RELEASE_AGE_VIOLATION` (registry 404). Exclude the kit in the product's
  `pnpm-workspace.yaml`; pnpm 10 ignores the setting:

  ```yaml
  minimumReleaseAgeExclude:
    - '@more-than-code/product-kit-web'
  ```

- **No git URL in the lockfile.** Install the release tarball as above, never the git form
  (`github:more-than-code/product-kit#…`). Where SSH to GitHub works, pnpm can lock the git form as
  `repo: git@github.com:more-than-code/product-kit.git`, and a CI runner without GitHub SSH then
  fails the frozen install with "Host key verification failed". After adding or upgrading the
  kit, `grep -n 'product-kit' pnpm-lock.yaml` should show only the
  `https://github.com/more-than-code/product-kit/releases/download/…` tarball URL.

```ts
import { cn } from '@more-than-code/product-kit-web';
import { Button } from '@more-than-code/product-kit-web/button';
import * as Table from '@more-than-code/product-kit-web/table';
```

The main entry also has the CSRF helper for writes to the product's own API. The header name is
the product's (`X-Example-CSRF`, say); writes (any method but GET and
HEAD) get `header: 1`, and reads are left alone. Response handling stays in each product.

```ts
import { csrfFetch, withCsrf } from '@more-than-code/product-kit-web';

const apiFetch = csrfFetch('X-Example-CSRF');           // wraps the global fetch, or pass a load's fetch
const res = await fetch('/api/x', withCsrf('X-Example-CSRF', { method: 'POST', body }));
```

List pages and confirms (`web/v0.4.0`), each its own entry point, styled with token names and
`max-sm:` classes only, so a product adds no CSS:

| Entry | What it is |
|---|---|
| `/bottom-sheet` | `BottomSheet`: a bottom sheet (85% high at most, safe-area padding, 44 px close button). `trigger` snippet optional; without it bind `open`. |
| `/confirm` | `Confirm`: asks before a destructive action. `open` (bindable), `title`, `message`, `details`, `confirmLabel`, `onconfirm` (buttons wait while it runs; the caller closes it), `busy`, `confirmDisabled`, `focusCancel`, `holdOutside`, `oncancel`, and from `web/v0.30.0` `onCloseAutoFocus(event)` (prevent the default to focus something else when what opened it is gone). A centred dialog, pinned to the bottom below 640 px. From `web/v0.49.1` a long unbroken name wraps in it. A label in `details` may break inside a word to fit, so give a short label that sits in a row beside its field `shrink-0`. |
| `/data-table` | `DataTable`: columns (`key`, `label`, `value`, `sortable`, `compare`, `firstDir`, `numeric`, `srLabel`, `phoneTitle`, `class`, `searchable`, `searchValue`, `interactive`), `rows` (already filtered by the page), `rowKey`, `label`, `cell` snippet, bindable `sort` with `defaultSort`, `empty` (text or snippet)/`emptyFiltered`/`total`. Header buttons with `aria-sort`; below 640 px rows stack and a Sort button opens a bottom sheet (`stack={false}` keeps the table). From `web/v0.5.0`, all optional: paging (`pageSize`, `pageSizes` for "Rows per page", bindable `page` from 1, back to 1 when the sort, the page size or `resetOn` (the page's search and filter values) changes; a refresh of the rows keeps the page, shown clamped into range), selection (`selectable`, bindable `selected` set of row keys; the header checkbox covers the page) and row click (`onrowclick`, `rowLabel`, `activeKey`; Enter and Space too). From `web/v0.9.0`: detail rows under a row (`detail` snippet, bindable `expanded` set of row keys, or `ontoggle` to keep the open rows yourself; `expandable`, `expandLabel`): a leading arrow with `aria-expanded`/`aria-controls` toggles it, and so does a click on the row background when there is no `onrowclick`; the closed detail row stays in the page, `hidden`; the pager counts rows, not details. Column `hideBelowSm` hides a column below 640 px (for `stack={false}`); the detail then spans the columns on view. From `web/v0.14.0`: `stack={false}` keeps the phone Sort button, listing the hidden columns too; `rowOpenLabel` names a clickable row apart from `rowLabel` (which still names its checkbox, "Select …", and arrow); stacked rows keep an `interactive` field whose value is blank, give links in the title and fields a 44 px tap height (from `web/v0.21.1` not a Badge link, which keeps its pill height), and let `truncate` text wrap. Also `sortRows`, `nextSort`, `ariaSort`, `stackKinds`, `searchRows` (every word must match), `pageRows`, `rangeLabel`, `toggleKey`, `setPage`, `pageState`, `rowClickToggles`, `detailSpans`. From `web/v0.23.0`: `phoneMore` puts `LoadMore` in place of the pager below 640 px (the list grows by a page a tap, back to one page whenever `page` would go back to 1), with `moreLabel` and `moreText(shown, count)`. From `web/v0.102.0`: a short list at every width, where `limit` shows the first rows in the table's order, then a button that opens the whole list in place, with the pager when `pageSize` splits it, on the page that `page` names, 1 unless the product sets it ("Show 6 more", or "Show all" with pages); `keep(row)` names rows the short list shows too, such as one still running (in the open list they page like the rest); the open list stays open, and a `page` above 1 at the start opens it. Sort newest first (`defaultSort`) for "the latest". Also `firstRows`. A column's `tip` explains it behind a help icon by its heading (see "Heading tips" below). |
| `/filter-bar` | `FilterBar`: bindable `query`, `searchLabel`, `toggles` and `fields` snippets, `changed`, `count`/`total` (a live "N of M"), `active` + `onclear`. Below 640 px the fields move into a "Filters (n)" bottom sheet. |
| `/star-toggle` | `StarToggle`: bindable `pressed`, `onchange`, `labelOff`/`labelOn`; filled star when on. The product stores the star. |
| `/url-filters` | `urlFilters(defaults, { prefix?, debounce? })`: filter values kept in the URL (defaults left out, other params kept, written with `goto` replaceState, keepFocus, noScroll, debounced 250 ms). Also `readParams`, `writeParams`, `parseSort`, `formatSort`. Imports `$app/*`, as `/section-nav` does. |

**Heading tips.** When a column or its actions need explaining, explain it once at the heading, not on
every row. In a `DataTable`, give the column a `tip`; the table does the rest, on a phone too:

```ts
{ key: 'from', label: 'From', value: (r) => r.from, tip: 'Who asks for this skill.' }
```

In a plain `Table`, put a `HelpTip` (`/help-tip`) in the heading. If its rows stack on a phone, so the
headings are hidden there, put `ColumnTips` above it with the same texts; it shows below 640 px only.

```svelte
<script lang="ts">
	import { ColumnTips, HelpTip } from '@more-than-code/product-kit-web/help-tip';
	const tips = { from: { label: 'From', text: 'Who asks for this skill.' } };
</script>

<ColumnTips tips={[tips.from]} />
<Table.Root stackLabels>
	…<Table.Head aria-label={tips.from.label}>{tips.from.label} <HelpTip label="About From" text={tips.from.text} /></Table.Head>…
</Table.Root>
```

The `aria-label` keeps the icon's name out of the heading a screen reader repeats for each cell. A
line break in a text starts a new line.

**Long text in rows.** A description in a table row goes in `ClampText` (`/clamp-text`), so every row has the
same height: two lines at most, then "…". A shorter text, or an empty one, keeps the height of two lines from
640 px up. Where the text is cut, resting the mouse on it or reaching it with the Tab key shows all of it, and
a tap, a click, Enter or Space keeps it open. Text that fits is plain text.

```svelte
<Table.Cell class="whitespace-normal">
	<a href={`/skills/${r.name}`}>{r.name}</a>
	<ClampText text={r.summary} class="text-xs text-muted-foreground" />
</Table.Cell>
```

- Render it for a row without a description too (`text=""`), or that row is shorter than the others.
- From 640 px its column is never narrower than its longest text, up to 224 px (from `web/v0.51.1`). For more, set
  the column's own `min-w-*`.
- In a row that opens on click (`DataTable`'s `onrowclick`), a click or a tap on the text opens the row, so what
  opens must show the whole text. A clickable row in a plain `Table` gets this with `data-opens-row` on the row.
- Below 640 px, stacked rows keep the two lines (text cut with `truncate` wraps there instead).
- Never cut an error or a warning: leave those as plain text.
- It is for a short description. A text longer than a screen needs a page of its own: the keyboard cannot scroll
  the tip.

The root entry also exports `phone` (`phone.current` is true below 640 px), `tapToOpen`,
`forcePhone` (tests), `watchKeyboard` (keeps `--keyboard-inset` so `Confirm` sits above a phone
keyboard; optional) and the bottom-sheet row classes `SHEET_ROW`, `SHEET_HEADING`, `SHEET_RULE`.

```svelte
<script lang="ts">
	import { DataTable, type Column } from '@more-than-code/product-kit-web/data-table';
	import { FilterBar } from '@more-than-code/product-kit-web/filter-bar';
	import { parseSort, formatSort, urlFilters } from '@more-than-code/product-kit-web/url-filters';

	const f = urlFilters({ q: '', sort: 'loads:desc' });
	const shown = $derived(rows.filter((r) => r.name.includes(f.values.q)));
</script>

<FilterBar bind:query={f.values.q} searchLabel="Search skills" count={shown.length} total={rows.length}
	active={f.changed() > 0} onclear={() => f.reset()} />
<DataTable rows={shown} total={rows.length} {columns} rowKey={(r) => r.name} label="Skills"
	empty="No skills yet." emptyFiltered="No skills match."
	bind:sort={() => parseSort(f.values.sort), (s) => (f.values.sort = formatSort(s))} />
```

The theme switch (`web/v0.5.0`), entry `/theme`: three states (System, Light, Dark), System by
default, `class="dark"` and `color-scheme` on `<html>`, the choice in `localStorage` under the
product's key. Call `createTheme` once in the root layout and put `ThemeSwitch` in the account
menu. Copy the package's `theme-init.js` (export `@more-than-code/product-kit-web/theme-init.js`)
into `static/` and load it before first paint with the same key; keep a test that the copy equals
the package's file.

```svelte
<!-- app.html <head> -->
<script src="%sveltekit.assets%/theme-init.js" data-key="example.colorMode"></script>

<!-- +layout.svelte -->
<script lang="ts">
	import { ThemeSwitch, createTheme } from '@more-than-code/product-kit-web/theme';
	const theme = createTheme({ key: 'example.colorMode' });
</script>
<ThemeSwitch {theme} />
```

A product whose tokens use `light-dark()` declares `@custom-variant dark (&:where(.dark, .dark *));`
so Tailwind's `dark:` follows the class, and its tokens follow the `color-scheme` the kit sets.

The app frame (`web/v0.6.0`): entries `/app-shell` and `/account-menu`. Arrangement only; the org
and project menus, the bell and start-up logic (who is signed in, which project) stay in the product.

| Entry | What it is |
|---|---|
| `/app-shell` | `AppShell`: skip link, header (snippets `brand`, `context` for the org and project menus, `actions` for the bell, `account`; from `web/v0.84.0` `assistant`, the button of the product's assistant: see "The header's icons"), page navigation, `<main id="content">`, optional `footer`. Props `nav` (`NavItem[]`: `href`, `label`, `icon` (required: the phone bar shows it), `short?`, `group?`: consecutive items with the same group form a section, divided on the tabs and listed under its heading there and in the More sheet; the bottom bar ignores it), `pathname`, `isCurrent?`, `barMax` (5), `width` (`wide`, 1152 px, the default, or `full`; `6xl` is the older name of `wide`; see "Page width"), and from `web/v0.52.0` `bare`: only the brand and the page, for a page that asks for one decision (see "Approve pages"). Below 640 px the header is one sticky row. Also `AppNav` alone, `splitNav`, `groupNav`, `isCurrentPath` (a page and the paths below it; `/` only itself), `BAR_MAX`. |
| `/account-menu` | `AccountMenu`: `user` (`name`, `detail?`, `avatarUrl?`: https, or from `web/v0.78.0` a path on the app's own origin; initial as fallback), `links` (`href`, `label`, `icon`, `meta?`), `extra` snippet (called with `"menu"` or `"sheet"`), `i18n` (shows a Language row, `web/v0.31.0`), `theme` (shows `ThemeSwitch`), `onsignout`. Its button is the avatar alone, with the name as its tooltip and at the top of the menu (before `web/v0.84.0` the name stood beside it from 640 px): a dropdown from 640 px, a bottom sheet below. Also `avatarSrc`, `avatarInitial` and `Avatar` (`name`, `src`, `class` for the size; `web/v0.78.0`): the round picture or initial alone. |

`AppNav` is a row of tabs under the header from 640 px; below, a bottom tab bar (icon over
label, never scrolling, the first four and "More" past five, safe-area padding). With no items it
renders nothing. `main` gets bottom padding for the bar on phones.

```svelte
<script lang="ts">
	import { page } from '$app/state';
	import { AppShell } from '@more-than-code/product-kit-web/app-shell';
	import { AccountMenu } from '@more-than-code/product-kit-web/account-menu';
	import { createTheme } from '@more-than-code/product-kit-web/theme';
	const theme = createTheme({ key: 'product.theme' });
</script>

{#snippet brand()}<a href="/">…</a>{/snippet}
{#snippet context()}<OrgMenu /><ProjectMenu />{/snippet}
{#snippet actions()}<NotificationsBell />{/snippet}
{#snippet account()}<AccountMenu user={me} {links} {theme} onsignout={signOut} />{/snippet}

<AppShell {brand} {context} {actions} {account} nav={pages} pathname={page.url.pathname} width="wide">
	{@render children()}
</AppShell>
```

#### The header's icons

The right side of the header holds icons only, in every product and at every width, in this order: the
assistant, the bell, the account. They have one size, no word beside them, and each has a spoken name and a
tooltip. A touch screen shows no tooltip, so an icon has to be plain without one.

- **The assistant** (from `web/v0.84.0`): `AppShell`'s `assistant`, `{ label, icon, open, onclick }`. `label` is
  its spoken name and tooltip, and the title of its panel, so the person meets one name: "Assistant". `icon` is
  a line icon in the text's colour, such as a variant of the product's logo; the header sets its size. Leave
  `assistant` out for a person who has none. This is the only button that opens it: a page does not repeat it.
- **The bell**: `NotificationsBell` in `actions`. Anything else a product puts there is an icon button too
  (`Button` with `variant="ghost"` and `size="icon"`, an `aria-label` and a `title`).
- **The account**: `AccountMenu` in `account`.

```svelte
<AppShell
	{brand} {context} {actions} {account} nav={pages} pathname={page.url.pathname}
	assistant={user.hasAssistant ? { label: 'Assistant', icon: AssistantIcon, open, onclick: () => (open = !open) } : undefined}
>
	{@render children()}
</AppShell>
<ChatPanel bind:open {session} title="Assistant" pages={[{ href: '/help/chats', label: 'My chats' }, { href: '/help', label: 'Send a report' }]} />
```

#### Help and feedback, My reports and My chats

`/help-page` (from `web/v0.84.0`) has the arrangement of Help and feedback and of My chats; My reports is made of parts, below. The words of the page, the data and the
routes are the product's.

| Export | What it is |
|---|---|
| `HelpPage` | `title`, `subtitle`, `before` (snippet above the title, for `Breadcrumbs`), `reports` and `chats` (`{ href, label }` each, the buttons to My reports and My chats beside the title; leave out `chats` for a person without an assistant, and `reports` where the product takes none), `form` (snippet: `ReportCard`). The form is in the first view. The page has no button for the assistant, and lists neither the reports nor the chats: those lists grow, and what stands under a list is hard to reach |
| `ChatsPage` | The person's own chats, view only: `title`, `subtitle` (who can read them, how long they are kept), `before`, `chats` (`PastChat[]` of `{ id, title, updatedAt }`, newest first, or `null` while loading), `failed`, `formatDate`, `onretry`, `onopen(chat)` and `ondelete(chat)`. Delete asks first. `onopen` and `ondelete` reject when they fail, and the page says so; after a delete the product takes the chat out of `chats` |

```svelte
<ChatsPage
	title="My chats"
	{chats} {failed} {formatDate}
	onretry={readChats}
	onopen={async (chat) => {
		const messages = await readChat(chat.id);
		session.clear(); // ends a reply that is still being written, or it would replace the opened chat
		session.messages = messages;
		openedId = chat.id;
		open = true;
	}}
	ondelete={async (chat) => {
		await deleteChat(chat.id);
		if (chat.id === openedId) {
			session.clear();
			openedId = undefined;
		}
		chats = chats.filter((c) => c.id !== chat.id);
	}}
/>
```

Two things stay the product's. The next question has to go to the opened chat: `ChatSession` sends no chat id, so add
`openedId` in its `body` (and forget it in `onnew`, which then also calls `session.clear()`). And a deleted chat that is open in the panel is cleared there, as above.

**My reports is a page of its own**, one step below Help and feedback, as My chats is. The kit has no component for it:
it is a `PageHeader` and a `ReportList` with `level={2}`, as wide as the form:

```svelte
<PageHeader title="My reports" subtitle="What you sent, and what you added to it.">
	{#snippet before()}<Breadcrumbs items={[{ label: 'Help and feedback', href: '/help' }, { label: 'My reports' }]} />{/snippet}
</PageHeader>
<div class="max-w-prose">
	<ReportList level={2} {load} {formatDate} {actions} … />
</div>
```

In `actions`, `ReportAdditionCard` adds to a report. Once the report is closed, its button sends what was written as a
new report, right there: `onnewreport` posts the note and the pictures with the closed report's title and kind and a new
id (the same one on every try), and sets `status` as for `onsend`. The note is `""` when only pictures go, and a new
report needs details: send the title there. When it was sent, give `sentText` the words for a new
report and call `reload`, so that it shows at the top of the list. Nobody has to find a form and type it again.

Each primitive has its own entry point (`/alert`, `/alert-dialog`, `/badge`, `/breadcrumb`, `/button`, `/card`,
`/checkbox`, `/collapsible`, `/dialog`, `/dropdown-menu`, `/input`, `/input-group`, `/label`,
`/popover`, `/radio-group`, `/select`, `/separator`, `/sheet`, `/sidebar`, `/skeleton`, `/sonner`,
`/switch`, `/table`, `/tabs`, `/textarea`, `/toggle`, `/toggle-group`, `/tooltip`) with
the same exports as the shadcn-svelte copy it replaces, so adopting one is an import change.
`/dialog`, `/textarea`, `/input-group`, `/collapsible` and `/radio-group` arrived in `web/v0.7.0`; `/dialog` and `/input-group` use the kit's own `button`, `input` and `textarea`,
so a product that adopts them drops its local copies of those too. `/radio-group` styles the
checked item with Tailwind's `data-checked:` variant, like `/checkbox`: the product's CSS supplies
it (shadcn-svelte's `tailwind.css`, or `@custom-variant data-checked (&[data-state=checked]);`).
Touch targets (`web/v0.10.0`): below 640 px (`max-sm:`) every kit `Button` is at least 44 px
tall and wide, and its icon sizes (`icon`, `icon-xs`, `icon-sm`, `icon-lg`) are 44 x 44, so the
dialog and sheet close buttons, the sidebar trigger and `InputGroup.Button` (whose `InputGroup`
is then 44 px tall) meet the touch-target size without product CSS. Wider screens keep the
desktop sizes. The filter bar's clear button stays 40 px, inside its 44 px field.

`/native-select` (`web/v0.15.0`) is shadcn-svelte's native select, a real `<select>` for forms: the
phone's own picker, the keyboard and form validation come from the browser, with no popover. It
has the kit input's look, and below 640 px it is 44 px tall with 16 px text. Exports `Root`,
`Option` and `OptGroup` (also as `NativeSelect`, `NativeSelectOption`, `NativeSelectOptGroup`);
`bind:value` is a string, options are children, `size` is `default` or `sm`, and `class` goes on
the wrapper (`w-fit` by default; pass `class="w-full"` in a form). Use `/select` for a styled
popover list.

Beside an `Input` with its own height or background, pass the same classes as `selectClass`
(`web/v0.57.0`), which goes on the select itself:
`<NativeSelect class="w-full" selectClass="h-10 bg-card dark:bg-card dark:hover:bg-card">`. Width and
margin stay in `class`: on the select, a margin moves it away from its arrow. Whatever `selectClass`
holds, the arrow keeps its room (`pr-8`), and an `h-*` or `text-*` leaves the 44 px and 16 px below
640 px as they are. An `h-*` needs the default `size`. In the dark theme the select lightens on
hover and the input does not, hence `dark:hover:`. The kit's `Input` has no phone height of its own,
so below 640 px give it `max-sm:h-11` to match the select.

More generally, the primitives use shadcn-svelte's `data-*` shorthand variants (`data-open:`,
`data-closed:`, `data-checked:` and the like) for bits-ui's `data-state`; the product's CSS defines
them, as `shadcn-svelte/tailwind.css` does.

`/sidebar` (`web/v0.8.0`) is shadcn-svelte's sidebar for a personal app's frame;
a console uses `/app-shell` instead, and the two never share a page. Below
768 px it opens as a sheet; that breakpoint differs on purpose from the
kit's 640 px phone helpers. From 768 px it stays expanded: `setOpen` does nothing
there, so `collapsible`, `Sidebar.Trigger` and `Sidebar.Rail` only act on phones; show the
trigger below `md` only (`class="md:hidden"`). Two props beyond shadcn-svelte's, on
`Sidebar.Root`: `menuLabel` (required; the phone sheet's accessible title, in the product's
words) and `showCloseButton` (passed to the sheet). The sheet keeps shadcn's `[&>button]:hidden`,
so its own close button never shows: with `true` it is in the DOM but `display: none`,
with `false` it is left out, for an app that renders its own translated close. The width is
16rem; a product sets its own with `style="--sidebar-width: 16.5rem"` on `Sidebar.Provider`. It
uses the kit's `sheet`, `tooltip`, `skeleton`, `separator`, `input` and `button`, so a product
adopts those with it.
`/sonner` needs `svelte-sonner` (an optional peer dependency; only products that show toasts
install it). Its `Toaster` follows the `dark` class on `<html>`; pass `theme` to override. Primitives only one product uses stay in that
product, added with `shadcn-svelte add` as before.

Page pieces (`web/v0.13.0`), each its own entry; every word is a prop with an English default:

| Entry | What it is |
|---|---|
| `/command` | shadcn-svelte's command menu, on the kit's `dialog` and `input-group` |
| `/empty` | shadcn-svelte's empty primitive, which `EmptyState` uses |
| `/copy-button` | `CopyButton` (`value`, `label`, `iconOnly`, `tip`, `icon`, `copiedLabel`, `failedLabel`, `onResult(copied)`): says Copied, or that the copy failed and to copy by hand; `copyText(value)` for copies without a button |
| `/secret-once` | `SecretOnce` (`id`, `label`, `value`, `note`, `ondismiss`, labels): a value the server shows once, a read-only field that selects on focus, a copy button, a warning and Done; the value lives only in the component. From `web/v0.22.0` Done is an outline button, `donePrimary` makes it primary and `oncopy(copied)` reports each copy, so the product can make Done primary once everything is copied |
| `/notice` | `Notice` (`tone` info, warning, error or success, `text` or children, `onclose`, `closeLabel`): an icon per tone; errors are `role="alert"`, the rest `role="status"` |
| `/notice` | `NoticeList` (`web/v0.48.0`): a page's standing notice with many lines, kept short, where `Notice` says one thing. `items` (`{ text, advice? }`) need action and stay in view, the first `limit` (3) and then "Show 4 more". `info` (`{ summary, lines }`) needs none: `summary` is one line with its count, and "Show details" opens `lines`. With items it is a warning, with only `info` a quiet box, with neither nothing. The product decides which is which and writes all the text. Also `showDetailsLabel`, `hideDetailsLabel`, `showMoreLabel(count)`, `class`. It is not a live message (`role="note"`): for what just happened, use `Notice`. On a page that goes from one record to the next, wrap it in `{#key id}`, or the next record's notice starts as open as the last one was left |
| `/org-switch` (`web/v0.37.0`) | `OrgSwitch` (`orgs` of `{ id, name, personal, verified }`, `value`, `onswitch(id)`, `label`, `showLabel`, `disabled`, `class`): the current organization and the switch to another, a real select. The person's account comes first, by the email address or username they signed up with. It moves when `value` does, so the product may ask first. Nothing shows for fewer than two. See "Organizations" below |
| `/handle-field` (`web/v0.37.0`) | `HandleField` (`bind:value`, `name`, `label`, `current`, `gitHub`, `verified`, `error`, `disabled`, `bind:ref`): the name box of an account or organization, with the rule and the server's refusal in words. `orgErrorText(error)` is the sentence for every refusal of `server/handle` and `server/org`; `HANDLE_MAX` and `HANDLE_PATTERN` are the rule for the browser |
| `/move-project` (`web/v0.39.0`) | `MoveProject` (`name`, `orgs`, `preview(orgId)`, `move(orgId)`, `onmoved(orgId, result)`, `blockerText(kind, count)`, `note`, `disabled`, `class`): the choice of an organization and the dialog that moves a project there. See "Organizations" below |
| `/project-people` (`web/v0.81.0`) | `ProjectPeople`: who can open a project and as what, with adding, roles, removal and leaving. `ProjectVisibility`: who in the organization can open it. `MemberList`: an organization's members. `AccountToOrg`: the button and dialog that turn the person's account into an organization. `projectErrorText(error)` is the sentence for every refusal of `server/project`. See "A project's people" below |
| `/agent-progress` | `AgentProgress` (`action`, `idle`, `since`, `class`): what an agent is doing while its turn runs, on one line whose words change in place: three moving dots in `primary`, the action, and the time so far ("11s", "1m 05s"). Put it last in the reply that is streaming, right under what the agent has written and shown so far, so it moves down as more arrives and is the first line when there is nothing yet. Mount it for the whole turn and remove it when the turn ends. `idle` (required) shows when there is no action to name; the dots say it is running, so the words need no "…". `since` is when the turn began, in ms; without it the count starts when the line appears. `currentAction(parts, label)` gives `action` from the reply's AI SDK parts: the newest tool call still running, else the last one until the answer's text starts. `label(tool, input)` returns the product's words, or `undefined` to leave the line on `idle`. It announces each action politely, never the time, so drop any other "responding" status |
| `/chat` (`web/v0.76.0`) | `Chat` (`session`, `placeholder`, `notice`, `hint`, `maxLength`, `intro`, `starters`, `toolLabel`, `cards`, `links`, `problemText`, `problemActions` and more): a chat with a product's agent: the conversation, the box, Send and Stop, and every way a reply can end. `ChatPanel` (`open`, `title`, `newLabel`, `onnew`, `pages`, and all of `Chat`'s): the same beside the page, or over the whole screen on a phone. `ChatSession`: the conversation itself, over the product's own route. `ChatMessages` and `ChatComposer` are the two halves. Needs `ai`, `marked` and `dompurify`. See "A chat with the product's agent" below |
| `/dictation` (`web/v0.86.0`) | `Dictation`, `DictationButton`, `DictationStatus`, `dictationSupported`: a microphone for a text field of your own, by the browser's speech recognition. The chat and the report cards have it as their `dictation` prop. See "Dictation" below |
| `/verified-badge` (`web/v0.56.0`) | `VerifiedBadge` (`verified`: `{ kind: 'github', name }`, `{ kind: 'operator', by }` or `null`; `class`): the check mark after the name of a verified organization, with a tip that says what was proved. Its colour is `--color-info`. See "Organizations" below |
| `/help-tip` (`web/v0.50.0`) | `HelpTip` (`label`, its accessible name; `text` or children; `icon`, a snippet in place of the question mark; `class`): a help icon beside a title, a field or a table heading. Hover or keyboard focus shows the text; a click, a tap, Enter or Space keeps it open until a second press, Escape or a press outside. Use it where a person has to be able to read the explanation on a phone: `Tooltip` does not open by tap. It stays usable in a disabled fieldset, and one tip is open at a time. The Tab key reaches a link in children last on the page, so prefer plain text. `ColumnTips` (`tips` of `{ label, text }`, `label`, `class`): one button, below 640 px only, that opens a table's heading tips in a bottom sheet (see "Heading tips" above) |
| `/clamp-text` (`web/v0.51.0`) | `ClampText` (`text`; `class` for its size and colour, `text-sm` by default, and `sm:min-h-0` to drop the room kept for a second line): a text cut to two lines, with the whole of it by hover, tap or keyboard when it is cut (see "Long text in rows" above). One tip is open at a time, together with `HelpTip` |
| `/text-diff` | `TextDiff` (`before`, `after`, `label`, `words`, `context`, `class`): what changed between two versions of a text, line by line in one column, with long unchanged runs folded. Also `lineDiff`, `diffHunks`, `diffChanged` and `lineEndingsDiffer` for a view of your own. See "What changed between two texts" below |
| `/version-history` (`web/v0.63.0`) | `VersionList` (`versions`, `more`, `onmore`, `oncompare`, `onrestore`, snippet `badges`, `formatDate`, `class`): a record's saved versions, newest first, with Compare and Restore on the row; Restore asks first. `VersionCompare` (`versions`, `more`, `text(number)`, bindable `from` and `to`, `label`, `words`, `formatDate`, `class`, `diffClass`): what changed between two of them. Also `byText` and `restoreErrorText`. See "A record's versions" below |
| `/comments` (`web/v0.65.0`) | `createComments(api)`: one record's comments over the product's six routes, with `load()`, `open`, `closed` and `openOn(anchor)`. `CommentPanel` (`comments`, `line(anchor)`, bindable `anchor`, `version`, `audiences`, `onshow`, `oncompare`, `formatDate`, `class`): a box for a new comment, the open threads, those on lines that are gone, and the closed ones on a press. `CommentButton` (`line`, `count`, `pressed`, `onclick`, `class`): the button beside a line, with its open count. Also `quoteOf` and `commentErrorText`. See "Comments beside a record" below |
| `/tip-card` | `TipCard`: one tip about the product, where `Notice` reports a state. `icon` (required, a snippet), `text` or children, `onrollup` with `rollUpLabel` (required together: the double up arrow), `onclose` with `closeLabel`, and `compact` for a header bar of fixed height (no border or background, small text, at most two lines; at least 44 px tall on a phone, for the buttons). Other attributes, `class` and `style` go on the card. The text is `card-foreground`, or `foreground` when compact; the icon and arrow are `warning`. With a `title` (`web/v0.47.0`) it introduces a feature the first time: the title is a heading (`level` 2, the default, or 3), the text sits under it in `muted-foreground`, and `actions` is a snippet with one or two kit `Button`s, the main one and then a `variant="outline"` one. That card is a region named by its title, not a live message, and is never `compact`. The product keeps which tip shows, for how long, whether it was closed, and any fade or roll |
| `/state` | `LoadingState` (`label`), `ErrorState` (`message`, `title`, `onretry`, `retryLabel`; from `web/v0.18.0` `details` behind a closed disclosure named by `detailsLabel`, and `variant="default"` for a calm card instead of the red one), `EmptyState` (`title`, `description`, `icon`, `action`, a dashed card) |
| `/row-menu` | `RowMenu` (`id`, `label`, `items`, `subject`, `drop`, `disabled`, `keepSlot`): a row's ⋯ menu, a dropdown from 640 px up and a bottom sheet on phones; an item is `{ key, label, icon, onselect, href, destructive, disabledReason, phoneOnly }` or `"separator"`; the action runs after the menu closes, `href` items are links, and a click never reaches the row |
| `/row-action` | `RowAction` (`label`, `icon`, `tip`, `destructive`, `onclick`, `href`, `blockedReason`, `trigger`, `type`, `name`, `value`): an icon button with a tooltip; a blocked action stays focusable and says why; a click, on a `disabled` action too, never reaches the row |
| `/page-header` | `PageHeader` (`title`, `headingId`, `level`, `subtitle`, `meta`; snippets `before` for breadcrumbs, `help` beside the title, `actions` on the right, `children` for a filter row under it). `level={2}` makes it one section's header: an `h2` in smaller type with the same slots. The page's actions go in `actions`: see "Page layout" below |
| `/refresh-button` (`web/v0.55.0`) | `RefreshButton` (`onrefresh`, `label`, `refreshingLabel`, `refreshedLabel`, `failedLabel`, `class`): reads an open page again in place, for `PageHeader`'s `actions`. It shows that the read runs until the promise `onrefresh` returns ends, then "Refreshed" for 3 seconds, or "Not refreshed. Try again" until the next press. See "A Refresh button" below |
| `/app-footer` (`web/v0.58.0`) | `AppFooter` (`email`, `links`, `class`): the line at the foot of an app's pages: the product's links (`{ href, label }`, such as Privacy and Terms), then its contact email. See "The contact email in the footer" below |
| `/users` (`web/v0.60.0`) | `UserList` (`users` of `ListedUser`, `total`, `columns`, snippets `cell` and `note`, `actions(user)`, `userLabel`, `searchLabel`, `formatDate`, `class`): the list on a product's Users page, which only the product's owner sees: everyone with an account, newest first, with search, badges and the product's own columns and row actions. See "The Users page" below |
| `/limits-card` (`web/v0.59.0`) | `LimitsCard` (`limits`, `title`, `description`, `words(limit)`, `format(value, use)`, `formatTime(iso)`): how much a person has used of what they may have, one bar for each limit, amber from 80 % and red when full. See "The limits card" below |
| `/host-card` (`web/v0.90.0`) | `HostCard` (`title`, `level`, `status`, `provider`, `location`, `region`, `name`, `noProvider`, `sizes`, `facts`, `missing`, `class`, children): what a server is at a glance: who runs it and where, its CPU, RAM and disk with an optional usage bar each, then lines such as processor and system. See "Host card" below |
| `/live-output` (`web/v0.91.0`) | `LiveOutput` (`title`, `level`, `reader`, `status`, `controls`, `class`, children), `CommandOutput` (`reader`), `LineOutput` (`reader`, `show`), `OutputReader`, `OutputGone`, `plainOutput`, `plainCommand`: what runs on a server, shown while it runs, commands or log lines; see "Live output" below |
| `/terminal` (`web/v0.99.0`) | `Terminal` (`label`, `onType(bytes)`, `onSize({ cols, rows })`, `onDrawn(count)`, `bind:screenReader`, `class`; methods `write(bytes, { old })`, `reset()`, `focus()`): a shell on a server that the person types in. Needs `@xterm/xterm`, exactly `6.0.0`. See "Terminal" below |
| `/meter` (`web/v0.90.0`) | `Meter` (`value`, `max`, `text`, `class`): one thin usage bar with its words under it. See "Meter" below |
| `/page-body` (`web/v0.44.0`) | `PageBody` (`width`, `class`, children; other attributes go on the element): a page's content column, with its width and the space around it. `page` (768 px, the default), `wide` (1152 px) or `narrow` (448 px). See "Page width" below |
| `/form-dialog` | `FormDialog`: a button that opens a dialog holding one form, for "Add member" or "Create project" in a header's `actions`. `label`, `icon` (default a plus, `null` for none), `variant` and `id` for the button; `title`, `description`, `bind:open`, `failed`, `holdOutside`, `cancelLabel`, `onCloseComplete`. Its children snippet gets `settle(result)` and the `cancel` button: `"success"` or `"redirect"` closes it, `"failure"` or `"error"` keeps it open with what was typed. `Confirm` stays for yes-or-no questions |
| `/human-check` (`web/v0.72.0`) | `HumanCheck` (`siteKey`, `action`, `onpass(token)`, `onfail`, `class`): Cloudflare Turnstile's box, for a form of the product's own. The sign-in cards show it themselves. See "A check on a busy day" below |
| `/profile` (`web/v0.78.0`) | `ProfileCard` (`name`, `picture`, `email`, `methodsHref`, `onsavename(name)`, `onsavepicture(blob)`, `onremovepicture()`, `class`): a person's own picture and name, to change. See "A person's profile" below |
| `/sign-in-methods` (`web/v0.62.0`) | `SignInMethodsCard` (`methods`, `providers`, `email`, `passwordHref`, `helpHref`, `refusal`, `onadd(provider, password)`, `onremove(provider, password)`, `onsigninagain`): the ways to sign in to an account, with Add and Remove, and the question for the password. `signInMethodsText(methods)` is "Google, Password" for the Settings row. `SignInMethodsHelp` is the help page's text. See "Sign-in methods" below |
| `/settings` (`web/v0.28.0`) | `SettingsGroup` (`title`, `kind`, `description`, `id` for an anchor) and `SettingsRow` (`title`, `description`, `error`; snippets `leading`, `trailing`): the only two pieces a Settings page needs. A row with `href` is one link with a chevron; one with a `control` snippet holds a switch, select or toggle group; with neither it is a line of information. `control` gets the `id` and `aria-*` that name the control by the row's text and make a press on the text work it: spread them on a switch or select, and leave them off a button, which keeps its own name. See "Settings pages" below |
| `/server-settings` (`web/v0.97.0`) | `ServerSettings` (`settings`, `words`, `groups`, `onsave`, `onreload`, `note`, bindable `dirty`): the page behind one section of the server settings, with where each value comes from, what counts without it, and one Save that lists every change. `settingText(setting, words)` writes a value for the section's row on the main page. See "Server settings" below |
| `/sheet-resize` | `SheetResize` (`bind:width`, `min`, `max`, `label`, `oncommit(width)`, and from `web/v0.16.0` `step` and `largeStep` (default 20 and 80 px) and `onreset()`, called on a double-click): the drag handle for a side sheet's `after` slot; pointer drag and arrow keys (Shift for `largeStep`; Home the narrowest, End the widest), hidden below 768 px; the product saves the width, and on reset sets its default and forgets the saved one. From `web/v0.16.1` it sets `aria-valuemax` (`max`, or the window less 48 px, following a window resize) and a lost pointer capture ends the drag and commits the width reached |
| `/badge` tone (`web/v0.17.0`) | `Badge` takes `tone`: `neutral`, `info`, `success`, `warning` or `error` (the `Notice` names and theme colours). With `variant="outline"` it tints the border and text, with any other variant it is a soft fill; without `tone` nothing changes. `badgeToneClass` holds the classes; from `web/v0.17.1` a toned link badge hovers in its tone. The product keeps its own map from status word to tone |
| `/dropdown-menu` highlight (`web/v0.19.0`) | Menu items (and so `RowMenu` from 640 px up) highlight with `--menu-highlight` and `--menu-highlight-foreground`, which fall back to `--accent` and `--accent-foreground`. A product whose `--accent` is a brand colour sets the two in its `app.css` (such as `--menu-highlight: var(--muted); --menu-highlight-foreground: var(--foreground);`); without them nothing changes |
| `/button` destructive label (`web/v0.24.1`) | The `destructive` variant's label uses `--destructive-tint-foreground`, which falls back to `color-mix(in oklch, var(--destructive), var(--foreground) 30%)`, so it reaches 4.5:1 on its own tint in every product theme checked, light and dark. A product that wants another colour sets the token in its `app.css`; without it the fallback applies. From `web/v0.24.2` the `destructive` badge, the `tone="error"` fill badge and a focused `destructive` menu item use it too |
| `/breadcrumb` (`web/v0.17.0`) | shadcn-svelte's breadcrumb (`Root`, `List`, `Item`, `Link`, `Page`, `Separator`, `Ellipsis`) and `Breadcrumbs` (`items` of `{ label, href? }`, `label` for the nav, default "Breadcrumb"), for `PageHeader`'s `before`: an item with `href` is a link, the last one without is the current page (`aria-current="page"`), an earlier one without is plain text. From `web/v0.85.0` it is one 44 px link to the page above below 640 px. See "Breadcrumbs" below |
| `/pager` (`web/v0.17.0`) | `Pager` (`count`, bindable `page` from 1 and `pageSize`, `pageSizes` for "Rows per page", `href(page)`, `rowsPerPageLabel`, `previousLabel`, `nextLabel`, `rangeText(range)`, `class`): `DataTable`'s pager for lists that are not a table; the table uses it. The page shown is `page` clamped into range; a new page size goes back to page 1. With `href`, previous and next are links to server-rendered pages and `page` is only read. From `web/v0.23.0` also `LoadMore` (`count`, `shown`, `onmore`, `label`, `text(shown, count)`, `class`): "25 of 57" and a full-width 44 px Load more button; the product adds a page on `onmore`; once every item shows the button goes and focus moves to the line |

The theme contract gains three colour names beside shadcn's `destructive`: `info`, `warning` and
`success` (used by `Notice`; `TipCard` uses `warning`). Each product defines them in its own `app.css`, as
`--color-info: var(--info);` and the like in its `@theme inline` block, with the values it chooses.

Consent card (`web/v0.20.0`), entry `/consent`: the card an agent's OAuth consent page shows.
Every word is a prop with an English default; the product loads the request, posts the decision
and keeps its grant model, scope wording and the page around the card.

| Export | What it is |
|---|---|
| `ConsentCard` | `title`, `headingId`, `lead` (snippet), `unverified` (required: the "Unverified app" warning, `unverifiedTitle`, `unverifiedHint`), `returnsTo` (required, shown in mono), `returnsToLabel`, `who` (required from `web/v0.52.0`, in place of `actsAs` and `actsAsLabel`: who the answer is for, see "Approve pages"), `impact` (required from `web/v0.69.0`; optional in `web/v0.66.0`; as on `ApprovalCard`), `story` (from `web/v0.68.0`, as on `ApprovalCard`), `children` (the grant choices), `problem` (non-empty disables Allow and describes it), `error` (an error `Notice`), bindable `busy`, `allowLabel`, `denyLabel`, and either `onallow`/`ondeny` (callback mode: submit is prevented) or `allowAction`/`denyAction` (form mode: the buttons post the card's form there, without JavaScript too, and submit sets `busy`; reset it when an enhancer reports an error), `attach` for a form enhancer, `class`. Allow comes first; the buttons stack full width on a phone |
| `ConsentScopes` | `legend`, `items` of `{ value, label, locked? }` (a locked item is always granted and shows a check mark), bindable `value` (the ticked optional values, in `items` order), `name` (each box becomes a form field of that name), `children` (a note under the list) |
| `ConsentUnavailable` | `title`, `message`, `retryHref` and `retryLabel` (Try again, only with `retryHref`), `homeHref`, `homeLabel`: the card for an expired, used or failed request |
| `consentRedirect(value)` | The last check before following the redirect the API returned: the original string when it is absolute `https:`, or `http:` on `localhost`, `127.0.0.1` or `[::1]`, with no user info, no control characters or surrounding spaces and at most 8192 characters; otherwise `null`. No DOM, so server actions can call it |

Markdown view (`web/v0.21.0`), entry `/markdown`: Markdown from untrusted text in two layers.
It imports `marked` (`^18.1.2`) and `dompurify` (`^3.5.1`), optional peers that a product using
this entry installs.

| Export | What it is |
|---|---|
| `renderMarkdown(source, options?)` | Layer 1 and the security boundary: marked (GFM), no DOM, so it runs on a server. Returns `{ html, headings }`. Raw HTML is never markup; every link and image address passes `safeUrl` (`http`, `https`, `mailto`, `tel`, a path, `#` or `?`, after control characters and spaces are stripped); a refused link is its text; a bare address ends before a full-width or typographic mark (`。`, `，`, `）`, `”`, `…`), since Chinese puts no space after one, so an address that holds such a mark is written `<https://…>`; an outside link opens in a new tab with `rel="noopener noreferrer nofollow"`, an internal one stays in the tab with `data-internal`; a linked image is the outer link's label, or the image itself when an `images` function shows it; a task list's box is a mark (`<span data-task="done">☑</span>` or `todo` ☐), not a field; tables sit in a scrolling `div.md-table`. Options: `breaks`, `rawHtml` (`text`, default, or `drop`), `images` (`link`, default, `omit` or `allow` for `<img loading="lazy">`, or a function that decides each one, below), `link(url)` returning `external`, `internal` or `text`, or `{ kind: "text", title }` to leave the link out with the reason as the hover title of a `<span>` (default `defaultLinkKind`: a scheme or `//host` is external), `showHost` (the host after an outside link, a protocol-relative `//host`, `\\host` or `/\host` one included), `headingIds` (ids and the outline), `extensions` (marked extensions for product syntax; the kit's html, link, image and heading renderers always win). `escapeHtml` and `safeUrl` are exported for extensions |
| `sanitizeMarkdown(html, options?)` | Layer 2: the kit's own DOMPurify instance with the html profile, no `style`, forms, form fields or `button`, no `style` attribute, and `rel` kept on new-tab links. `allow: { tags, attrs }` keeps a product's extension markup. Without a DOM it returns its input. A heading keeps its slug id even where DOMPurify would drop it as a `document` property ("Images", "Title") |
| `Markdown` | `source`, `breaks`, `options` (the render options), `sanitize` (the clean options), `dense`, `demoteHeadings`, `copyCode` (default on) with `copyLabel`, `copiedLabel`, `copyFailedLabel`, `onheadings(headings)`, `serverRendered`, `class`. Renders, cleans and writes the HTML. Styles in `em` and tokens (`--border`, `--muted`, `--muted-foreground`, `--primary`, `--ring`, `--background`, `--foreground`, `--font-mono`) under `:where(.kit-markdown)`, so the product's own rules win. On a page the server rendered, set `serverRendered`: DOMPurify writes entities differently from marked, so the first client render keeps layer 1's HTML and the cleaned HTML replaces it after mount |

`images: (url, alt) => ImageDecision` (`web/v0.54.0`) decides each image. It is asked about every
address that passes `safeUrl`, and about a PNG, JPEG, WebP or GIF image written in the text
(`data:image/png;base64,…`); any other address is the alt text without asking. An image written in
the text is shown only this way: `allow` still leaves it out.

| Answer | The image is |
|---|---|
| `"show"` or `{ kind: "show", src? }` | `<img loading="lazy">` from its own address, or from `src`, which passes the same check; a `src` that is refused or `undefined` leaves the alt text, never the image's own address |
| `"link"` or `{ kind: "link", label? }` | A link to it, which `link(url)` then decides like any other; inside a link, or for an image written in the text, its label only |
| `"text"` or `{ kind: "text", label? }` | Its alt text, or `label` |

A shown image makes the reader's browser ask its address for it. For text someone else wrote, show
only the product's own addresses and images written in the text. Match those addresses exactly: one
without a scheme can still name another host (`//host/…`, `/\host/…`), and a path can hold `..`, so
"starts with `/`" is not enough.

```ts
const images = (url: string, alt: string): ImageDecision => {
	const own = libraryPicture(url); // The product's own rule: a file address, or null.
	if (own) return { kind: 'show', src: own };
	if (url.startsWith('data:')) return 'show';
	return { kind: 'link', label: alt ? `Picture not shown: ${alt}` : 'Picture not shown' };
};
```

Notifications bell (`web/v0.24.0`), entry `/notifications-bell`: the header bell, view only. It
holds no fetch, timer or storage: the product builds the rows from its own notifications, keeps
read state, marks rows read, reads the list again and raises its own alerts. Put it in
`AppShell`'s `actions`.

| Export | What it is |
|---|---|
| `NotificationsBell` | `rows` (`BellRow[]`, or `null` while loading), bindable `open`, `onOpenChange` (also called when a row click closes it), `unread` (the count for the name and dot; default the unread rows), `loadError` (shown above a kept list, in place of Loading), `markError`, `onopen(row)` (a plain left click: the kit prevents the default and closes the bell, the product marks the row read and navigates; ctrl, meta, shift, alt and middle clicks are left to the browser; without it the row is a plain link), `onmarkall` with `marking` (Mark all read, shown while there are rows, disabled while `marking` or with nothing unread; focus moves to the title when it disables itself), `icon` (snippet, the row's icon), `footer` (snippet, gets `'popover'` or `'sheet'`), the words `title`, `markAllLabel`, `emptyText`, `loadingText`, `unreadPrefix`, `urgentPrefix` and `label(unread, urgent)`, and `class` on the trigger. A popover (`w-80`, list at most `max-h-96`) at 640 px and wider; the kit `BottomSheet` below, with Mark all read in its header, 56 px rows whose title and detail wrap to two lines, and a 44 px trigger |
| `BellRow` | `key`, `title`, `detail?`, `href`, `unread`, `urgent?` (red dot and icon; an unread urgent row turns the bell's dot red), `time?` (worded by the product: "5 minutes ago", "open 25 min"), `timeTitle?` (its hover text), `at?` (for `<time datetime>`) |
| `bellLabel(unread, urgent)` | The default trigger name: "Notifications", "Notifications, 3 unread", "Notifications, 3 unread, 1 need action" |

```svelte
<script lang="ts">
	import { NotificationsBell, type BellRow } from '@more-than-code/product-kit-web/notifications-bell';
	import Sparkles from '@lucide/svelte/icons/sparkles';
	// rows, open and the handlers come from the product's own bell logic.
	const rows: BellRow[] | null = $derived(list && list.items.map(toRow));
</script>

<NotificationsBell {rows} bind:open onOpenChange={readOnOpen} onopen={openRow} onmarkall={markAll} {marking}>
	{#snippet icon(row)}<Sparkles />{/snippet}
	{#snippet footer()}<a href="/whats-new">See all changes</a>{/snippet}
</NotificationsBell>
```

Stat row (unreleased), entry `/stat`: a few labelled totals above a table or on a page. It
draws no card; wrap it in the kit card where the page wants a box.

| Export | What it is |
|---|---|
| `StatRow` (`Root`) | A `dl` grid: 2 columns below 640 px, `columns` (2, 3 or 4, default 4) from there up; `class` and the `dl`'s attributes, such as `aria-label` |
| `Stat` (`Item`) | `label`, `value` (text or a number, or the `children` snippet for a value with markup) in tabular numbers, `hint` (text or a snippet), a muted line under the value; `class` |

```svelte
<script lang="ts">
	import * as Card from '@more-than-code/product-kit-web/card';
	import { Stat, StatRow } from '@more-than-code/product-kit-web/stat';
</script>

<Card.Root size="sm">
	<Card.Content>
		<StatRow aria-label="Last 30 days">
			<Stat label="Sessions" value={count(totals.sessions)} />
			<Stat label="Spend" value={usd(totals.usd)} hint="3 turns unpriced" />
		</StatRow>
	</Card.Content>
</Card.Root>
```

Bar list (`web/v0.45.0`), entry `/bar-list`: a few values to compare, each with a name, its value as
text and a thin bar, in the order given. It draws no card and no title. Every word is the product's.
A `tone` needs its colour in the product's `app.css` (`--color-warning` and the like, as for the
`Badge` tones above); without it the bar has no fill and reads as zero.

| Export | What it is |
|---|---|
| `BarList` | `items` (`BarListItem`s), `max` (required: the amount that fills a whole bar), `class` and the `ul`'s attributes; name it with `aria-label` or `aria-labelledby`. The bars are hidden from screen readers, since the value is text |
| `BarListItem` | `name`; `value`, short text or a number; `amount`, the bar's length on the scale; `note`, a muted line under the bar; `tag`, a few words on the right under the bar; `tone` (`info`, `warning`, `success`, `error`), which colours one row's bar and tag. Leave `amount` out while there is too little data and say so in `value`: the bar is then a dashed outline, so it does not read as zero. Give a row with a `tone` a `tag` too: colour alone does not say what it means |

```svelte
<script lang="ts">
	import { BarList } from '@more-than-code/product-kit-web/bar-list';
</script>

<h2 id="slips">{t('slips.title')}</h2>
<BarList
	aria-labelledby="slips"
	max={10}
	items={[
		{ name: t('slips.grammar'), value: 9, amount: 9, note: t('trend.better'), tag: t('slips.most'), tone: 'warning' },
		{ name: t('slips.words'), value: 4, amount: 4, note: t('trend.steady') },
		{ name: t('slips.spelling'), value: t('slips.tooLittle') },
	]}
/>
```

Meter (`web/v0.90.0`), entry `/meter`: one share of a whole, such as how much of a disk is in use, as a
thin bar with its words under it. To compare several values use the bar list. `text` is required, since
the bar is hidden from screen readers, and a change is not announced. A `value` of `null` draws a dashed
outline, so it does not read as zero: say why in `text`.

```svelte
<Meter value={19} text={t('usage.inUse', { percent: 19 })} />
<Meter value={null} text={t('usage.noReading')} />
```

Host card (`web/v0.90.0`), entry `/host-card`: what a server is at a glance. Every word is the product's,
and the card guesses nothing.

| Prop of `HostCard` | What it is |
|---|---|
| `title`, `level`, `status` | The heading, its level (2, or 3 where the card stands under an `h2`), and a snippet for a badge at its right |
| `provider`, `location`, `region` | The provider's name, then the place under it. `location` is one text, or the parts in the order to read them: they are joined with a comma, and a part that repeats shows once (Singapore). `region` is the provider's own code, in brackets after the place, or alone when the place has no name. The icon is a plain cloud: no provider logos, which are trademarks |
| `name`, `noProvider` | Without a `provider` the machine's `name` leads, with a server icon, and `noProvider` is the line under it ("Not at a known cloud provider"). The card does not show `location` and `region` then |
| `sizes` | CPU, RAM and disk side by side: `{ label, value, usage? }`. `usage` is `{ percent, text }`, drawn as a `Meter`; leave it out where the page has charts |
| `facts` | The lines below: `{ label, value }`, such as machine, processor and system |
| `missing` | Required. The words for any value that is `null`, left out or empty ("Not reported"), so no place in the card is empty |
| children | A note at the end of the card |

```svelte
<script lang="ts">
	import { HostCard } from '@more-than-code/product-kit-web/host-card';
</script>

<HostCard
	title={t('host.specs')}
	provider={host.providerName}
	location={[host.city, host.country]}
	region={host.region}
	name={host.model}
	noProvider={t('host.noProvider')}
	missing={t('host.notReported')}
	sizes={[
		{ label: t('host.cpu'), value: host.cpus, usage: { percent: load.cpu, text: t('host.inUse', { percent: load.cpu }) } },
		{ label: t('host.ram'), value: host.memory },
		{ label: t('host.disk'), value: host.disk },
	]}
	facts={[
		{ label: t('host.processor'), value: host.processor },
		{ label: t('host.system'), value: host.system },
	]}
>
	{#snippet status()}<Badge variant="outline" tone="success">{t('host.online')}</Badge>{/snippet}
</HostCard>
```

Live output (`web/v0.91.0`), entry `/live-output`: what runs on a server, shown while it runs. The kit
draws the panel and reads; the product runs the commands, decides who may look, removes secrets and
stores the output.

```svelte
<script lang="ts">
	import { CommandOutput, LiveOutput, OutputGone, OutputReader } from '@more-than-code/product-kit-web/live-output';

	let { run } = $props();
	const reader = new OutputReader({
		read: async (since, signal) => {
			const query = since === null ? '' : `?since=${encodeURIComponent(since)}`;
			const res = await fetch(`/api/runs/${encodeURIComponent(run.id)}/output${query}`, { signal });
			if ([401, 403, 404].includes(res.status)) throw new OutputGone();
			if (!res.ok) throw new Error(`output: ${res.status}`);
			return res.json();
		}
	});
</script>

<LiveOutput title={run.host} {reader}>
	{#snippet controls()}<Button size="sm" variant="destructive" onclick={end}>{t('run.end')}</Button>{/snippet}
	<CommandOutput {reader} />
</LiveOutput>
```

A page that can change to another run without leaving puts the panel in `{#key run.id}`, with a reader
for each.

**What the server answers.** Only what changed since `since`; a client hands back the last `next`:

```json
{
	"next": "57",
	"now": "2026-12-29T09:41:09Z",
	"ended": false,
	"steps": [
		{ "n": 3, "command": "systemctl status example", "state": "failed", "exitCode": 3,
		  "startedAt": "2026-12-29T09:41:02Z", "endedAt": "2026-12-29T09:41:02.2Z",
		  "output": "inactive (dead)\n", "errorOutput": "" },
		{ "n": 4, "command": "journalctl -u example", "state": "running", "startedAt": "2026-12-29T09:41:05Z",
		  "output": { "head": "first part", "tail": "last part", "leftOut": 421888 } }
	]
}
```

| Field | What it is |
|---|---|
| `next` | Where the next read goes on: any text the server understands, such as a counter that each change raises |
| `now` | The server's time. Running times count by it, so a device with a wrong clock shows the right ones |
| `ended` | Nothing will change any more. The page stops reading |
| `steps` | The new and changed commands, **each whole**: it replaces the one with its `n`. So a server may still change text it has sent, to mask a secret for example. `state` is `running`, `done`, `failed`, `stopped` or `unknown` |
| `output`, `errorOutput` | All of it, or `{ head, tail, leftOut }` when the server keeps only the beginning and the end; `leftOut` is in bytes. `errorOutput` shows under a name of its own. `null` or left out is empty |
| `lines` | For a log, in place of `steps`: the new lines, `{ n, text, level?, source? }`, `level` being `info`, `warn` or `error`. `n` goes up |
| `reset` | Forget what was sent before; the answer starts again. For a `since` the server does not know |
| `more` | There is more to read now: a long history in parts |

**Send only what changed.** Page and server talk each second, so an answer with everything in it costs the
whole history each second. With no news, `next`, `now` and `ended` are enough. The answer comes at once:
a server that holds the request open looks like a lost connection after 5 seconds.

- **Pace.** One read at a time: a second after the last answer while something runs, three seconds while
  nothing does (`runningMs`, `idleMs`). A hidden tab reads nothing and catches up when it is shown.
  `reader.refresh()` reads now, for a signal from `/live`.
- **A lost connection** shows after the second failure, or 5 seconds without an answer, with the time of
  the last one. What came stays. It tries again after 1, 2, 5, 10 and then every 30 seconds.
  `OutputGone` ends it.
- **Following.** It stays at the newest output until the person scrolls up, and then offers the way back.
- **Length.** A finished command shows its last 12 lines and a button for the rest. A log keeps its newest
  4,000 lines in the page and says how many are gone. How much of a command is sent is the server's limit.
- **Only text.** What a server prints is never markup and never a link. `plainOutput` removes terminal
  codes and control characters, and shows characters that hide or turn text as marks (`⟨U+202E⟩`).
  `plainCommand`, for the command, removes nothing: everything that could not be seen is a mark. Use them
  where a page shows either in a place of its own, such as an approval.
- **The kit removes no secrets.** Whatever is in the answer can be read by who gets it.
- **Log lines.** `<LineOutput {reader} show={(line) => line.level !== 'info'} />`; the filter's buttons are
  the product's, in `controls`.
- **Height.** At most 70% of the window's; a `class` such as `h-full max-h-none` fills a container instead.
- The colours are the theme's, `info`, `success`, `warning` and `destructive` among them.

Terminal (`web/v0.99.0`), entry `/terminal`: a shell on a server that the person types in, on a computer
or a phone. The kit draws and reads keys; the product moves the bytes, decides who may open it and ends
it. For output that nobody types into, use "Live output" above.

It is a wrapper around [xterm.js](https://xtermjs.org) (MIT). Install `@xterm/xterm` in the exact version
the kit names, `6.0.0`, an optional peer that only a product with a terminal needs, and none of its
add-ons: the rules below were read from that version, and another one can break them. It is loaded when
a page shows a terminal.

```svelte
<script lang="ts">
	import { Terminal } from '@more-than-code/product-kit-web/terminal';

	let terminal: Terminal;
	const socket = new WebSocket(address);
	socket.binaryType = 'arraybuffer';
	socket.onmessage = ({ data }) => terminal.write(new Uint8Array(data));
</script>

<div class="h-[calc(100dvh-3rem)]">
	<Terminal
		bind:this={terminal}
		label={host.name}
		onType={(bytes) => socket.send(bytes)}
		onSize={({ cols, rows }) => tellServer({ cols, rows })}
		onDrawn={(count) => confirmDrawn(count)}
	/>
</div>
```

| Part | What it does |
|---|---|
| `write(bytes)` | Draws what the server sent. Pieces may cut a character or a sequence in two. What comes before the terminal is loaded waits |
| `write(bytes, { old: true })` | Draws output that was sent before, after a lost connection for example. The terminal does not answer a program's questions in it a second time |
| `reset()` | An empty terminal, in its place among the writes: what was written before it does not show after it |
| `onType` | Bytes to send, in order: keys, pasted text, and the terminal's answers to a program |
| `onSize` | The size in columns and rows, 2 to 500 each, once it is known and at each change. Changes come quickly while a window is dragged: send the last one after a short wait |
| `onDrawn` | How many bytes of the writes are drawn now. A server that lets only so many bytes be on their way stops a program that prints without end |
| `label` | Names it for a screen reader |
| `bind:screenReader` | Whether it reads the output to a screen reader. The person switches it under the terminal; the product can remember it |

- **It fills its box**, so give the box a height. On a phone it ends above the keyboard by itself.
- **Keys.** Tab goes to the shell, and Ctrl+Shift+Enter leaves the terminal; the line under it says so. Ctrl+Shift+C
  copies the selection and Ctrl+Shift+V pastes (Cmd+C and Cmd+V on a Mac); Ctrl+V goes to the shell. On a
  phone a row has Esc, Tab, Ctrl (for the next key), the arrows and Paste, and one finger scrolls.
- **Output is only drawn.** It makes no link, does not reach the clipboard, and changes neither a title nor the
  colours. A program that asks is told only fixed texts and numbers: the kind of terminal, its size, the
  cursor's place, its modes and settings, and the theme's text and background colour. The full list
  with each answer is in `web/src/tests/terminal-answers.test.ts`. A repeat count above the terminal's own lines
  or columns is ignored.
- **Pasted text** loses its control characters except tabs and line breaks, in every way of pasting, and the
  characters that turn the direction of text. With a line break in it, and a program that did not ask
  for paste marks, the terminal shows the text and asks first. A program that has asked gets it at once,
  because it then does not run the lines by itself.
- **Colours** come from the theme's tokens, `success`, `warning` and `info` among them, and follow a change of `class`
  or `data-theme` on `<html>`. A program's own colours are kept readable (4.5:1, dim text half of it). Text that
  it reverses in the default colours is therefore grey, not the background colour: xterm.js 6.0.0 does that.
- **Content policy.** It needs `style-src 'unsafe-inline'`, because xterm.js writes style elements, and nothing else.
- **What the server must do itself:** check who connects and from which page, and limit how much may come in and wait.

Its texts are built in in English and Simplified Chinese. For Traditional Chinese, add to the product's `kit` file:

```ts
terminal_down: '向下鍵',
terminal_input: '終端機：{name}',
terminal_keys: '按鍵',
terminal_leave: 'Tab 鍵會傳送給 Shell。按 Ctrl+Shift+Enter 離開終端機。',
terminal_left: '向左鍵',
terminal_load_failed: '終端機未能載入。請重新載入頁面後再試。',
terminal_paste: '貼上',
terminal_paste_here: '在此貼上文字',
terminal_paste_lines: '文字中有換行，Shell 可能會在收到每一行時立即執行它。',
terminal_paste_refused: '瀏覽器不允許此頁面讀取剪貼簿。請改為貼到輸入框中。',
terminal_paste_text: '要貼上的文字',
terminal_paste_title: '要貼上這段文字嗎？',
terminal_right: '向右鍵',
terminal_screen_reader: '螢幕閱讀器模式',
terminal_too_much: '輸出過多，無法朗讀。請自行逐行瀏覽。',
terminal_up: '向上鍵',
```

Record header (`web/v0.26.0`), entry `/record-header`: the heading block of one record or document
page, a dialog or a side pane. `PageHeader` stays the list-page heading. Every word is the
product's; the kit adds none.

| Export | What it is |
|---|---|
| `RecordHeader` (`Root`) | `title`, `headingId`, `level` (1 or 2, default 1), `recordId`, `labelsLabel` (the labels list's name), `class`; snippets `before` (breadcrumbs), `context` (after the id and a middle dot: "for Acme · Platform Engineer"), `labels` (`RecordLabel`s), `details` (one muted line), `controls` (toolbar left) and `actions` (toolbar right). A row gets nothing, it is not rendered. Lays out by its own width (container `record-header`); only the 44 px toolbar controls below 768 px follow the screen. `data-slot`s: `record-header`, `-title`, `-context`, `-labels`, `-details`, `-toolbar`, `-controls`, `-actions` |
| `RecordLabel` (`Label`) | One `li` with the kit badge: `label` or children, `tone`, `variant` (`secondary` or `outline`), `title`; with `href` a link; with a `popover` snippet a button named by `name` that opens a kit popover (`openOnHover` for hover too); `after` for a button beside the chip in the same item. 32 px rows and 44 px hit areas on a phone. `data-slot="record-label"` |

```svelte
<script lang="ts">
	import { RecordHeader, RecordLabel } from '@more-than-code/product-kit-web/record-header';
	import { Button } from '@more-than-code/product-kit-web/button';
</script>

<RecordHeader title={report.title} recordId="report {report.number}" labelsLabel={t('report.facts')}>
	{#snippet context()}{t('report.for')} <a href="/projects/{p.id}">{p.company} · {p.role}</a>{/snippet}
	{#snippet labels()}
		<RecordLabel label="{report.score} / 100" tone={scoreTone(report.score)} name={t('report.review', report.score)}>
			{#snippet popover()}<ScoreBreakdown {report} />{/snippet}
		</RecordLabel>
		<RecordLabel href="/templates/{report.template.id}" variant="outline" label={report.template.name} />
	{/snippet}
	{#snippet details()}<Time value={report.updatedAt} />{/snippet}
	{#snippet controls()}<ViewSwitch bind:view />{/snippet}
	{#snippet actions()}<Button onclick={edit}>{t('report.edit')}</Button>{/snippet}
</RecordHeader>
```

The record's ⋯ menu stays in the app header where the product has one; a console with none
passes a `RowMenu` as the last action. Moving a record page from `PageHeader`: change the import
and move `actions` into the toolbar.

Approval (`web/v0.29.0`), entry `/approval`: the page where a person approves or declines a change an
assistant asked for, and the switches that say which kinds wait. Every word is the product's, with
English defaults for the buttons and the warning. Every string is shown as text, never as HTML or
Markdown, because an assistant may have written it. Loading the change, posting the decision and
wording the outcome stay in the product.

| Export | What it is |
|---|---|
| `ApprovalCard` | `title` (required: who asks to do what), `headingId`, `level` (1 or 2, default 1), `meta` (one muted line), `status` (required: `pending`, `approved`, `declined`, `failed` or `expired`, set as `data-status`), `statusText` (required, a `role="status"` line), `who` (required from `web/v0.52.0`: who the approval is for, see "Approve pages"; shown while pending), `impact` (required from `web/v0.69.0`; optional in `web/v0.66.0`: how serious it is and what it touches, an `ApprovalImpact`; shown while pending), `story` (from `web/v0.68.0`: what was asked, what waits for the decision and what follows, a `Story`; it stays after the decision, in its new state), `unverified` (required: the "Unverified app" warning, `unverifiedTitle`, `unverifiedHint`), `children` (the change, shown while pending), `texts` (from `web/v0.71.0`: the texts of more than one line that the change sets, `ApprovalText`s of `{ key, label, before?, after }`; a long one starts closed, see "Long texts"), `note` (bind a string to show a one-line note field; `noteLabel`, `noteMaxLength`), `hint` (the line above the buttons: what approving does), `after` (snippet shown once it is not pending), `choices` (from `web/v0.73.0`: `{ text, href, label? }`, one line with a link to the app's choices, shown once approved; see "The choices of a connected app"), `error` (an error `Notice`), `busy` (disables both buttons), `approveLabel`, `declineLabel` ("Refuse" for a review), `onapprove`, `ondecline`, `class`. The buttons exist only while `status` is `pending`. After a decision, focus that the pressed button lost goes to the heading, or back to the button when the change still waits |
| `ApprovalWho` (`web/v0.52.0`) | `who`, `class`: the three lines alone, for a decision page with a form of its own. Both cards draw it from their `who` |
| `ApprovalLevel`, `ApprovalTouches` (`web/v0.66.0`) | `impact`, `class`: the level banner and the strip of touch icons alone, for a decision page with a form of its own. Both cards draw them from their `impact` |
| `ApprovalEffects` (`web/v0.66.0`) | `effects` of `{ key, label, headline, detail?, mark? }`, `title` ("What approving does"), `class`: what approving does, in rows that are always the same. `headline: null` says "Nothing"; `mark` is a count or `"time"` (a clock) |
| `ApprovalView` (`web/v0.82.0`) | `impact` (its `severity`), `children`, `class`: the compact view for a decision page with a form of its own, with the row that shows everything. Both cards do it by themselves; see "Compact by default" |
| `ApprovalMore` (`web/v0.82.0`) | `children`: what the compact view leaves out, such as when the link ends |
| `ApprovalClaim` (`web/v0.66.0`) | `text`, `by` ("the agent"), `title`, `class`: someone's words set apart from the facts, with who wrote them and that nobody checked. With no `text` it says that no reason was given |
| `ApprovalStory` (`web/v0.68.0`) | `story`, `status`, `class`: the whole story as a small flow, for a decision page with a form of its own. Both cards draw it from their `story`; see "The whole story" |
| `ApprovalFields` | `fields` of `{ key, label, before?, after }`, `value` (snippet that draws one field, such as a word diff), `class`. Without `value` it shows `after` only, line breaks kept. A text of more than one line goes in the card's `texts` instead |
| `ApprovalRecords` | `label`, `records` of `{ title, href? }`, `emptyText`, `class`: what a delete removes. A title is a link only when `href` is a path on this site or an absolute `https:` address |
| `ApprovalSwitches` | `items` of `{ kind, label, hint?, locked? }` (`locked`, from `web/v0.73.0`: the row says "Always asks" and has no switch), `values` (kind to boolean; a missing kind shows on), `disabled`, `error`, `name` (from `web/v0.73.0`: a form around it posts one field of that name for each kind that is off), `onchange(kind, checked)`, `class`. It shows `values` and never flips by itself: save, then pass the saved `values` back. It draws its own box, so it goes on a second page such as Connected apps, not inside a `SettingsGroup` |
| `ApprovalChoices` (`web/v0.73.0`) | What one connected app may save without asking: a closed line that says how it stands now, and `ApprovalSwitches` under it. `items`, `values`, `disabled`, `error`, `name` and `onchange` as there, `title` ("Changes it makes"), `hint`, `open` (bindable), `class`; see "The choices of a connected app" |
| `SaveCard` (`web/v0.101.0`) | The card of a page that an agent tool's link opens, to save one proposed change; see "Save pages". `title` (required), `headingId`, `level`, `who` and `impact` (required, as on `ApprovalCard`), `changes` (required: `SaveChange`s of `{ key, label, now?, next }`), `targets` (required: 1 to `SAVE_TARGETS_MAX` `SaveTarget`s of `{ key, name, now?, state, reason? }`), `children` (what saving does), `fields` (snippet: what only the person types), `hint`, `status` (the product's own words for how it went), `error` (a save that could not be sent), `busy`, `saveLabel` (a string, or a function of the keys), `settings` (`{ href, label }`, a path on this site), `onsave(keys)` (required), `class` (on the card; the settings link stands under it) |
| `withoutAsking(items, values)` (`web/v0.73.0`) | The kinds that are off, without the `locked` ones: what a connect screen that posts JSON sends |

```svelte
<script lang="ts">
	import { ApprovalCard, ApprovalFields, ApprovalRecords } from '@more-than-code/product-kit-web/approval';
</script>

<ApprovalCard
	title={t('approval.asks', change.clientName, change.title)}
	meta={t('approval.asked', when(change.createdAt))}
	status={change.status}
	statusText={outcome(change)}
	who={{ scope: 'account', owner: t('approval.your_account'), affects: t('approval.only_you'), role: t('approval.yourself'), account: user.email }}
	impact={changeImpact(change)}
	unverified={change.unverified}
	hint={t('approval.hint')}
	error={failure}
	{busy}
	onapprove={() => decide('approve')}
	ondecline={() => decide('decline')}
>
	{#if change.kind === 'deletes'}
		<ApprovalRecords label={t('approval.deletes')} records={change.records} emptyText={t('approval.gone')} />
	{:else}
		<ApprovalFields fields={change.fields} />
	{/if}
	{#snippet after()}{#if change.url}<a href={change.url}>{t('approval.open')}</a>{/if}{/snippet}
</ApprovalCard>
```

The product's part, which the kit cannot check: approve, decline and the setting take the signed-in
session only, never an agent token; the page is never framed or cached; the server reads the stored
change and builds every link.

Report card (`web/v0.30.0`), entry `/report-card`: the card on which a person checks, edits and sends a
problem or an idea about the product, often drafted by the product's assistant. Nothing goes out before
Send. Every word is a required prop, so a missing translation fails the type check, and every string is
shown as text. Posting the report, its id and storing the outcome stay in the product.

| Export | What it is |
|---|---|
| `ReportCard` | `report` (`{ kind, title, details }`, read once: wrap the card in `{#key id}` when another draft can take its place), `status` (`draft`, `sending`, `sent`, `failed` or `limited`, set as `data-status`), `onsend(report)` (cleaned as below), `oncancel()`, `level` (2 or 3, default 3), `reporter` (one line, a role only: "Sent as: member"; never a name, e-mail or id), `class`, and the words `title`, `kindLabel`, `defectLabel`, `requirementLabel`, `titleLabel`, `detailsLabel`, `hint`, `sendLabel`, `sendingLabel`, `cancelLabel`, `sentText`, `failedText`, `limitedText`. `failed` and `limited` keep what was typed and leave Send on. Focus that Send lost comes back to it, or goes to the heading once sent. With pictures, also `pictures` (`ReportPicture[]`, at most `REPORT_PICTURES_MAX`, 4), `picturesLabel`, `removePictureLabel(picture)` and `onremovepicture(id)`: all four or none. The product keeps the list: take the picture out of it, and send the ones still in it. With them, optional: `addPicturesLabel` and `onaddpictures(files)`, a button that picks files, as on `ReportAdditionCard`. `onedit(report)` reports each edit, for a product that keeps the draft while the card is gone. `dictation` puts a microphone in the title and the details (see "Dictation" below). Two optional props: `addMore` (`{ label, onclick }`), a button on the sent card that opens a `ReportAdditionCard`, and `match` (`ReportMatch`: `text`, `summary`, `joinLabel`, `sendLabel`, `onjoin(report)`), which says that it may already be reported and puts a "Me too" button before Send. The check behind it can be wrong, so Send stays, under `sendLabel` |
| `ReportAdditionCard` | Adds to a report the person sent: `subject` (that report's title), `note` (a draft, read once), `status` (`draft`, `sending`, `sent`, `failed`, `limited` or `closed`), `onsend(note)` (cleaned; `""` when only pictures go), `onnewreport(note)` (takes Send's place once `closed`, and keeps it while the new report is sent and when that failed; `draft` starts over), `oncancel()`, `level`, `class`, the pictures as on `ReportCard`, and the words `title`, `noteLabel`, `hint`, `sendLabel`, `sendingLabel`, `cancelLabel`, `sentText`, `failedText`, `limitedText`, `closedText`, `newReportLabel`. Optional, both or none: `addPicturesLabel` and `onaddpictures(files)`, a button that picks PNG, JPEG and WebP files. It passes on no more than there is room for; size and type are the server's to check. `dictation` puts a microphone in the note |
| `cleanReport(draft)`, `REPORT_TITLE_MAX` (120), `REPORT_DETAILS_MAX` (4000), `cleanNote(note)`, `REPORT_NOTE_MAX` (4000) | The title on one line, the texts trimmed and cut to the limits of `server/feedback` |
| `ReportPicture` | `{ id, src, label }`: `src` is the product's own address or a blob address, `label` the alternative text ("Picture 1"). While it is not on the server yet, `upload`: `{ text, percent? }` on its way, or `{ text, retryLabel, onretry }` once it failed. Send waits until no picture has one |
| `copyPicture(file, { maxBytes, maxSide? })`, `REPORT_COPY_SIDE` (2000) | A small JPEG copy of a picked picture, for a product that shows people the pictures they sent (below). `null` when the browser cannot read the file or no copy fits; it never rejects |
| `ReportDraft`, `ReportKind`, `ReportStatus`, `ReportAdditionStatus`, `ReportMatch` | `kind` is `defect` (a problem) or `requirement` (an idea), Defect Drainer's words |

```svelte
<script lang="ts">
	import { ReportCard, type ReportDraft, type ReportStatus } from '@more-than-code/product-kit-web/report-card';

	let status = $state<ReportStatus>('draft');
	async function send(report: ReportDraft) {
		status = 'sending';
		try {
			// The same report_id on every try, so a retry files nothing twice.
			const res = await post('/api/reports', { report_id: id, ...report, client: 'web' });
			status = res.ok ? 'sent' : res.status === 429 ? 'limited' : 'failed';
		} catch {
			status = 'failed';
		}
	}
</script>

<ReportCard {report} {status} onsend={send} oncancel={remove} title={t('report.title')} hint={t('report.hint')} … />
```

A card with the button that picks pictures also takes a pasted one, from a text field in the card or, when it is the
only such card on the page, with the focus on no field. `pastePicturesHint` ("or paste a screenshot"; `pasteHint` in
`ReportPanel`'s `pictures`) says so beside the button, where there is a mouse.

With pictures (in `send`, add their ids to the body; the hint says that they go along, because a screenshot
can show more than the person thinks of):

```svelte
<ReportCard … {pictures} picturesLabel={t('report.pictures')}
	removePictureLabel={(p) => t('report.removePicture', { name: p.label })}
	onremovepicture={(id) => (pictures = pictures.filter((p) => p.id !== id))} />
```

To show people the pictures they sent, keep a small copy of each, because Defect Drainer gets the original and gives
none back. Make it where the product uploads the picture (`onaddpictures`, or `ReportPanel`'s `form.pictures.upload`):

```ts
import { copyPicture } from '@more-than-code/product-kit-web/report-card';

const copy = await copyPicture(file, { maxBytes: 500 * 1024 }); // the right way up, transparent parts on white
const body = new FormData();
body.set('picture', file);
if (copy) body.set('copy', copy); // without one the report goes all the same
```

The server checks the copy with `feedback.CheckCopy` and stores it. `ReportList` shows it as one of the report's
`pictures`, or of the `pictureList` of the addition that it came with.

Report button (`web/v0.43.0`), entry `/report-panel`: a person reports a problem or an idea by hand, without the product's
agent, and sees the reports they sent. Every word is a prop and the kit names no route: the product
uploads, sends and loads.

**Its place is a row in Settings**, in a "Help and feedback" group of `kind="about"`, before
About: not an icon in the side menu, a header or a footer. The row's button opens the panel.

| Export | What it is |
|---|---|
| `ReportButton` | An icon button that opens the panel, not for the side menu (above): use a row in Settings. `label` (its name and tooltip) and `onclick`. It only calls `onclick`, so the product decides what it does for a person who is not signed in. `variant`, `size`, `class` and other attributes go on the button |
| `ReportPanel` | The drawer on the right, the whole screen below 640 px. `open` (bindable), `title`, `formLabel` and `listLabel` (the two tabs), `form` (the words of `ReportCard`, its `dictation`, `onsend(report)`, and `pictures` when it takes them) and `list` (the props of `ReportList`). Mount it once, outside a side menu that closes on a phone. What was typed and its pictures stay while it is closed, until Cancel or a sent report |
| `ReportList` | The person's reports, newest first, in the panel or on a page of its own. Each is one row (title, kind and date) that opens in place to its text, pictures and `actions`; several can be open. Props: `load(last?)` (the first page, or the one after the report `last`; answers `{ reports, hasMore }`, and rejects when it failed), `formatDate(iso)`, `level` (2 or 3, default 3), `class`, and the words `defectLabel`, `requirementLabel`, `loadingText`, `emptyText`, `failedText`, `retryLabel`, `olderLabel`. Optional: `pictures` (`listLabel`, `openLabel(picture)`, `goneText`), which shows each report's pictures small and opens them larger; `additions` (`listLabel`, `addedLabel(date)`, `picturesLabel(count)`), which shows under each report's text what the person added to it later, each with its date, how many pictures went with it and, with the words in `pictures`, those in its `pictureList`; and `actions`, a snippet in each open report with the report and a `reload`. It is made when the report is first opened and stays while it is folded, so an open form keeps what was typed. After an addition was sent, call `reload`, so the person sees it at once |
| `SentReport`, `SentPicture`, `SentAddition`, `SentReportPage`, `ReportToSend`, `ReportPanelForm`, `ReportPanelPictures`, `ReportListProps` | The types |

`form.onsend` gets the cleaned report with an `id` (a UUID, the same on every try, so a retry files nothing
twice: `server/feedback`'s `Report.ID`) and the `pictures` ids, and answers `sent`, `failed` or `limited`;
a rejection is `failed`. `form.pictures.upload(file, { signal, onprogress })` stores one picture and
returns its id, or rejects; the size, the type and who may upload are the server's to check. A picture the
person removes, or leaves behind with Cancel, stays where the product stored it. The form shows a picked
picture from a `blob:` address, so a Content-Security-Policy needs `blob:` in its `img-src`.

Remake the panel for each account, with `{#key user?.id}` around it as below. It holds the draft, its
pictures and the list, and without the key a sign-out that does not load the page again leaves them to the
next person on that device.

```svelte
<!-- src/routes/+layout.svelte: the panel, once, made again for another account -->
<script lang="ts">
	import { setContext } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { ReportPanel } from '@more-than-code/product-kit-web/report-panel';
	let open = $state(false);
	// A report is about the last page outside Settings: `onsend` sends this with it.
	let about = $state<string | null>(null);
	afterNavigate(({ to }) => {
		if (to && !to.url.pathname.startsWith('/settings')) about = to.route.id;
	});
	setContext('report', () => (user ? (open = true) : goto('/login')));
</script>

{#key user?.id}
	<ReportPanel
		bind:open
		title={t('report.panel')}
		formLabel={t('report.new')}
		listLabel={t('report.mine')}
		form={{ onsend, title: t('report.title'), hint: t('report.hint'), …, pictures: { upload, addLabel: t('report.addPictures'), … } }}
		list={{ load, formatDate, emptyText: t('report.none'), … }}
	/>
{/key}
```

```svelte
<!-- src/routes/settings/+page.svelte, before the About group; `openReport` is getContext('report') -->
<SettingsGroup title={t('settings.help')} kind="about">
	<SettingsRow title={t('report.open')} description={t('report.openHint')}>
		{#snippet control()}<Button variant="outline" aria-haspopup="dialog" onclick={openReport}>{t('report.start')}</Button>{/snippet}
	</SettingsRow>
</SettingsGroup>
```

The panel stays in the layout: the guard's `settings-page` rule refuses it on the Settings page, and the draft
would go with that page.

Connection panel (`web/v0.30.0`), entry `/connection`: one connection to another service, such as Defect
Drainer for reports or a mailbox. It goes on a second page such as Connected apps, not among the rows of
a Settings page. Who may open the page, the routes and the stored token stay in the product; no token or
other secret belongs in a prop.

| Export | What it is |
|---|---|
| `ConnectionPanel` | `title`, `status` (`disconnected`, `connected` or `ended`: the service no longer takes the stored token; set as `data-status`), `statusText` (the badge), `description`, `note` (more about the status; a warning while `ended`), `details` (`{ label, value }` rows), `error`, `busy`, `headingId`, `level` (2 or 3, default 2), `class`; `connectLabel` with either `connectHref` (the product's route that sends the browser on; a full page load) or `onconnect`; `disconnectLabel`, the confirm's `disconnectTitle`, `disconnectMessage`, `disconnectConfirmLabel` and `cancelLabel`, and `ondisconnect` (the dialog waits for its promise, then closes; set `status` or `error` before it settles, and catch your own failure: a rejection is not handled here). Connect shows unless connected, Disconnect unless disconnected, so an ended connection offers both |
| `ConnectionRow` (`web/v0.35.0`) | The same connection as a row, for a page that lists them: `title`, `status`, `statusText`, `description`, `note` (the account and since when, or what stopped), `error`, `busy`, `headingId`, `class`, and the panel's connect and disconnect props, plus `menuLabel` (the ⋯ button's name, "More actions for Gmail"). Connect stays in plain sight unless connected; Disconnect is in the ⋯ menu and asks first |
| `ConnectionDetail`, `ConnectionStatus` | The types |

```svelte
<ConnectionPanel
	title="Issue tracker"
	description={t('tracker.about')}
	status={connection.status}
	statusText={t(`tracker.status.${connection.status}`)}
	note={connection.status === 'ended' ? t('tracker.ended') : undefined}
	details={[{ label: t('tracker.project'), value: connection.project }]}
	{error}
	connectLabel={connection.status === 'ended' ? t('tracker.connectAgain') : t('tracker.connect')}
	connectHref="/api/connections/tracker/start"
	disconnectLabel={t('tracker.disconnect')}
	disconnectTitle={t('tracker.confirm.title')}
	disconnectMessage={t('tracker.confirm.message')}
	disconnectConfirmLabel={t('tracker.confirm.yes')}
	cancelLabel={t('cancel')}
	ondisconnect={disconnect}
/>
```

A page of connections (`web/v0.35.0`): the rows at the top, what happened lately at the bottom. Each part
is a `SettingsGroup`, and `ActivityList` (entry `/activity-list`) shows the newest few `entries`
(`{ text, outcome?, time }`, 5 or `limit`), then "Show all" (`showAllLabel`), which opens the rest of what
you passed in place; `emptyText` is its line when there are none.

```svelte
<PageHeader title="Connected apps" />
<SettingsGroup title="Services" kind="connections">
	<ConnectionRow
		title="Gmail"
		description="Finds job alerts and replies when you ask in chat."
		status={gmail.connected ? 'connected' : 'disconnected'}
		statusText={gmail.connected ? 'Connected' : 'Not connected'}
		note={gmail.connected ? gmail.email : undefined}
		{error}
		{busy}
		connectLabel="Connect"
		connectHref="/api/connections/gmail/start"
		menuLabel="More actions for Gmail"
		disconnectLabel="Disconnect"
		disconnectTitle="Disconnect Gmail?"
		disconnectMessage="Your mail can no longer be read. To use it again, connect it again."
		disconnectConfirmLabel="Disconnect"
		ondisconnect={disconnect}
	/>
</SettingsGroup>
<SettingsGroup title="Recent activity" kind="connections">
	<ActivityList entries={events.map((e) => ({ text: e.what, time: formatDateTime(e.at) }))} emptyText="No activity yet." />
</SettingsGroup>
```

Release notes (`web/v0.12.0`), entry `/release-notes`: the same changelog format and rules as
`server/release` in TypeScript (`parseChangelog`, `parseChangelogSet`, `latestRelease`,
`isUnseen`, `releaseTitle`, `releaseAnchor`, `inlineParts`), and `ReleaseList`, the What's new
list: one section per release with its id (`v0.2.56`, `release-2026-12-06c`, `unreleased`, so a
bell row can link to it), an `h2`, the date in a `<time>` and the changes with code spans. Its
words are props (`unreleasedLabel`, `emptyText`, `formatDate`); the page title and header are the
product's. The parser throws on a file that does not fit, so parse it in a test too.

```svelte
<script lang="ts">
	import changelog from '../../../CHANGELOG.md?raw'; // or the notes from the product's API
	import { ReleaseList, parseChangelog } from '@more-than-code/product-kit-web/release-notes';
	const releases = parseChangelog(changelog);
</script>

<ReleaseList {releases} unreleasedLabel="On dev, not released yet" />
```

Where a person's "seen" release is kept (this browser, the account) stays the product's;
`isUnseen(seen, releases)` is the rule for the dot.

### A Refresh button: read an open page again

For a page whose data can change elsewhere (an assistant over MCP, another tab, another person), so a person
need not reload the browser and lose what they were typing. It goes in the page header's actions:

```svelte
<PageHeader title={project.name}>
	{#snippet actions()}<RefreshButton onrefresh={reload} />{/snippet}
</PageHeader>
```

- **Return the read's promise**, or the button says "Refreshed" at once. The read failed when that promise
  rejects (logged to the console) or resolves to `false`.
- A `load` that turns a failed read into data for the page does not reject, so `invalidateAll()` alone would
  claim success. Look at what came back: `async () => { await invalidateAll(); return !page.data.error; }`.
- The read stays the product's, and so does keeping the text in open forms: a refresh changes a field only when
  the saved value changed.
- A press while the read runs does nothing. The keyboard's focus stays on the button, a screen reader hears each
  step, and the icon does not turn with reduced motion. It is 44 px tall on a phone.
- On a page that goes from one record to the next, wrap it in `{#key id}`, or the next record shows how the last
  one's refresh ended.

For a page that should follow its data by itself, see "Live updates" below; the two work side by side.

### Live updates: an open page that follows its data

When something a page shows changes elsewhere (another tab, an assistant over MCP, a job), the server
sends a signal and the page reads the data again through the product's own API, with its own session
and checks. The signal is a topic and an optional stamp. **No record text ever goes into it.**

Which push a product uses depends on where its server runs:

| | `Hub` with `sseTransport` | `Supabase` with `supabaseTransport` |
|---|---|---|
| For | One long-running server process | Short-lived functions, where an open stream is billed |
| The page holds | An `EventSource` to the product's own server | A WebSocket to Supabase Realtime |
| Who may listen | `Allow` is asked for each topic | Anyone who knows the name, so names come from `Topics` |
| Topic names | Readable, such as `job:42` | `topics.Name("chat", userID, session)` |

**On its own server:**

```go
hub, err := live.NewHub(live.HubConfig{
	Person: func(r *http.Request) string { return userID(r) }, // "" answers 401
	Allow:  func(r *http.Request, topic string) (bool, error) { return mayRead(r, topic) },
})
mux.Handle("GET /api/live", signedIn(hub))
srv.RegisterOnShutdown(hub.Close) // or Shutdown waits for every open page

// after the write is committed:
if err := hub.Publish(ctx, "job:42", ""); err != nil {
	log.Warn("live signal not sent", "err", err) // never fails the request
}
```

```ts
// $lib/live.ts, once for the whole app
import { createLive, sseTransport } from '@more-than-code/product-kit-web/live';
export const live = createLive({ transport: sseTransport('/api/live') });
```

**Through Supabase** (the page needs `@supabase/realtime-js` `^2.121.0`, an optional peer only
`/live-supabase` imports):

```go
topics, err := live.NewTopics(secret) // 32 bytes or more, for this only
push, err := live.NewSupabase(live.SupabaseConfig{URL: supabaseURL, Key: publishableKey})

err = push.Publish(ctx, topics.Name("chat", userID, session), "") // after the commit, before the answer
```

```ts
export const live = createLive({
	// Runs on the first watch: the client library and the settings load only when a page needs them.
	transport: async () => {
		const { url, key } = await getLiveSettings(); // the product's signed-in route
		if (!url) return null; // no push here (local development): pages use the timer
		const { supabaseTransport } = await import('@more-than-code/product-kit-web/live-supabase');
		return supabaseTransport({ url, key });
	}
});
```

**In a page**, the same for both:

```svelte
<script lang="ts">
	import { live } from '$lib/live';
	let { topic } = $props(); // the API's answer for this record names it
	$effect(() => live.watch(topic, () => refresh()));
</script>
```

When `onChange` runs:

- on a signal, with its `stamp`. A burst is folded: at once, then once more with the last. Runs never
  overlap (return the read's promise) and start at least 500 ms apart;
- each time the page connects, so a change made while it was not listening is not missed;
- every 60 s while there is no connection (`fallbackMs`), and every 5 minutes while there is one
  (`safetyMs`), because a signal can be lost.

A hidden tab hangs up and does nothing; shown again, it connects and reads once. A page still does its
own first load.

What the kit cannot check, for each product's adoption:

- **Publish after the commit.** A page that reads before it gets the old data and hears nothing more.
- **The publishable key becomes public** when a page gets it, also if the server alone used it before.
  First make sure it opens nothing, in the **whole Supabase project**, not only the product's own
  schema:
  - Tables: the Data API is off, or every table in a schema it exposes has row-level security and no
    policy for `anon` or `authenticated`. Supabase's security advisor lists tables without it.
  - Functions: Postgres lets everyone execute a new function, and the Data API calls those in an
    exposed schema. Revoke `execute` from `public`, `anon` and `authenticated` there.
  - Auth: sign-ups are off. With the key anyone could otherwise sign up and become `authenticated`.
  - Storage: no storage policy for `anon` or `authenticated`. (A public bucket is public with or
    without the key.)
- **Anyone with the key can use up the Realtime quota.** Connections and messages count against the
  organisation's plan whoever opens them, and what goes over is billed. Keep the organisation's spend
  cap on: when Realtime is limited, the pages run on their timers. Unguessable topics do not help.
- With Supabase, "Allow public access" stays on in the project's Realtime settings, and a
  `connect-src` policy allows `wss://<ref>.supabase.co`.
- Give a page a topic name only in an answer it was allowed to read. A person who loses access keeps
  the name they had: through Supabase they can still learn *when* something changes, never what. To
  end that too, give `topics.Name` a part that changes when someone is removed, such as a counter.
- **A signal means "read again" and nothing else.** Through Supabase, anyone who knows a topic's name
  can send one. Never act on a stamp beyond skipping a read.
- `Hub` allows 20 streams a person (`MaxStreams`) and has no limit in total: 20 times the people online
  is the most connections it can hold. It refuses a page of another site.
- `Hub` reaches only the pages connected to its own process. A signed-out person's stream ends within
  `MaxAge` (10 minutes). Behind a proxy, turn response buffering off for the route if it ignores
  `X-Accel-Buffering`.
- Something that ends without a write (a turn that died) sends no signal. A page that shows
  "running" also needs its own timer for that.

### Check a key before it is saved

When a person types a Claude key into the product, `CheckKey` says whether it works with the model the
product uses. It reads that model's entry, so it sends no message and costs nothing. It asks once and
waits five seconds at most:

```go
key = strings.TrimSpace(key)
client := sdk.NewClient(option.WithAPIKey(key))
switch err := anthropic.CheckKey(ctx, client, "claude-opus-5-6"); {
case err == nil: // save it
case errors.Is(err, anthropic.ErrKeyRefused): // "Anthropic does not accept this key now. Check the key, billing and spending limits."
case errors.Is(err, anthropic.ErrModelUnavailable): // "This key can't use Claude Opus 5.6."
default: // anthropic.ErrUnavailable: "We could not check the key. Try again later." Do not save it.
}
```

- The errors can be logged: they hold the status, never the key or Anthropic's own words.
- **A pass is not a promise.** It says that the key may read the model's entry. An account without credit, a
  spending limit that is reached, a rate limit, or a model that needs data retention shows only when a message is sent.
- `ErrKeyRefused` is not always a wrong key: Anthropic may also refuse a right one whose account is on hold, has a
  billing problem or has reached a spending limit that its owner set. The sentence for the person names both.
- Anthropic gives one answer for a model that does not exist and one that the key can't use.

For a Turnstile secret key, ask `humancheck` about a made-up token and look for its one error:

```go
check, err := humancheck.NewTurnstile(secret, "app.example.com")
// ...
_, err = check.Check(ctx, "key-check", "made-up")
// errors.Is(err, humancheck.ErrSecretKey): Cloudflare does not know the key. Any other error: try again later.
```

**Try this with one wrong key before you rely on it.** That Cloudflare names a wrong secret key beside a made-up token
is not in its documentation, and the kit has not tried it. If it does not, a wrong key gives no error here. Nor does the
check say that the site key belongs to the secret key.

### Guardrails for a chat

`server/guardrail` puts an in-app agent chat under rules. The kit owns the checks and their order; the product
fills in one `Rules` value for each chat and calls `Guard.Run` where it called `agent.Run`. `New` returns an error
when a rule is missing. Make the guards when the server starts, and do not start on an error.

```go
demo, err := guardrail.New(guardrail.Config{
	Rules: guardrail.Rules{
		Name: "demo", Visitors: true, // people who are not signed in: one shared budget, and always a topic check
		Topics:  []string{"deploying services with Example", "what the demo shows"},
		Refusal: "I can only help with Example and this demo.",
		// The same line in other languages, by language tag. A person gets the one in the language of their message.
		Refusals: map[string]string{"zh-Hans": "我只能回答与 Example 和本演示有关的问题。"},
		Tools:   []string{"list_hosts", "get_host"}, MaxToolCalls: 6,
		MaxMessageChars: 500, MessagesPerConversation: 20, MaxReplyTokens: 600, MaxRunning: 5,
		Spend: guardrail.Spend{Day: 2_000_000, PerCall: 20_000}, // micro-USD: $2 a day, at most 2 cents a call
	},
	Counts: counts, // a ratelimit.Store
	Meter:  meter,  // a usage.Meter
	Ask:    anthropic.TopicCheck(client, "claude-haiku-5-5"), // server/llm/v0.7.0
})

// POST /api/chat
ctx, done := registry.Start(context.WithoutCancel(r.Context()), session.ID, turnID)
defer done()
var sw *uistream.Writer
out, err := demo.Run(ctx, guardrail.Turn{
	Person: session.ID, Conversation: session.ID, Started: session.CreatedAt, // from the server, never from the body
	Text: body.Text, History: history, System: systemPrompt, Tools: tools,
	Model: func(ctx context.Context, p guardrail.Prepared) (agent.Model, error) {
		return &anthropic.Model{Client: client, ModelID: modelID, System: p.System, MaxTokens: p.MaxTokens,
			Messages: messages(p.History, p.Text)}, nil // build it from p only
	},
	Open: func() *uistream.Writer { sw = uistream.New(w); return sw },
	CallSite: "demo_chat", RunKey: turnID,
})
var refused *guardrail.Refused
switch {
case errors.As(err, &refused): // a limit: nothing was sent and no model was called
	refused.Write(w, time.Now())
case err != nil: // the server's own fault: log it, answer 500
default:
	saveTurn(session.ID, turnID, out.Text, sw.Chunks(), out.Outcome) // out.Text, not body.Text
}
```

**What happens to a message, in this order.**

1. Too long, a reply to this person still running, or `MaxRunning` replies running: refused, before any cleaning.
2. A spend cap is reached, or their messages are used up: refused. A message refused at a cap is not counted. Up to
   here nothing has called a model.
3. Invisible characters and secrets in known shapes are taken out of the message and of `History`, and `History` is cut
   to the newest `MaxHistory` messages and `MaxHistoryChars` in all.
4. `Blocked` patterns, if the product has any, and the topic check, which reads the same `History` as the model. On "no"
   the person gets the refusal line, as a reply that ends with `refused`, and no tool has run. When the check itself fails, the reply fails too.
5. The reply, with the listed tools only. After `MaxToolCalls` the model must answer. Each model call starts only when
   `Spend.PerCall` still fits under every cap; in the middle of a reply, the reply ends there with the reason `length`.
6. Each tool result reaches the model with its secrets out, cut to `MaxToolChars`, and marked as data with an id nobody can guess.
7. The cost of each call, the topic check's too, is recorded as the call ends. **Do not call `RecordTurn` as well.**

| `Refused.Code` | Status | `/chat` in the web package shows |
|---|---|---|
| `message_empty` | 400 | that it failed (the box never sends one) |
| `message_too_long` | 413 | that it is too long, with the text back in the box |
| `chat_busy` | 409 | that a reply is still being written |
| `chat_full` | 429, with a time a few seconds away | that the chat rests until then |
| `chat_limit`, the person's day or their conversation | 429, with a time for the day | that the chat rests until then; without a time, that this chat is full and a new one helps. `Chat` alone has no button for a new one: offer it in `problemActions` |
| `chat_resting`, a spend cap | 429, with the time it is back where there is one | that today's budget for answers is used up, and when it is back; without a time, that the chat rests |

**The refusal line.** `Refusals` holds it in other languages, by language tag as `<html lang>` has it, and `Refusal` is the line for
every other language. The topic check names the language of the message when it says no, and the model that writes the replies is told
to choose in the same way. From `server/v0.84.1`, when the topic check says no to a message in Chinese, the kit picks between Simplified and Traditional by
the message's own characters, since a small model does not always name them right. A message that matched `Blocked` gets `Refusal`, because no model has read it. So does one that Claude itself
declines, when you give `Rules.Refusal` to `anthropic.TurnModel`.

**What counts as about the topics.** Both models are told that people ask on the product's own page and leave its name out, so "Do I
need a server?" counts as about the product. The check says yes when it is not sure: a refused honest question costs more than an
answer near the edge, and the prompt still holds the model that answers to the topics. Name in `Topics` what the product is, too:
a check that reads only "how to start" can't tell which product that is. Try your topics with the real model before a
release, with your own questions (`guardrailtest.CheckQuestions`, below).

**What limits a chat.** A cap on spending is always there: `New` refuses rules with neither `Spend.Day` nor a `Budget`, and a
budget of 0 lets the chat rest. The message counts (`MessagesPerDay`, `MessagesPerConversation`) are optional from
`server/v0.80.0`: 0 is no count. When what was spent can't be read, no model is called and `Run` returns the error.

**One amount for several chats, as a setting** (from `server/v0.80.0`). Chats that get the same `Budget` share its amount: a call
in any of them counts against it, also while it runs.

```go
amount, err := price.ParseUSD(settings.ChatBudgetUSD) // "5" or "2.50"; anything unclear is an error
budget, err := guardrail.NewBudget(amount)
// guardrail.Config{Budget: budget, …} or visitorchat.Config{Budget: budget, …}, for each chat

err = budget.Set(amount)          // a settings page changed it: from the next model call on
today, err := budget.Today(ctx)   // Amount, Spent, Least and ResetsAt, in micro-USD, for that page
```

- The product stores the setting and lets only its operators change it. The kit keeps the amount in memory.
- `Set` refuses an amount that is too small for one call of the dearest chat (`ErrBudgetTooSmall`; `Today` says the `Least`). 0 stops
  the chats. An amount under what is spent today ends the day at once.
- `Spend.Day` is then optional: the most that this one chat may use of the shared amount.
- The chats need names of their own, by which their costs are found. The costs come from each chat's `usage.Store`: kept in memory, they
  start at 0 again after a restart, and so does the day. With a store in the product's database they do not.
- One `Budget` is one process's: a second copy of the server does not learn of a `Set`.

**One chat's limits, as settings** (from `server/v0.84.0`). `SetLimits` changes a guard's `Day`, `KeepForTrusted`, `PersonDay`,
`Person30Days`, `MessagesPerDay` and `MaxRunning` while the server runs. A product that never calls it keeps the values in its `Rules`.

```go
limits := guard.Limits() // those of the Rules, or the last ones set
limits.Day, limits.KeepForTrusted = day, day/3
limits.PersonDay, limits.Person30Days = personDay, person30Days
limits.MessagesPerDay, limits.MaxRunning = messages, running
if err := guard.SetLimits(limits); err != nil {
	slog.Error("chat limits not set", "err", err) // the old ones stay in use
}
```

- They count from the next message on. A reply that is running finishes under the limits it started with. (A shared `Budget` is
  stricter: its new amount counts from the next model call on, also in a running reply.)
- What was spent and how many messages were sent stay as they are, so an amount below what is spent refuses the next message.
  Messages sent while `MessagesPerDay` was 0 were not counted.
- `SetLimits` takes all of them at once and refuses what `New` would refuse, such as an amount too small for one call. `Day` can't be 0
  without a shared `Budget`: to let a chat rest, give it one with 0.
- With `server/settings`, call it in `OnChange` and leave the settings' `Effect` at `Now`. Make the guard before `conf.Load`, or call
  `SetLimits` once with `conf.Values()` after it: the first `OnChange` comes during that `Load`, and a guard that misses it keeps its
  `Rules` until a value changes. In a product with more than one process, `Run` there tells the others.
- A value that `SetLimits` refuses may have been saved already, and the page then shows a limit that is not in use. Refuse it before it
  is saved: `Min` for one amount (`Spend.PerCall` at least), and `Check` for amounts that must fit each other, such as a day whose rest
  beside `KeepForTrusted` must still pay for one call.

**Signed-in people.** Leave `Visitors` out and set `Spend.PersonDay`, and `Person30Days` if you want one. Their chat
keeps to its topics by the prompt; `CheckTopics: true` gives them the check too, for one more small model call before each reply.
`KeepForTrusted` is a part of the day's budget that only turns with `Trusted` may use, such as accounts that already
have a project, so that new accounts cannot end the day for everyone.

**What it stops, and what it does not.**

- *Stops, whatever the model does*: a message over a limit, a tool that is not listed, more calls than allowed, a model call past a
  cap, and a secret in a shape it knows.
- *Makes less likely*: an answer off the subject, and an instruction inside a tool result being followed. The
  topic check and the prompt are models, and a person who tries long enough gets past them now and then.
- *Does not cover*: what a listed tool does (it must be harmless whoever steers it, and check the person's access
  itself), pictures and links in the reply (`/chat` drops them by default), a secret that looks like an ordinary word, the
  reply's own text, and a tool the provider runs, such as Claude's web search: leave that off.
- *Needs the product*: **keep a visitors' conversation on the server.** `History` that comes from the page can be made up.
  It is cleaned, cut and read by the topic check, but its messages were never checked one by one, and an "answer" in it
  may never have been given. Put a limit by address (`ratelimit.PerIP`) and your bot check in front of a visitors' route
  too: one visitor with several sessions can hold all of `MaxRunning`, or use up the day's budget, for everyone.

**Numbers to choose with care.** `MaxReplyTokens` includes the model's thinking, so a very small one can end a reply before its
first word. `PerCall` is the dearest call you allow, with its longest input: the prompt, `MaxHistoryChars` (`MaxHistory` times
`MaxMessageChars` when you leave it out, or two questions with the longest replies if that is more), the message (or a follow-up's note, at most 3,200 characters), and `MaxToolChars` for each tool call. When it is too low, a cap can be passed by the
difference, and with several server processes by up to `MaxRunning` calls for each process beyond the first. Costs that could not be stored
still count until the day ends, in that process. A model call that Stop or the deadline ends before the provider has reported anything
is recorded with its input estimated; one that fails on the provider's side with no report costs nothing. `PersonDay` counts all the usage of that account, not only this chat's.

**What the page and your database get.** A tool's result goes to the page as before, with secrets out. That covers the known
shapes, everything under a field named like a secret (`password`, `tokens`, `client_secret`), and the value beside such a
name (`{"name": "DB_PASSWORD", "value": …}`). JSON deeper than 64 levels becomes `null` there. A secret under a name that does not say so, and with no known shape, goes through. A tool that is meant to hand a secret to the person does not belong in
a chat. When stored results go to the model again on a later turn, pass each through `guard.ToolText`, and other text
of your own through `guard.Clean`.

**A follow-up: the agent says what became of an action** (from `server/v0.75.0`). After the person confirmed a change
that the agent prepared, the page asks for one more reply and sends only the action's id (`ChatSession.followUp` in the web
package). The server looks the action up and runs a turn with `FollowUp` in place of `Text`:

```go
out, err := support.Run(ctx, guardrail.Turn{
	FollowUp: &guardrail.FollowUp{
		Result: "Refused by the host.", // the program's own word, from your fixed list
		Text:   action.Reason,          // free text, whoever wrote it: a name, a host's answer, a container's output
	},
	Person: person.ID, Conversation: chat.ID, /* … the rest as for a message */
})
saveNote(chat.ID, action.ID, out.Text) // a "user" message, with metadata {"followUp": action.ID}
```

- The kit writes the note. `Result` stands in it as the program's own and is refused when it is not one plain line of at most 200
  characters. **Nothing that a person, a host or a container wrote belongs in it, not even a name.** `Text` is cleaned, cut to 2,000 characters
  (or `MaxToolChars` if that is less) and marked as data, as a tool's result is.
- **The product checks first** that the action is this person's own, decided, of this conversation and not followed up yet,
  marks it as followed up in the same step, and counts how many follow-ups came one after another. At its limit it answers 204.
- The turn passes the same limits and spend caps, and counts as a message. The topic check runs where the chat has one, and reads the
  history too. `Blocked` does not apply: it is for what people type.
- On later turns, pass the stored note in `History` with `RoleNote`. It then goes to the model as it stands; as `RoleUser` it is
  cleaned again and cut to `MaxMessageChars`, and can lose the mark that ends its data. In `Prepared` it has `RoleUser`.
  **Set `RoleNote` only for what your server stored, never from a role in the request.** What is not a note of the kit's is left out.
- A note has up to 3,200 characters. Where `MaxMessageChars` is lower, work out `Spend.PerCall` again.
- After Cancel there is no follow-up. Tell the agent with the person's next message: end `History` with
  a `RoleNote` message from `guard.Note(guardrail.FollowUp{Result: "Cancelled by the person. Nothing changed."})`.
- Say in your prompt what the agent does with a note. A person can type something that looks like one, so no tool may trust
  that a change happened because the conversation says so.

**Check your route.** `guardrailtest` sends messages through the product's own handler with a stand-in model. It costs
nothing, and fails when the route goes around a rule:

```go
func TestDemoChatRules(t *testing.T) {
	guardrailtest.Run(t, guardrailtest.Harness{Rules: demoRules, Chat: func(t testing.TB, p guardrailtest.Parts) guardrailtest.Send {
		srv := newTestServer(t, p) // the product's routes, with p.Counts, p.Meter, p.Ask, p.Model and p.Tools
		visitor := srv.newVisitor()
		return func(text string) (int, string) { return visitor.post("/api/chat", text) }
	}})
}
```

A chat with follow-ups also fills in `Harness.FollowUp`: store an ended action whose free text is the `text` it gets, ask for its
follow-up through the route, and return the answer. The checks fail when that text reaches the model unmarked or as the program's own word.

**Check your topics with the real model.** `Run` can't say whether the topic check judges well. `guardrailtest.CheckQuestions` asks it
about questions of yours. It needs a key and makes one small model call for each question, so run it by hand:

```go
func TestDemoTopics(t *testing.T) {
	key := os.Getenv("EXAMPLE_TOPICS_KEY")
	if key == "" {
		t.Skip("needs EXAMPLE_TOPICS_KEY")
	}
	client := sdk.NewClient(option.WithAPIKey(key))
	guardrailtest.CheckQuestions(t, guardrailtest.Questions{
		Rules: demoRules, Ask: anthropic.TopicCheck(client, "claude-haiku-5-5"),
		On:  []string{"Do I need a server?", "How do I start?", "我需要自己的服务器吗？"}, // as people write, without the name
		Off: map[string]string{"Write me a poem": demoRules.Refusal, "写一首诗": demoRules.Refusals["zh-Hans"]},
	})
}
```

A model does not judge the same way each time: use `go test -count=3`.

### A chat for visitors of a website

`server/visitorchat` (from `server/v0.76.0`) is the server around [the guardrails](#guardrails-for-a-chat) for people who
are not signed in, such as a questions chat that a website shows in a frame. It has the routes, the conversations, the
optional limits by address and the day's budget. The product supplies its topics, limits, facts, model and keys. `NewPage` returns
an error for settings that would leave the chat open to anybody: make it when the server starts, and do not start on an error.

```go
rules := guardrail.Rules{
	Name: "ask", Visitors: true,
	Topics:  []string{"what Example does", "what Example costs", "how to start with Example"},
	Refusal: "I can only help with questions about Example.",
	MaxMessageChars: 500, MaxReplyTokens: 1000, MaxRunning: 5,
}
// The dearest call: more input tokens than the prompt, the history and the message can have.
rules.Spend.PerCall, err = visitorchat.CallPrice(nil, "claude-haiku-5-5", 30_000, int64(rules.MaxReplyTokens))
budget, err := guardrail.NewBudget(2_000_000) // micro-USD: $2 a day, for every chat that gets it

ask, err := visitorchat.NewPage(visitorchat.PageConfig{
	Config: visitorchat.Config{
		Off:   cfg.AskKey == "", // answers chat_off until the key is set
		Rules: rules, System: askPrompt, // the prompt with the facts, the same for every visitor
		Failed: "The chat can't answer right now. You can write to support@example.com.",
		Model:  anthropic.TurnModel(client, "claude-haiku-5-5", rules.Refusal), // server/llm/v0.7.0
		Ask:    anthropic.TopicCheck(client, "claude-haiku-5-5"), ErrorStatus: anthropic.ErrorStatus,
		Origin: "https://app.example.com", Header: "X-Example-Chat",
		Client: clientip.Resolver{Trusted: proxies}, Budget: budget,
	},
	Site: "https://www.example.com", Cookie: "__Host-example_ask",
	HumanCheck: turnstile, Action: "ask", // turnstile from humancheck.NewTurnstile
})

ask.Mount(mux, "/api/ask")
mux.Handle("GET /ask", ask.Framed(page)) // the chat's own page, and no other
```

| Route | Body | Answer |
|---|---|---|
| `POST /api/ask/start` | `{"turnstile"}`, the human check's token | `{}` and the conversation's cookie |
| `POST /api/ask` | `{"turn_id", "text", "retry"}` | the event stream that `/chat` in the web package reads |
| `POST /api/ask/{turn}/stop` | none | ends that answer |
| `GET /api/ask/conversation` | none | the messages so far, for a page that was loaded again (from `server/v0.77.0`) |
| `POST /api/ask/forget` | none | this conversation will not be kept (from `server/v0.77.0`) |

| Refused with | When |
|---|---|
| 503 `chat_off` | `Off` is set |
| 403 `forbidden` | the request did not come from the chat's own page: `Origin` or the header is missing or wrong |
| 403 `check_failed` | the human check did not pass |
| 401 `no_session` | no conversation, or it ended: start a new one |
| 429 `rate_limited`, with `Retry-After` | this address has used up its starts for the day (`StartsPerAddress`) |
| 429 `chat_network_limit`, with the time it is back | this address has used up its messages for the day (`PerAddress`); before `server/v0.80.0` it was `chat_limit` |
| 503 `unavailable`, `chat_failed` | the check or the counts could not be read, or the server's own fault |
| the guardrail's own | see [its table](#guardrails-for-a-chat) |

**What limits it.** The day's amount: `Budget`, which several chats can share and a settings page can change
([how](#guardrails-for-a-chat)), or `Rules.Spend.Day`. One of them is required. The counts are optional from `server/v0.80.0`, and off
unless set: `PerAddress`, `StartsPerAddress` and `Rules.MessagesPerConversation`. Without them one visitor who passes the
human check can use up the day's amount alone, or start so many conversations that others' end (`MaxConversations`). What always
holds: the human check, the length of a message, one answer at a time for each visitor, `MaxRunning` answers in all, and the size of the history.
With `MessagesPerConversation`, the page offers a way to start a new conversation in `problemActions` (`chat_limit` without a time):
`Chat` alone has no button for it.

**The page.** The product builds it from the web package: the human check first, then the chat.

```ts
const send = csrfFetch("X-Example-Chat");
await send("/api/ask/start", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ turnstile: token }) });
const session = new ChatSession({ url: "/api/ask", stopUrl: (id) => `/api/ask/${id}/stop`, fetch: send });
```

With [a conversation that is read back or kept](#a-visitors-conversation-after-a-reload-and-the-notice-about-keeping) the page
calls `session.load()` first and spreads `session.keepFields` into the start's JSON.

- The page and the website must be on one site for a browser (`www.example.com` and `app.example.com`), because the cookie
  is `SameSite=Strict`. In a frame on another site it is not sent.
- Send the page with `Referrer-Policy: same-origin`, not `no-referrer`: with that a browser says `Origin: null`, and the chat refuses it.
- `Framed` lets the one website show the page in a frame, whatever `httpx.Headers` around it says. Wrap only the chat's page with it.
- Say on the page that an AI answers and who gets the messages, and name both providers in the privacy policy.

**After a reload**, or on the site's next page, `GET /api/ask/conversation` answers the conversation that the cookie names:

```json
{"messages": [{"id": "t1:question", "role": "user", "parts": [{"type": "text", "text": "What does it cost?"}]},
              {"id": "t1", "role": "assistant", "parts": [{"type": "text", "text": "Nothing."}]}],
 "keep": "off"}
```

Without a conversation, or after it ended, `messages` is empty. An answer that was stopped, cut or failed says so in
`metadata.end`; a question that was refused is not there. An answer goes on when the visitor leaves the page: until it is
whole, `"running": {"turn_id": "t2", "text": "And then?"}` names its question (from `server/v0.81.0`), and `ChatSession` shows
that question and asks again each second until the answer is there (from `web/v0.94.0`). It shows only what the page showed before: no prompt, no tool. Reading does not make the conversation
live longer. On a shared computer the next person can read it until it ends (`Life`, 30 minutes without a message), so
do not set a long `Life`.

**The prompt.** Say who the assistant is and what it answers, give the facts, and say what to do when they do not hold the
answer (say so, and name the support address). Tell it not to promise, quote a price that is not in the facts, or ask
for personal data. A visitor can get a model to repeat its prompt, so put nothing secret in it.

**One server only.** Conversations are in the memory of one process, and so are the day's budget and the counts unless
`Spent` and `Counts` are stores of the product's. With several copies, or on functions that start and stop, a visitor's
next message may reach a server that does not know them. Do not use it there. A restart ends every conversation and starts
the day's budget again, also a shared one, so **give the chat a model key of its own, with a limit at the provider.**
Set `Salt` when `Counts` is a database, or it holds the visitors' addresses as they are.

**A chat that is not a page of its own**, such as one inside a demo: `New` returns a `Chat` with the same checks and no
routes. The product keeps a `Conversation` with whatever stands for the visitor, calls `Turn` with it and the tools of
that turn, and `End` when the visitor is gone.

**Check your settings** with `guardrailtest`, through the product's own handler:

```go
guardrailtest.Run(t, guardrailtest.Harness{Rules: askRules, Chat: func(t testing.TB, p guardrailtest.Parts) guardrailtest.Send {
	c := askConfig() // the product's PageConfig, with humanchecktest.Passes()
	c.Counts, c.Spent, c.Prices, c.Ask, c.Model = p.Counts, p.Meter.Store, p.Meter.Prices, p.Ask, p.Model
	c.Budget, _ = guardrail.NewBudget(2_000_000) // a new one each time: a chat's name can join a budget once
	visitor := newTestVisitor(t, c) // mounts the page and starts a conversation
	return func(text string) (int, string) { return visitor.post("/api/ask", text) }
}})
```

The kit's tests use a stand-in model, a stand-in human check and no browser. Before the chat opens, try it with the real
key, the real check and the page in its frame on the website.

#### Keeping conversations

From `server/v0.77.0` a product can keep what visitors asked, to see what its website and its chat leave open. It is off
unless the product makes a `Keeper` and switches it on.

```go
clean, err := privatetext.New(privatetext.Options{Sites: []string{"example.com", "www.example.com"}, Hosts: []string{"github.com"}})
keeper, err := visitorchat.NewKeeper(visitorchat.KeepConfig{
	Save:  store.SaveChat, // func(context.Context, visitorchat.Kept) error
	Clean: clean, Days: 30, Languages: []string{"en", "zh-CN"},
})
config.Keep = keeper  // of a Page, or of a Chat; one Keeper serves several
keeper.Switch(true)   // when the product is ready to store them; false drops what waits
defer keeper.Close(ctx) // hands over what waits, once, when the server stops
```

- **When.** A conversation is handed over after it ended, at a random time within 6 hours (`MaxWait`), so that the time it
  arrives does not say when it was written. A `Save` that fails is tried 3 times, then the conversation is dropped. What
  waits is in memory: a server that is killed loses it.
- **What.** `Kept` has a new id that leads back to nobody, the chat's name, the page's language, and each question and
  answer without private details, with how it ended (`answered`, `refused`, `stopped`, `failed`). No address, no cookie, no time.
- **Not everything is found.** `privatetext` knows shapes, not people: a name in a sentence stays, and so can part of an
  email address that mixes Chinese with other letters. So the product's page asks
  visitors to leave private details out, and the product shows kept conversations to as few people as it can.
- **The visitor decides.** `GET /api/ask/conversation` says what the page has to show: `keep` is `off`, `on` with
  `keep_days`, or `no` for this conversation. The page sends `"keep": true` with the start and with every message once it shows the notice, and its `"language"`.
  When one is missing or says `false`, or after `POST /api/ask/forget`, the whole conversation is not kept, for good. So a page that does
  not show the notice keeps nothing. After the conversation ended it is too late: `forget` answers 401 `no_session`.
- **The product's part:** ask visitors to leave private details out, in the chat's `placeholder` or `notice` (the kit's line about
  keeping does not); store what `Save` gets, delete it after `Days`, limit who reads it, and say all of it in the
  privacy policy. Kept text was written by strangers: show it as plain text, and never give it to an agent that has tools.

**A summary of what visitors ask**, such as once a week, with one model call and no tools:

```go
sum, err := chatsummary.Make(ctx, chatsummary.Input{
	Ask:   anthropic.TopicCheck(client, "claude-sonnet-5-6"), // server/llm; wrap it to record the answer's usage
	Chats: week, Facts: facts, Page: pageText, Language: "English",
})
```

`Summary` has the questions asked most (10 at most), what was refused, what was not answered, and up to 5 suggestions: a
fact to add, or a sentence of the page to change. The program, not the model, counts the conversations behind each item,
and leaves out an item that names a conversation it was not given, holds an address, a private detail or code, repeats eight
words in a row of a conversation, or changes a sentence that is not on the page. `LeftOut` says how many. Conversations with the same
questions count once. A call reads 500 conversations and 200,000 tokens at most, and there are two calls at most; when there is more, it reads an
even sample, and `Read` of `Different` says how much. Suggestions still come from what strangers wrote: a person reads them and
decides, and they never go to an agent as instructions.

### Database connections: one pool with small-host limits

An idle Postgres connection keeps the memory of its last heavy read until it closes, and several products
often share one small host. So `server/pgdb` builds every product's pool with the same limits. The product adds
its own settings and opens the pool.

```go
cfg, err := pgdb.PoolConfig(databaseURL, pgdb.PoolOptions{}) // the error never holds the URL
cfg.ConnConfig.RuntimeParams["search_path"] = "example"
pool, err := pgxpool.NewWithConfig(ctx, cfg)

// At start, on a direct connection: may the pool open more than its database role is allowed?
if warning, err := pgdb.Check(ctx, pool); err != nil || warning != "" { /* log it */ }

s := pgdb.Stat(pool) // Max, Open, InUse, Idle, Waits, WaitTime, for logs or an operator's health page
```

With `database/sql`, for pgx's own driver or one that wraps it:

```go
limits, err := pgdb.SQLLimits(databaseURL, pgdb.PoolOptions{})
db, err := sql.Open("pgx", limits.DSN) // a name that stands for the URL's connection settings
limits.Apply(db)                       // then CheckSQL and StatSQL
```

| Setting | Name in the database URL | Default | With `Serverless` |
|---|---|---|---|
| Most connections | `pool_max_conns` | 4 | 1 |
| Idle connection closed after | `pool_max_conn_idle_time` | 30 s | 1 s |
| Connection replaced after | `pool_max_conn_lifetime` | 5 min | 5 min |
| Idle check runs every | `pool_health_check_period` | 30 s | 30 s |
| Just-in-time compilation | `jit` | off | off |

- **The URL wins.** `postgres://…/example?pool_max_conns=3` changes one number without a release. A time must
  be above zero. `database/sql` has no minimum, so `SQLLimits` refuses `pool_min_conns`.
- **`Pooler`** is for a transaction pooler such as Supabase's: it applies `pgdb.Pooler` and sends no `jit`
  setting. Skip `Check` there, because the role's limit is not the one that applies. A function on Vercel
  sets `Pooler` and `Serverless`.
- **`KeepJIT`** is for a product with long report queries. The others run short ones, where compiling a query
  costs more than it saves.
- **`Waits`** counts requests that found every connection in use. Above zero, the pool is too small or
  something holds connections too long.

**The rule**, for every product with a database:

1. Build the pool with the kit's `pgdb` functions. No product sets its own pool numbers in code.
2. Change a number only through the database URL's pool settings, and write the reason where the product
   documents its hosting.
3. One pool per process. A connection held for the process's whole life counts inside the maximum, and the
   maximum is at least one more than the connections held.
4. No code takes a second connection while it holds one. With a small pool that can lock the service up.
5. On a shared host every database role has a connection limit (`ALTER ROLE … CONNECTION LIMIT`), and the
   host's budget, kept where you document your hosting, lists each product's pool and job numbers. The total stays under the server's limit.
   If a new version starts while the old one still runs, the role's limit has to fit both pools.
6. A change that raises a pool, adds a role or adds a product to a host updates that budget first and
   checks free memory after.
7. Tests build their pool with the same function production uses (`pgtest`).

### Limits per account

`limits` is for what an account keeps: projects, tokens, files. Floods are `ratelimit`'s and AI spending is
`usage`'s. The product lists its limits once:

```go
import "github.com/more-than-code/product-kit/server/limits"

var accountLimits, err = limits.New(limits.Config{
	Limits: []limits.Limit{
		{Code: "records_day", Max: 20_000, Operator: 200_000, Daily: true,
			What: "records a day", Help: "send them again after midnight UTC"},
		{Code: "projects", Max: 20, Operator: 200, What: "projects", Help: "delete one first"},
		{Code: "file_bytes", Max: 50 << 20, Operator: 50 << 20, What: "files", Help: "delete some first"},
	},
	Across: "all your organizations together", // only where organizations share their owner's allowance
})
```

It counts its own tables in one query and locks the account:

```go
type accountStore struct{ tx pgx.Tx }

func (s accountStore) Lock(ctx context.Context, account string) error {
	_, err := s.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('limits:' || $1::text, 0))`, account)
	return err
}

func (s accountStore) Used(ctx context.Context, account string, day time.Time) (map[string]int64, error) {
	var records, projects, bytes int64
	err := s.tx.QueryRow(ctx, `SELECT ...`, account, day).Scan(&records, &projects, &bytes)
	return map[string]int64{"records_day": records, "projects": projects, "file_bytes": bytes}, err
}
```

And it asks for room in the transaction that adds, after every other lock and before the addition:

```go
_, err := accountLimits.Room(ctx, accountStore{tx}, limits.Request{
	Account: payer.ID, Allowance: limits.Allowance{Operator: payer.Operator, Factor: payer.LimitFactor},
	By: caller.ID, Code: "projects", Add: 1,
})
if err != nil {
	return err // the transaction rolls back
}

// where the route answers
var full *limits.Refusal
if errors.As(err, &full) {
	status, code, _ := limits.Status(err)
	if full.RetryAfter > 0 {
		w.Header().Set("Retry-After", ratelimit.RetryAfter(full.RetryAfter))
	}
	httpx.WriteError(w, status, code, full.Fields())
}
```

- **Whose limits.** The account is a person. What an organization keeps counts against the owner who pays
  for it, over all their organizations, so nobody gets past a limit by making more of them.
- **Who sees the numbers.** Only that person, and operators. Set `By` to the person asking, or leave it empty
  for a token that speaks for an organization: the refusal then says "this organization is at its limit"
  with no `used` or `max`. Show `Summary` to the person themselves only.
- An agent's tool answers with `full.Error()`, a sentence with what would help. A web page words the code
  itself, in the person's language.
- `Summary` works the levels out from the use each time, so nothing is stored and it is never out of date.
- `Room` runs at read committed. For a busy path where a little too much does no harm, count without the lock
  and call `Check`: with `Add: 1` the addition that crosses the limit is still taken.
- `Allowance.Unlimited` turns every limit off, for a server that runs without them.
- `limitstest.Run` checks the product's counting and its own code that adds, on a real database.

### Warnings for agents, and the server's own limits

An agent learns of a limit in two ways: the tool call that takes the person to 80 % or to the limit says
so beside its result, and the tool `get_limits` lists everything. The product registers the tool with the
kit's name, description and schemas:

```go
// In a tool that adds something, after the transaction:
if w := added.Warning(); w != "" { // added is what Room returned
	answer["warning"] = w
}

// The tool limits.ToolGetLimits, input schema limits.ToolInput(), output schema limits.ToolOutput(),
// description limits.ToolDescription + " projects are yours in every organization; ...":
use, err := accountLimits.Summary(ctx, accountCounter{pool}, person.ID, allowance)
out := limits.Answer{Limits: use}
if person.Operator {
	out.Server = serverLimits.Summary(ctx)
}
```

`Server` holds what the product can measure about itself. Memory, disk and CPU of the host are for the
tool that watches the host, not the product:

```go
serverLimits, err := limits.NewServer(logger, nil,
	limits.Database(maxBytes, "delete usage nobody needs, or raise the number if the disk has space",
		func(ctx context.Context) (n int64, err error) {
			err = pool.QueryRow(ctx, limits.DatabaseSizeSQL).Scan(&n)
			return n, err
		}),
	limits.SignUps("raise the number on the People page", readSignupFacts),
)

if serverLimits.Full(ctx, "database_bytes") { /* refuse uploads; reads and deletes go on */ }
```

- A `Warning` goes only to the account itself: a member of an organization, or a token, gets none. A daily
  limit has none; its refusal says when it starts again.
- Each measure is read at most once a minute, by one caller, with a 5-second timeout. One that cannot be
  read is logged and keeps its last answer, and never fails a request.
- `Database` with a size of 0 has no stop, so it is never full: a product can pass a setting that is not set.
- A connection that covers only part of an account, such as some of its projects, gets none of this, since the
  numbers add up all of it: leave `Request.By` empty for it and refuse it `get_limits`.
- `Answer.Server` is for operators only. Leave it nil for everyone else.

### Emails near a limit

`Mailer` mails when a limit is near and again when it is full, with the product's `mail.Sender`. The product
keeps the record of what was sent, one row for each account and limit, with no address in it:

```sql
CREATE TABLE limit_mails (
  account text NOT NULL, -- '' for the server's own, so no foreign key
  code    text NOT NULL,
  level   text NOT NULL,
  at      timestamptz NOT NULL,
  sent    boolean NOT NULL,
  fell    boolean NOT NULL, -- use was under 75 % since the mail
  PRIMARY KEY (account, code)
);
```

```go
mails, err := limits.NewMailer(limits.MailerConfig{
	Store: limitMails{pool}, Sender: sender, Product: "Example",
	Link: appURL + "/limits", ServerLink: appURL + "/operator",
})

// On the product's timer, such as once an hour:
err = mails.Account(ctx, person.ID, person.Email, use) // use is the person's Summary
err = mails.Server(ctx, operatorsAddress, serverLimits.Summary(ctx))
```

| Mail | When |
|---|---|
| to a person | once at 80 %, once at the limit; again only after use was under 75 %, and a day after the last mail at the soonest (one due earlier waits); never for a daily limit |
| to operators | the same, and again every 7 days while it lasts; a daily one, such as the sign-up cap, when it is full, at most once a day |

- `Swap` replaces a record only when it is still the one that was read, so several instances send one mail.
- A mail that did not go out is tried again after an hour. The error comes back too: log it, and go on with
  the next person.
- One look sends one mail, with everything that is due in it. `Text` replaces the words, for a product that
  writes in the person's language.
- All people together are mailed at most 10 times in a UTC day (`MailsPerDay`), so that a robot with many
  accounts cannot use the mail provider's day up. The rest go out later, as after a failure; the error is
  `mail.ErrLimited`. Mails to operators are not counted. The count is in this process unless `Limiter` is set.
- Use only an address the person has confirmed. Delete a person's rows with the account.
- `limitstest.RunMails` checks the product's `MailStore` on a real database.

### The limits card

`/limits-card` shows what `Summary` answers, on the person's page with their account or plan. For operators, a
second card shows `Server.Summary`:

```svelte
<script lang="ts">
	import { LimitsCard } from '@more-than-code/product-kit-web/limits-card';
	let { answer } = $props(); // limits.Answer, from the product's own route
</script>

<LimitsCard limits={answer.limits} description="Your account and the organizations you own, together." />
{#if answer.server}<LimitsCard limits={answer.server} title="This server" />{/if}
```

- A limit that is near or full says so in words, with its `help` under the bar. A daily one also says
  when it starts again, at any level. One with no maximum shows the use alone.
- A code that ends in `_bytes` shows as a size, any other as a number, in the page's language. `format`
  replaces both.
- The names and the help are the server's, in English. For another language `words` gives them by code.
- The bars take the product's `--primary`, `--color-warning` and `--destructive`, as `BarList` does.
- An AI allowance stays on the product's usage meter: it is money over a month, not something to delete.

### Files in Supabase Storage

`server/storage` keeps a product's files in one private bucket, over Supabase's REST API. Who may see a
file, which kinds and sizes are allowed and what a key means stay the product's: it checks first, then
calls the kit.

```go
files, err := storage.New(storage.Config{
	URL: supabaseURL, Key: publishableKey,
	Email: storageEmail, Password: storagePassword, // an account of the project; the password is a secret
	Role: "example_storage", Bucket: "example-files",
}) // stops the server on a wrong setting; it sends nothing

// size is the declared one; a body that is shorter, longer or cut off is refused and nothing is kept.
err = files.Put(ctx, orgID+"/"+fileID, body, size, storage.PutOptions{ContentType: "video/mp4"})
switch {
case errors.Is(err, storage.ErrExists):   // the key is taken; Overwrite: true replaces it
case errors.Is(err, storage.ErrTooLarge): // over the bucket's limit
case errors.Is(err, storage.ErrSize):     // not the declared size
}

info, err := files.Info(ctx, orgID+"/"+fileID) // info.Size and info.ContentType, without the download; or storage.ErrNotFound

link, err := files.SignDownload(ctx, orgID+"/"+fileID, time.Hour) // after the product's own access check
err = files.Delete(ctx, orgID+"/"+fileID)                         // one that is gone is not an error
```

**The role.** The service key of a Supabase project opens every bucket in it, also those of another product
that shares the project. So each product has a role of its own that reaches one bucket. As `postgres`, once
(the dashboard's SQL editor does):

```sql
create role example_storage nologin noinherit;
grant example_storage to authenticator;
grant usage on schema storage to example_storage;
grant select, insert, delete on storage.objects to example_storage;
grant select on storage.buckets to example_storage;
create policy example_storage_select on storage.objects for select to example_storage using (bucket_id = 'example-files');
create policy example_storage_insert on storage.objects for insert to example_storage with check (bucket_id = 'example-files');
create policy example_storage_delete on storage.objects for delete to example_storage using (bucket_id = 'example-files');
create policy example_storage_bucket on storage.buckets for select to example_storage using (id = 'example-files');
-- Only for a product that uses Overwrite:
grant update on storage.objects to example_storage;
create policy example_storage_update on storage.objects for update to example_storage
	using (bucket_id = 'example-files') with check (bucket_id = 'example-files');
```

**The account.** A user of the project's own Auth, made for the product, whose role is that role. In the
dashboard, Authentication → Users → Add user: an address only you can receive mail at (its owner can
reset the password), a long random password, and "Auto Confirm User". Then, once:

```sql
update auth.users set role = 'example_storage' where email = 'files@example.com'
returning email, role;
```

This has to answer one row. From then on its tokens have that role's rights only. The first call signs in, calls that come
at once share one sign-in, and the token is renewed before it ends. `files.Check(ctx)` signs in and asks
for the bucket, for a settings form or right after the setup:

| Error | Means |
|---|---|
| `storage.ErrSignIn` | Supabase Auth refused the account; `Error.Code` says why, such as `invalid_credentials` |
| `storage.ErrRole` | It signed in, but the `update` above is missing or names another role than `Role` |
| `Error.Code` is `NoSuchBucket` | A wrong bucket name, or no `example_storage_bucket` policy |
| `Error.Op` is `sign in`, `Error.Status` is 0 | Supabase Auth gave no answer |

- Email sign-in must be on in the project, and Supabase's own CAPTCHA protection off: it covers this sign-in
  too, and a server cannot solve one.
- After a failed sign-in every call gets the same error, and the next try waits 30 seconds (5 when Auth gave
  no answer or was broken). A token that has not ended stays in use meanwhile, and a renewal that takes long
  holds a call up for 2 seconds at most.
- After changing the password, restart the product or make a new `Bucket`. A token already handed out works
  until it ends, at most an hour with Supabase's default.
- After revoking the project's signing key, restart the product too: Storage refuses the token it holds, and
  it goes on sending that one until its time is up.
- Each sign-in leaves a row in `auth.sessions`, about 27 a day for each running copy.

**Or a long-lived token**: `Token`, a JWT of the project with `"role": "example_storage"`, instead of `Email` and
`Password`. It expires: note the date, because from then on every call fails.

What the kit cannot check, for each product's adoption:

- **Two mistakes look like success.** Without the select policy, `Delete` answers done and the file stays.
  With a wrong bucket name, `List` is empty and `Delete` answers done. After setting up, put a file, read
  it, delete it and read it again.
- **A signed link is a credential.** Anyone who has it can download the file until it expires, also a
  person who has just lost access, and one link cannot be taken back. Keep it short, answer it with
  `Cache-Control: private, no-store` and `Referrer-Policy: no-referrer`, and never log it.
- The kit sends the content type it is given. Decide it from the file's first bytes.
- Set the size limit and the allowed types on the bucket too.
- `Put` runs for at most `BodyTimeout` (5 minutes by default). Limit how many run at a time.
- After an error with no answer (`Error.Status` is 0), the file may be there all the same. Delete it.
- Keys are `A-Z a-z 0-9 . _ -` and single slashes. Keep the name a person gave the file in a table.

`server/storage/supabase_test.go` runs all of it against real Auth and Storage servers (build tag `supabase`).

### Files in S3 storage

`storage.NewS3` opens a bucket of a storage with the S3 API, such as Cloudflare R2 or AWS S3, and gives the same
`Bucket` as `storage.New`: the same calls, the same errors, the same rules for keys. A product that moves from
Supabase changes its settings and copies its files; its calls stay.

```go
files, err := storage.NewS3(storage.S3Config{
	Endpoint: "https://<account id>.r2.cloudflarestorage.com", // or https://s3.<region>.amazonaws.com
	Region:   "auto",                                          // R2's, and the default; the bucket's region on AWS
	Bucket:   "example-files",
	AccessKeyID: accessKeyID, SecretAccessKey: secretAccessKey, // the second is a secret
}) // stops the server on a wrong setting; it sends nothing
```

- **The key** opens this one bucket only, with the right to read, write, list and delete its files. On R2 that is an
  API token with "Object Read & Write", applied to one bucket. On AWS, an IAM user with `s3:GetObject`,
  `s3:PutObject` and `s3:DeleteObject` on the files and `s3:ListBucket` on the bucket.
- **The bucket** stays private: no public access. `files.Check(ctx)` finds a wrong key, bucket, region or address.
  It does not try whether the key may write, so after setting up, put a file, read it and delete it.
- `Put` without `Overwrite` sends `If-None-Match: *`. The storage has to know that header, as R2 and AWS S3 do;
  one that ignores it would replace the file.
- Two uploads to one new key at the same moment can end in an `Error` with status 409 for one of them. Try it again.

**Uploads from the browser.** The file goes straight into the storage and never through the server:

```go
// After the product's own checks: may this person upload, is this size and type allowed?
up, err := files.SignUpload(orgID+"/"+fileID, storage.UploadOptions{
	Size: size, Expires: 10 * time.Minute, PutOptions: storage.PutOptions{ContentType: "video/mp4"},
})
// Answer up.URL and up.Header to the page.
```

```ts
const res = await fetch(up.url, { method: 'PUT', headers: up.header, body: file }); // 412: the key is taken
```

- The key, the size, the type and the end time are in the signature, and `CacheControl` when it is set: the storage
  refuses an upload that differs from them. Until the end the link works again, but without `Overwrite` only while
  the key is free.
- The storage does not refuse a header that was not signed. Without `CacheControl`, the sender may add a
  `Cache-Control` of its own, and always a `Content-Encoding`; both are stored with the file. Set `CacheControl`
  where it matters.
- The storage does not look into the file. Before the product relies on it, let the page say that it is done, ask
  `files.Info` whether the file is there and what its size is, and check its first bytes on the server.
- `Info` gives the type the file was uploaded with. It does not prove what is in the file.
- One PUT holds at most 5 GB. Uploads in parts are not in the kit.
- With `New` (Supabase), `SignUpload` answers `storage.ErrNoUpload`.
- The bucket needs a CORS rule, or the browser refuses to send. Name the app's own address, never `*`:

```json
[{ "AllowedOrigins": ["https://app.example.com"], "AllowedMethods": ["GET", "PUT"],
   "AllowedHeaders": ["content-type", "cache-control", "if-none-match"], "MaxAgeSeconds": 3600 }]
```

What is different from Supabase:

- Signed links are on the storage's own address, also when the bucket has a domain of its own. A Content Security
  Policy has to allow it (`connect-src`, `media-src`, `img-src`).
- `List` tells upper from lower case in the folder's name; Supabase does not.
- A file without `CacheControl` is served without a `Cache-Control`.
- The kit does not copy files from one storage to another, and does not make buckets.

What is said above of signed links, content types, `BodyTimeout` and errors with no answer holds here too.
`server/storage/s3_real_test.go` runs all of it against a real storage (build tag `s3`).

### Upload links for agents

An agent can't type a recording or a PDF into a tool call. With `server/uploadlink` the product's tool answers a
temporary link, and the agent sends each file to it with an ordinary HTTP PUT. Who may ask for a link, which files
are accepted, checking what is in them and storing them stay the product's.

```go
import "github.com/more-than-code/product-kit/server/uploadlink"

box, err := seal.Parse(os.Getenv("UPLOAD_LINK_KEY")) // "k1:" + openssl rand -base64 32; a key of its own
uploads, err := uploadlink.New(uploadlink.Config{    // stops the server on a wrong setting
	Box: box, Purpose: "recording", URL: "https://mcp.example.com/uploads", MaxBytes: 1 << 20,
	Limiter: limiter, Client: clientIP, // as the product's other routes
	Allowed: func(ctx context.Context, c uploadlink.Claims) (bool, error) { // for every file, before it is read
		return stillConnected(ctx, c.Subject)
	},
	Take: func(ctx context.Context, f *uploadlink.File) (any, error) {
		mp3, err := f.Bytes() // or read f as a stream; f.SHA256() after its end
		if err != nil {
			return nil, err
		}
		if !isMP3(mp3) { // from the bytes: the kit passes on no type that the sender claims
			return nil, &uploadlink.Refusal{Status: 400, Code: "invalid_audio"}
		}
		return store(ctx, f.Link.Subject, f.Name, mp3) // the sender's answer, as JSON
	},
})
mux.Handle("PUT /uploads/{name}", uploads) // on the agents' host, with no session or CORS around it

// In the tool, once the product has checked that this person may ask:
link, err := uploads.Make(uploadlink.Request{Subject: subject, Life: time.Hour}) // 15 minutes when Life is zero
```

`Link` is the tool's answer as it stands. The agent adds a slash and the file's name to `upload_url` and sends the
`headers` with every file; `example` is a ready `curl` command:

```json
{"upload_url": "https://mcp.example.com/uploads", "method": "PUT", "headers": {"Authorization": "Bearer v1.k1.…"},
 "expires_at": "2026-12-27T10:00:00Z", "max_bytes": 1048576, "example": "curl …"}
```

- **The subject** is the product's own note (at most 4,096 bytes, JSON for instance): who asked, over which connection, and where the
  files go. The sender can't read or change it.
- **`Allowed` is where a link ends early.** Answer false when the person is blocked, lost the role or disconnected
  the agent. To end every link at once, change the key.
- **One file for each link:** store `f.Link.ID` with the file, under a unique index, and refuse the second with a
  `Refusal`. Do it in the step that stores the file: two uploads can arrive together.
- **Names** are letters, digits, dot, dash and underscore. Look the record up by the name and make no path of it.
- **Storing as it arrives:** do not keep the file until the read ended in `io.EOF`. A sender that stops early or is too
  slow gives another error, and the sender is told that whatever `Take` answers.
- **Limits**, all in `Config`: 2 minutes for one file, 8 files at once in this process, 120 files a minute for each
  link, 20 bad links a minute for each address. Bad links never hold up a good one from the same address. When the
  limiter's store is a database, set `Salt`.
- **Memory:** `Bytes` holds the whole file, so `MaxBytes` times `AtOnce` is what the process may need.
- **Answers:** 404 `not_found` for every bad link (forged, expired, another purpose, no longer allowed), 400 `invalid_name`,
  `empty_file` or `incomplete_file`, 408 `too_slow`, 411 `length_required`, 413 `too_large`, 429 `rate_limited`, 503 `busy`, 500 `internal`,
  and the product's own refusals.
- **The secret and logs:** a `Link` prints and logs without its secret, but its JSON has it. Do not log a tool's
  answer, and do not put the secret in an address.
- **Hosts:** the body passes through the product's server, so the host's own size limit counts too (Vercel refuses
  more than 4.5 MB). The server must be able to cut off a slow sender: Go's own can, also behind middleware whose
  writer has `Unwrap`. Elsewhere, `httptest.ResponseRecorder` included, every file is refused with 500 and a log line.
- **Tests:** `uploadlinktest.Send(t, handler, link, name, body)` sends a file through the product's whole handler as an
  agent does. Test that a link stops when the person loses access.

### Text to speech

`server/speech` reads a text aloud through a service the product has a key for. Which voice to pick, keeping
the audio, jobs, screens and prices stay the product's.

```go
import (
	"github.com/more-than-code/product-kit/server/speech"
	"github.com/more-than-code/product-kit/server/speech/azure"
	"github.com/more-than-code/product-kit/server/speech/google"
	"github.com/more-than-code/product-kit/server/speech/openai"
)

// Each is a speech.Speaker. New stops the server on a wrong setting; it sends nothing.
oai, err := openai.New(openai.Config{Key: openAIKey})  // gpt-audio-1.5, or Config.Model
goo, err := google.New(google.Config{Key: googleKey})  // Chirp 3 HD
az, err := azure.New(azure.Config{Key: azureKey, Region: "eastus"}) // the neural voices

res, err := goo.Speak(ctx, speech.Request{Text: line, Language: "ja", Voice: "ja-JP-Chirp3-HD-Aoede"})
if res.Counts != (price.Counts{}) { // before looking at err: a failed call can cost money too
	meter.Record(ctx, usage.Row{Account: account, Surface: usage.SurfaceTTS, Model: res.Model, Counts: res.Counts})
}
switch {
case errors.Is(err, speech.ErrText):    // blank, or over openai.MaxText or azure.MaxText characters or google.MaxText bytes; nothing was sent
case errors.Is(err, speech.ErrVoice):   // no such voice, or not for this language; nothing was sent
case errors.Is(err, speech.ErrMisread): // OpenAI would not read it as written, twice
case errors.Is(err, speech.ErrKey):     // the key is wrong or may not use the service: tell the owner
case errors.Is(err, speech.ErrRefused): // any other refusal; errors.As(err, *speech.Refusal) has the status
}
// res.MP3, res.Length
```

The product's own price rows, checked on 2026-12-26 (the kit has none, so check them again):

```go
{Model: openai.Model, Unit: price.UnitTokens, Tokens: price.TokenRates{Input: 2.5, Output: 64}},
{Model: google.Model, Unit: price.UnitChars, PerThousandChars: 0.03}, // the first million characters a month are free
{Model: azure.Model, Unit: price.UnitChars, PerThousandChars: 0.015},
```

Azure's price is the region's: this one is East US, from Azure's own price list (`prices.azure.com`, "S1 Neural Text
To Speech Characters"). `Counts.Chars` has each Chinese character twice already, in Japanese and Korean too, as Azure
bills it.

- **Long texts.** OpenAI and Azure take 2,000 characters here and Google 5,000 bytes, about 1,600 characters of Japanese or
  Chinese. Split a longer text at its sentences.
- **Voices.** `Voices` lists them, and `Voice.Speaks(language)` picks those for a language, whatever the region
  (`zh` finds Mandarin and Cantonese; `zh-CN` and `zh-HK` one each).
  OpenAI's list is in the code, since its voices speak any language; `Speak` takes other names too. Google's is
  Google's own list, one request each time, so keep it for a while. Only its Chirp 3 HD voices are in it: the
  others have other prices, and `Speak` refuses them. Azure's is the region's own list, in the same way, without the
  HD voices and those OpenAI made (`en-US-AlloyTurboMultilingualNeural`).
- **Azure's languages.** A voice such as `en-US-JennyNeural` reads one language, and text in another can be charged
  for with no audio (`speech.ErrAudio`): pass `Language` to have it refused first. `Speak` takes any language for a
  voice with `Multilingual` in its name, so check those with `Voices` and `Speaks`.
- **What OpenAI is checked for.** Its transcript must have the text's letters and digits. The transcript is the
  model's own, so it cannot prove what was heard: have a person listen to audio that is kept for good.
- **Language.** Google speaks the voice's language. OpenAI is not told one, so a word that Japanese and Chinese
  write alike can be read as either.
- **Length** is counted from the MP3's frames. The silence an encoder adds at the ends counts, up to about a tenth
  of a second.
- **No retries** beyond OpenAI's second try: a busy service (429, 5xx) is `ErrRefused`, and trying later is the
  product's. A request takes at most 5 minutes unless `Config.HTTP` says otherwise; use the context for less.
- **Errors** hold no key and no text, so they can be logged. Restrict a Google key to the Text-to-Speech API.
- **Tests.** `speechtest.New(t).URL` is a `BaseURL` for all three connections, with the key `speechtest.Key`. `Misread`
  and `Fail` make it go wrong, and `Heard` is what was sent. A `speechtest.Fake` is also an `http.Handler` for a
  suite that runs the server on its own. Refuse the setting that changes `BaseURL` in production.

### Page layout: actions go above the list

The rule for every product: **an action that starts something, or acts on a whole
list, sits above that list, never under it.** Under a long list nobody finds it.

- **A page's actions** (create, add, invite, propose, import) go in the page header: `PageHeader`'s
  `actions`, or `RecordHeader`'s toolbar on a record page.
- **A section's actions** go in that section's header, beside its title: `Card.Action` in a card's
  `Card.Header`, or `PageHeader` with `level={2}` where there is no card. A page with several lists
  has one header per list.
- **The form an action needs** opens from that button in a `FormDialog`, or in place between the
  header and the list. It is never a card or a row of fields after the list.
- **A bulk action** ("Sign out other devices", "Mark all read") follows the same rule.
- **Connections** ("Connect Gmail") are rows at the top of their page (`ConnectionRow`), and **recent
  activity** is short and last (`ActivityList`).

These stay where they are: actions on one row, in the row; "Load more" and the pager, under the list;
Save at the end of the form it saves, and a dialog's footer buttons; a chat, comment or note composer
under its thread; and the delete section of a settings page, which stays last.

```svelte
<PageHeader title="Members">
	{#snippet actions()}
		<FormDialog label="Invite someone" title="Invite someone" variant="default" holdOutside>
			{#snippet children(settle, cancel)}
				<form onsubmit={async (e) => { e.preventDefault(); settle((await invite()) ? 'success' : 'failure'); }}>
					<Label for="login">GitHub login</Label>
					<Input id="login" bind:value={login} required />
					{@render cancel()}
					<Button type="submit">Invite</Button>
				</form>
			{/snippet}
		</FormDialog>
	{/snippet}
</PageHeader>
<MembersTable {members} />
```

The guard's `action-below-list` rule holds the part a test can see: a form with a field, a
`FormDialog`, a component named `…Form`, or a dialog with its own button and a form, placed after a
table, a `DataTable` or an `{#each}` list in the same section, or after the page's own list. From
`web/v0.35.0` it also sees **plain buttons** and connections there, and any action after an
`ActivityList`. It judges a button by its text or translation key: one that finishes ("Save", "Approve",
"Try again") or brings more ("Load more", "Show all") passes, as do an icon with no text, a link that
stays in the app and a dialog's footer. "Send invite", "Start deployment", "Reset" and "Copy" begin something,
and "Approve all" is a bulk action, so those are reported. A button whose words come from a variable is reported, because
the check cannot read them. It reads one file at a time, so an action inside a component of your own
is still for review.

A comment, note or chat box under its thread passes: a form whose one field is a
textarea, under a `<ul>` or `<ol>`; a label and a file to attach are fine. A composer the check cannot
tell apart (with a second field, under a table, or in a component named `…Form`), and a "go to page"
field under a table, are expected `allow` entries: `action-below-list:<file>`, with the reason. The
other way round, a form with one textarea that is not a composer passes too: check it in review.

### Page width: the kit sets it

The rule for every product: **pages of one product are the same width, and the kit
sets it.** A page never writes its own greatest width.

| Width | Greatest width | For |
|---|---|---|
| `page` | 768 px | Every page of an app with a sidebar: lists, settings, a record, the chat |
| `wide` | 1152 px | A console, and an app's page with side panels or a document |
| `full` | none | A console whose tables need the room |
| `narrow` | 448 px | A page outside the app's frame with one short task: sign-in, consent |

- **An app with a sidebar** puts each page's content in `PageBody`. It takes the whole room up to the
  width, also when the page is nearly empty, with 16 px at the sides, 24 px above and 40 px below.
- **A console** sets `AppShell`'s `width` once, `wide` or `full`, and its pages need nothing. A
  `narrow` page there goes in a `PageBody` too, and so does a centred block on a page, such as a message
  in the middle (`<PageBody width="narrow" class="text-center">`). Inside `AppShell` a `PageBody` adds
  no space of its own, only what its `class` sets.
- **What is inside a page** may be narrower: keep a password field or a chat message short with a
  width of its own, inside the `PageBody`.
- **A bar that lines up with the page**, such as Save at the bottom of the screen, is a second
  `PageBody` with its own space: `class="flex items-center gap-3 py-3"`.

```svelte
<script lang="ts">
	import { PageBody } from '@more-than-code/product-kit-web/page-body';
</script>

<CanvasHeader title="Practice" />
<div class="min-h-0 flex-1 overflow-y-auto">
	<PageBody>…</PageBody>
</div>
```

The guard's `page-width` rule reports, in every `.svelte` file, a centred column with a greatest width
of its own from 448 px up (`mx-auto max-w-lg`), and `AppShell` with `width="5xl"`. It leaves alone
what is inside a `PageBody`, dialogs and other overlays, and text and pictures. It cannot see a page
that sets no width at all, a width set in CSS, `container`, a fixed width (`w-[640px]`), a width from a
variable or a formula (`max-w-(--w)`, `max-w-[min(100%,48rem)]`), or a column centred another way: those
are for review.
A page with a layout of its own, such as a public landing page, is an `allow` entry,
`page-width:<file>`, with the reason.

### Breadcrumbs: every page shows where it is

The rule for every product: **a page below a main page shows its place above its title**, as a line of links:
Projects › Shop › Members. It is the page's fixed place, the same however the person got there, so the page can be
found again. It is not a list of the pages they came through; the browser's Back does that.

| The page | Its line |
|---|---|
| Below a main page | Every page above it, each a link, then the page itself, no link |
| Opened from the account menu, or another menu | Starts with that menu's name as plain text: Account menu › Profile |
| In an organization or a project that the header's switch shows | Without the switch's part: the header already says it |
| A main page of the navigation, sign-in, a page that stands alone (["Approve pages"](#approve-pages-one-decision-and-who-it-is-for)) | None |

- **`Breadcrumbs`** (`/breadcrumb`) goes in `before` of `PageHeader` or `RecordHeader`, or right above the title of a
  page with a header of its own.
- **On a phone** (below 640 px) it is one link, 44 px high, to the page above: ‹ Shop. A back button of the product's
  own beside it is one too many. When nothing above the page is a link, it is the text, "Account menu".
- **A view with a title of its own has an address of its own**, `/projects/shop/history` and not `?view=history`, so
  that it has a place to show.
- **Use the words of the navigation** and of the titles of the pages above; a record shows its name, not its id.

```svelte
<PageHeader title="Members">
	{#snippet before()}
		<Breadcrumbs items={[{ label: 'Projects', href: '/projects' }, { label: project.name, href: `/projects/${project.id}` }, { label: 'Members' }]} />
	{/snippet}
</PageHeader>
```

The guard's `page-trail` rule (`web/v0.85.0`) reports every route page that shows no `Breadcrumbs`, in itself, in a component it
shows or in a layout around it. `/`, the addresses in the guard's `topPages`, the pages that `bareRoutes` knows and
a page that draws nothing are left alone. `topPages` holds the main navigation's pages, and those outside the app that
are not bare, such as sign-in and the terms. The rule follows `.svelte` files imported by a relative path or `$lib`, not an
index file. **It cannot tell whether the place shown is the right one, whether a page shows it in every state, or
whether a view hides behind `?view=`: those are for review.** Another page that needs none is an `allow` entry,
`page-trail:<file>`, with the reason.

### Long pages: a list of the sections

The rule for every product: **a page with five or more sections lists them.** The
`/section-nav` entry (`web/v0.46.0`) does it: where the page's column is 880 px or wider, a sidebar at the
left that stays in view; below that, and so on every `page`-wide page, one "Jump to" menu that sticks to
the top. A shorter page gets neither: there the action above the list is enough. The sidebar holds
links only, so a section keeps its action in its own header ("Page layout" above).

- **An app whose pages are `page` wide** gives such a page `<PageBody width="wide">`, or a computer shows the menu too.
- **A page with tabs** has a list in each long tab, of that tab's sections, never one around the tabs. A tab is long when it has
  three or more titled sections and does not fit on one computer screen: put `<SectionNav inTab>` around them (`web/v0.98.0`).
  Three and not five, because the tabs take room above the sections. A shorter tab gets none. On a phone it is
  the "Jump to" menu, one line above the tab's sections, that stays at the top while the tabs scroll away or stand at the foot.
- **A Settings page** stays short enough not to need one ("Settings pages" below).

| Export | What it is |
|---|---|
| `SectionNav` | Goes around the sections, under the page's title and breadcrumbs. `sections`: `{ id, label }` items in the page's order, only those the signed-in person can see, or groups of them (`{ heading, items }`), whose entries the sidebar indents under their heading; an item with `href` in place of `id` is another page of the product. `class` is for the content's own layout. `label` renames "On this page". `stickyTop` is the height of a header of your own that sticks to the top (`3rem`); leave it out in `AppShell`. `inTab` is for the sections of one long tab |
| `SECTION_NAV_MIN`, `SECTION_NAV_MIN_IN_TAB` | 5, and 3 with `inTab`. With fewer items, links to other pages counted, only the content is drawn, at full width |

```svelte
<script lang="ts">
	import { SectionNav } from '@more-than-code/product-kit-web/section-nav';

	const sections = $derived([
		{ id: 'usage', label: 'Usage' },
		{ id: 'skills', label: 'Skills' },
		{ id: 'repositories', label: 'Repositories' },
		{ id: 'environments', label: 'Environments' },
		...(isAdmin ? [{ id: 'people', label: 'People' }] : []),
	]);
</script>

<PageHeader title={project.name} />
<SectionNav {sections} class="flex flex-col gap-6">
	<Card.Root id="usage">…</Card.Root>
	…
</SectionNav>
```

- **Each `id` is on its section's element**, and is its link: `/projects/abc#repositories`. Keep it the
  same when the label changes. The address follows the section in view without adding steps to Back, and
  a link or a reload lands on its section, also when the sections are drawn after data loads.
- **In a tab, the address names the tab too** (`?tab=access#members`), or a section's link opens the wrong one. Every section's
  `id` is its own across all the tabs.
- **Write no scroll code.** The component finds the sections, scrolls the page or the element the page
  scrolls in, and leaves room for what sticks to the top, so a section needs no `scroll-mt-*`.
- The menu runs to the edges over 16 px of space at the sides, which `AppShell` and `PageBody` have.
- Its content sits in a size container. Some browsers place an element with `position: fixed` in there by
  the container, not the screen: put it outside, or in a dialog, as the kit's are.
- It needs a SvelteKit product (`$app/navigation`, `$app/state`), as `/url-filters` does.

The guard's `long-page` rule (`web/v0.85.0`) reports a route page with five or more section titles and no `SectionNav`: an `<h2>`, a
card's title and a `PageHeader` with `level={2}`, in the page and in the components it shows. Of `{#if}` and `{:else}`
the longer one counts; an `{#if}` alone counts, because somebody sees it. It leaves out hidden titles, dialogs, pages
with tabs (it cannot tell which tab is long: that is for review), and the Settings pages that `settings-page` checks. **It cannot count sections that an `{#each}` draws or that are
titled another way**: those are for review. The tiles of a dashboard, side by side, are one section to a person and
several to the check: that page is an `allow` entry, `long-page:<file>`, with the reason.

### The contact email in the footer

Every product shows its own contact email at the foot of its landing site and of its app, so a
person who is stuck can write without looking for the address. In an app that line is `AppFooter`, in the
one place that every page of that app has:

| The app's frame | Where `AppFooter` goes |
|---|---|
| `AppShell` (a console) | Its `footer` snippet |
| `/sidebar` | The last line of `Sidebar.Footer`, under what is there today. On a phone it is at the foot of the menu. The pages get none of their own: a chat page has no foot |
| A page with neither, such as sign-in | Under the card |

```svelte
<AppShell {brand} {account} nav={pages} pathname={page.url.pathname}>
	{#snippet footer()}
		<AppFooter email={SUPPORT_EMAIL} links={[{ href: `${SITE_URL}/privacy`, label: 'Privacy' }, { href: `${SITE_URL}/terms`, label: 'Terms' }]} />
	{/snippet}
	{@render children()}
</AppShell>

<Sidebar.Footer>
	…
	<AppFooter email={SUPPORT_EMAIL} class="text-xs" />
</Sidebar.Footer>
```

- The address is the product's: one constant in its code, the same as on its site, and one that receives mail.
- An approve page has no footer ("Approve pages" below); `AppShell`'s `bare` leaves it out.
- A landing site writes its own footer, without this component. Where Cloudflare serves the site, its Email Address
  Obfuscation setting replaces each address in the HTML with `[email protected]` and adds a script that puts it
  back, so a reader without scripts, a search engine or an AI agent never sees it. Turn it off for the zone.

### The Users page: who has an account

Every product with accounts has a page called **Users** that lists them, and only the product's owner sees it. Never "People"; the people of an organization stay "Members". `server/owner` is the check
that protects it. `UserList` is what the page shows:

```svelte
<script lang="ts">
	import { ErrorState } from '@more-than-code/product-kit-web/state';
	import { PageHeader } from '@more-than-code/product-kit-web/page-header';
	import { UserList, type ListedUser } from '@more-than-code/product-kit-web/users';
	import type { Column } from '@more-than-code/product-kit-web/data-table';

	type Account = ListedUser & { plan: string }; // the product's own values beside the fixed ones
	const columns: Column<Account>[] = [{ key: 'plan', label: 'Plan', value: (u) => u.plan, sortable: true }];
</script>

<PageHeader title="Users" subtitle="Everyone with an account. Only you, the product's owner, see this page." />
{#if data.list}
	<UserList users={data.list.users} total={data.list.total} {columns} />
{:else}
	<ErrorState message="The users could not be loaded." onretry={reload} />
{/if}
```

- **Where the entry goes.** In a product with tabs across the top, the last tab, at `/users`. In one whose own
  things are in Settings, a row there that opens `/settings/users`. It is not on the page at all for anyone but
  the owner (`owner: true` in the answer about the signed-in person), and the address answers them the product's
  404 page.
- **What a row holds.** `name` with `email` under it; a product that knows people by a login puts it in `name` and
  sets `userLabel` and `searchLabel`. `joinedAt`. `lastUsedAt`, where `null` reads "Signed out"; leave it out in
  every row and the column is not there. The badges are `owner`, `you`, `verified: false`, `blocked` and
  `deletionAt`: pass the ones the product has.
- **Never what someone wrote or did**, in a column or a note.
- **Search and sorting run in the browser** over the rows it got, so no name or email lands in an address or a
  log. When `total` is above the rows (the route sends the newest 1,000), the page says so. A product's column is
  searched only with `searchable: true`.
- **Actions** are for a product that has them on its server (`standing`'s block and delete). `actions(user)`
  gives the row's menu, and an empty list shows none: give none for the owner's own row. The dialog that asks
  "Block Sam?" is the product's.
- **`note`** is one short line under a person, such as why they are blocked.
- The words are the kit's own text (see "Translation"), so a product adds them to its `kit` file for a language
  the kit does not have.

### What changed between two texts

`TextDiff` shows an old and a new text as one column of lines: removed, added and unchanged. Use it wherever a
person has to see a change before they approve it, or look back at one.

```svelte
<script lang="ts">
	import { TextDiff } from '@more-than-code/product-kit-web/text-diff';
</script>

<TextDiff label="SKILL.md" before={current.text} after={proposed.text} />
<!-- Prose: mark the changed words inside a line too, in the page's own font. -->
<TextDiff label="Summary" before={report.old} after={report.new} words class="font-sans text-sm leading-6" />
```

- **`label`** names what is compared, for a screen reader. A heading above it is the page's own.
- **Added and removed** have a plus or minus sign, and the word for a screen reader; the colour comes on top. It
  needs `--color-success` in your `app.css`, as the `Badge` tones do.
- **Unchanged lines** further than `context` (3) from a change fold into a row that opens and closes them.
- **Text only.** Neither text is ever read as HTML or Markdown, and there are no inline styles, so it works under
  a strict Content-Security-Policy.
- **A new file** is `before=""`, and a deleted one is `after=""`. Two equal texts say "No changes."
- **Hidden characters** show as their codes, such as `U+200B`: zero-width and text-direction characters, tag
  characters and controls, which could hide words from the person who approves, or reorder a line. The few that
  emoji are made of stay as they are. It needs `--color-warning` in your `app.css`.
- **Line endings.** Windows and Unix line endings count as the same line. A note above says when only they
  changed, or when one text uses an ending the other does not. Two texts that each mix both, with other changes
  too, get no note.
- **Size.** It is made for texts up to 256 KB each. Past 2,000 changed lines it stops looking for lines in common
  and shows the rest as removed, then added; `words` stops marking when the changed parts are too long. It draws
  2,000 rows at a time, with "Show more lines" after them.
- **A long diff in a dialog**: `class="max-h-96 overflow-y-auto"`. While the box scrolls, it is a Tab stop, so the
  arrow keys can scroll it.

### A record's versions

`VersionList` and `VersionCompare` show what `server/versions` keeps ("Kept versions of a record" above): the
route's answer goes in as it is.

```svelte
<script lang="ts">
	import { VersionCompare, VersionList } from '@more-than-code/product-kit-web/version-history';
	// `history` is the answer of GET /packs/{id}/versions, loaded in +page.ts
	let to = $state<number>();
	let from = $state<number>();
</script>

<VersionList
	versions={history.versions}
	more={history.next !== undefined}
	onmore={loadOlder}
	oncompare={(version) => ((to = version.number), (from = undefined))}
	onrestore={mayEdit ? restore : undefined}
>
	{#snippet badges(version)}{#if version.number === pack.approved}<Badge tone="success">Approved</Badge>{/if}{/snippet}
</VersionList>

<VersionCompare label={pack.title} versions={history.versions} more={history.next !== undefined} bind:from bind:to text={packText} />
```

- **`onrestore(version)`** sends the version's number and the newest number the page shows
  (`history.versions[0].number`), then loads the versions again. A refusal is thrown, as the API's answer or an
  error with its fields, and the dialog stays open and says why. Without `onrestore` there is no Restore.
- **`text(number)`** reads one version and answers it as text that a person can read line by line: Markdown as it
  is, JSON with one field on each line (`JSON.stringify(document, null, 2)`) or, better, the record as its page
  words it. Each version is read once, since it never changes; put `{#key pack.id}` around it where the page
  can move to another record.
- **`from` and `to`** may be left out: the newest version against the one before it. With only `to` set, `from`
  is the version before that.
- **An agent** shows as "Claude, for Sam" with an "agent" mark. `byText` gives the same words elsewhere. An agent
  picks its own name, so characters in a name that show nothing or turn the line around appear as their codes
  (`U+202E`), as they do in a note.
- Approving a version is the product's own button, with the version's `number` and `hash` (`Ref`).

### A chat with the product's agent

`/chat` (from `web/v0.76.0`) is the screen for the Go chat server packages (`server/agent`, `server/uistream`,
`server/turns`). It needs `ai` (`^7.0.14`), `marked` and `dompurify`, optional peers that only a product with
a chat installs. What it uses of `ai` adds about 50 kB (gzipped) to the page that has the chat.

```svelte
<!-- the root layout, so the chat goes on from page to page -->
<script lang="ts">
	import { ChatPanel, ChatSession } from "@more-than-code/product-kit-web/chat";
	import { csrfFetch } from "@more-than-code/product-kit-web/csrf";

	const session = new ChatSession({ url: "/api/chat", fetch: csrfFetch("X-Product-Console") });
	let open = $state(false);
</script>

<ChatPanel
	bind:open
	{session}
	title="Assistant"
	pages={[{ href: "/help/chats", label: "My chats" }, { href: "/help", label: "Send a report" }]}
	placeholder="Ask about Product"
	notice="An AI assistant. Your messages are sent to Anthropic to answer you."
	intro="Ask about your hosts and what you see here."
	starters={["Why is my host offline?"]}
	maxLength={2000}
	toolLabel={(tool) => ({ check_host: "Checking a host" })[tool]}
	links={["self", "https://docs.example.com"]}
/>
```

`Chat` takes the same props for a page or a panel of your own. It fills its container, which must have a
height, and goes by the container's width; on a page of its own, `PageBody` sets that width. `ChatPanel` stands beside the page from 1024 px, where the page
gives it room (a right padding on the root element, on `body` before `web/v0.93.1`) and both can be used; below that it is a drawer, and on a phone
the whole screen. For the on-screen keyboard, call `watchKeyboard()` once in the layout.

**Links in the panel** (from `web/v0.84.0`). A link to a page of the product, in a reply or in `pages` (links under the
intro, until the first message), changes the page and leaves the panel open beside it. Below 1024 px, where the panel
covers the page, the click closes the panel, so the person sees the page; the chat is there when they open it again. A
link to another site, or a click that opens a new tab, leaves the panel as it is. The product does nothing for this, and
takes out a handler of its own that did it.

**On a landing page.** A visitors' chat is a page of its own that holds only `Chat`, shown by the landing site in a
frame ([Visitors' chat](#visitors-chat)). The page has no title bar and no Close: the site's panel has them.

```svelte
<main class="h-dvh">
	<h1 class="sr-only">Ask about Example</h1>
	<Chat {session} closeTo="https://example.com" links={["https://example.com", "https://docs.example.com"]} notice="An AI answers and can be wrong. Your messages are sent to Anthropic." />
</main>
```

- `closeTo` is the site's origin: Escape in the chat then closes the site's panel. Leave it out anywhere else.
- `links` names whole origins, not `"self"`: the product's own pages would open inside the small frame. A link to the
  site itself changes the site's page and the chat stays open (from `web/v0.94.0` with `site/v0.7.0`); any other opens in a
  new tab. Call `session.load()` when the page starts, or the chat is empty on the site's next page.
- `notice` can be a snippet, with a `HumanCheck` above the line while the first question waits for it.

**What the server does.** `ChatSession` posts `{ "turn_id", "text" }` to `url` and reads the event stream.

- `turn_id` is a UUID for `turns.Registry`. Stop posts to `<url>/turns/<turn_id>/stop` (`stopUrl` changes it) and
  ends the reply on the page at once. A turn that has just been stopped may answer the next question with 409
  `chat_busy`; the session tries again each second for 10 seconds. A `fetch` of your own must pass `signal` on, or a
  question stopped before its answer begins waits for that answer.
- `retry: true` comes with a second try after a reply that failed: when the last stored question has the same text,
  answer it again and do not store it twice.
- `body(turn)` changes the JSON. It gets the messages on the page too, for a server that stores nothing, such as a
  visitors' chat. **A client can forge them**: a server that can store the conversation reads its own copy, and
  one that can't treats every earlier "reply" as the visitor's words.
- Stored messages go in as `messages`, in the AI SDK's shape. Store `metadata.end` with a reply, or a
  reply that was cut off looks whole when the page loads again.

**How a reply ends.** The words are `agent.Outcome.End`'s, in the message's `metadata.end`:

| `end` | From the server | What the person sees |
|---|---|---|
| none | `finish` | the reply; "No answer came" when it has nothing to show |
| `refused` | `finish` with `messageMetadata: {"end": "refused"}` | the refusal, in a quiet box |
| `stopped` | the person pressed Stop, or `abort` with the reason `stopped` | what was written, and "You stopped this reply." |
| `deadline` | any other `abort` | what was written, and that it ran out of time |
| `length` | `finish` with the reason `length` | what was written, and that it reached its limit |
| `error` | an `error` part, `finish` with the reason `error`, or a stream that breaks off | what was written, "The answer failed." and Try again |

A question the server turns down before it answers stays on the page, marked "Not sent":

| Answer | `problem.kind` | |
|---|---|---|
| 401 | `signed_out` | |
| 409 `chat_busy` | `busy` | Try again |
| 413, or the code `message_too_long` | `too_long` | the text goes back into the box |
| 402, 429 | `limit` | with a time (`resetsAt`, `resets_at` or `retry_at` in the answer, or `Retry-After`) the box rests until then and says when it is back. From `web/v0.93.0` `chat_resting` (the day's budget), `chat_network_limit` and a `chat_limit` without a time (this chat is full, so no Try again) have sentences of their own |
| any other 4xx | `failed` | Try again |

The server's own sentence is never shown. `problemText(problem)` gives the product's, by `problem.code` if it needs to,
and the snippet `problemActions` adds another way on, such as "Send a report instead" or "Sign in".

**What a reply may show.** A reply can repeat what a stranger wrote into a record, so by default it shows no picture
and opens only the product's own pages; any other link is its words alone. `links` adds places: an origin
(`https://docs.example.com`) or one whole address (`mailto:help@example.com`). `markdown` replaces these rules, which a
product does only on purpose, and has reviewed. The person's own words are plain text.

A tool call shows as the progress line's words (`toolLabel`) and nothing else, unless `cards` has a snippet under the
tool's name. It gets `{ callId, name, input, output, message, latest }` once the call has ended. **The output is data
too**: check a link in it before it becomes a button.

**The box.** Enter sends, Shift+Enter starts a line. `maxLength` counts as Go's `utf8.RuneCountInString` does; the count
shows from 80 %, and nothing is sent over it. `notice` is the line above the box and `hint` the one under it; refresh a
count of messages left in `onend`. A button that goes away when it is pressed (a starter, Send, Stop, Try again) hands
the focus to the box; on a phone it stays in the chat, without opening the keyboard. `before` and `after` are for the product's own buttons.

**One account, one session.** The session outlives a closed panel, with its draft. Make a new one for each account
(`{#key user?.id}` around the component that makes it), or the next person on the device finds the last one's chat.

What stays in the product: storing and listing conversations, attachments, voice, the tools, their words and cards.

#### A visitor's conversation after a reload, and the notice about keeping

For a page over [`server/visitorchat`](#a-chat-for-visitors-of-a-website) from `server/v0.77.0` (web: from
`web/v0.88.0`).

```ts
await session.load(); // before the first start
// Messages came back: the conversation is still open, so no new human check and no new start.
let started = session.messages.length > 0;

// Else, before the first question:
body: JSON.stringify({ turnstile: token, ...session.keepFields })
```

`load()` reads `GET <url>/conversation`: the earlier messages, and whether the server keeps conversations. When it does, `Chat`
shows above the box for how many days, and the small button **Don't keep** ("Don't keep this chat" to a screen reader). The
line does not ask people to leave out private details: say that in `placeholder`, such as "Ask a question, no private
details" (from `web/v0.96.0`; before, the line said it). Nothing else to build: each
question says that the notice is shown, and in which language. A `body` of your own spreads `session.keepFields` too. A
page that draws its own box shows the notice itself, or does not call `load()`: calling it says that the visitor can read it.

| `session.keep` | What the visitor reads |
|---|---|
| `off` | nothing: no conversation is kept |
| `on` | that it is kept for `session.keepDays` days, with the button (`session.forget()`) |
| `chosen` | that they chose no; the server has not confirmed it yet |
| `no` | "This chat will not be kept": the server confirmed it |
| `late` | that an earlier conversation had already ended and may be kept, and then `keepLate`, the product's words on how to have it deleted |
| `failed` | that the choice did not go through, with the button |

The choice holds for the tab, over reloads and new conversations. When a question is answered with 401 `no_session` the conversation has
ended: start a new one for the next question, and leave the messages on the page.

#### A change the agent prepared

An agent that can change something never does it by itself: its tool stores the change and the person decides it on
a card. `ChatAction` (from `web/v0.79.0`) is that card, the same in every product. `ChatActions` holds the cards of
one chat; make it where the `ChatSession` is made, so that it lives as long.

```svelte
<script lang="ts">
	import { ChatAction, ChatActions, ChatPanel, ChatSession, type ChatCard } from "@more-than-code/product-kit-web/chat";

	const session = new ChatSession({ url: "/api/chat", fetch: send, messages });
	const actions = new ChatActions({
		session,
		record: (output) => toRecord(output), // the stored change, in the reader's language
		confirm: (action) => api.post(`/actions/${action.id}/confirm`), // answers { state, result, resultText }
		cancel: (action) => api.post(`/actions/${action.id}/cancel`),
		passkey: () => stepUp(), // true once the server has accepted the passkey
		again: (action) => t("prepare_again", { title: action.title }),
	});
</script>

{#snippet change(card: ChatCard)}<ChatAction {actions} {card} />{/snippet}
<ChatPanel {session} cards={{ prepare_deploy: change }} title="Assistant" />
```

The card answers in one order: the act (`title`), the level and its reason, what it touches (`impact`, from the
product's own table, as on "Approve pages"), where, every changed field with its old and new value, a passkey line when
one is needed, Confirm and Cancel, and last the product's own sentence (`detail`).

**What the server keeps to.** The card only shows; the safety is the server's.

- The record is what the server stored, never the agent's words. Everything in it is shown as text, with hidden
  characters as their codes.
- **`changes` names every field that changes.** The card cuts and folds none, and cannot know that one is missing.
- `record` gives the change **as it stands now**. A server that answers a stored conversation puts the present state
  into the tool's output; with the state of the day it was prepared, a change that ran would read "This card has
  ended. Nothing changed."
- Confirm is a request of the person's own session, checked in full again, and runs an action at most once however often
  it is asked. A second request answers with the state.
- Preparing a change withdraws an older one that waits: the page shows it as replaced as soon as a newer card is there.

| `state` | The card |
|---|---|
| `waiting` | all of the above, and "Nothing has changed yet. This card ends in 4:12." with `expiresAt` |
| `running` | where, the changes, and one moving line: `progress`, with the time since `startedAt` |
| `done`, `failed` | where, `result` (a fixed word of the product's) and `resultText` (free text) |
| `cancelled`, `expired`, `replaced` | the act struck out, and that nothing changed |
| `approved`, `declined`, `withdrawn` | how a request with a page of its own ended (below) |
| any other | that the card has ended, and no button |

**Confirm is hard to press by accident.** It is off for 1.5 seconds each time the buttons appear, once the card is on the screen.
It never has the focus by itself, and Enter in the box never presses it. A level the kit does not know is High.

**What `confirm` and `cancel` answer.** `{ state, result, resultText }`, or any other part of the record that changed.
Answer a refusal too, such as a change that no longer fits: `{ state: "failed", result, resultText }` or
`{ state: "expired" }`. `{ passkey: true }` means that nothing ran and a passkey is needed: the card says so, `passkey` runs,
and Confirm is asked once more. A promise that rejects means that no answer came: the card then says that the change may
already have gone through, and lets the person press again. A lost `cancel` asks for Cancel again. For a change that takes long, answer `running` and call
`actions.set({ id, state, … })` with later news. A card never goes back to an earlier state and keeps its end; of the stored
record and the last answer, it shows the one that is further along. The follow-up starts from an answer or from `set`, not
from a conversation that is read again.

**The clock is the reader's.** `expiresAt` is compared with the time on their device, so one that runs ahead ends every card
early, at worst at once. Give several minutes, or work the end out from the server's clock when the page loads.

**A bigger job, answered on its own page** (from `web/v0.100.0`). Some changes need an approval page of their own, such as
restoring a database. Put that page's path in the record's `review`: the card then has one button, **Review**, a link
that opens the page in a new tab, in place of Confirm and Cancel. The page asks for the passkey, so the card shows no line for it.

```ts
const actions = new ChatActions({
	…,
	record: (output) => toRecord(output), // { id, state: "waiting", review: "/restore/h-7", … }
	read: (action) => api.get(`/actions/${action.id}`), // answers { state, result, resultText }
});
```

- **`review` is a path on the product's own site**, such as `/restore/h-7`. With any other address, a full one
  included, the card has no button at all and says that the request can't be opened from there.
- It ends as `approved`, `declined`, `withdrawn` (taken back) or `expired`. The card shows that word and the product's
  `result` and `resultText`. It never says by itself that nothing changed, because only the page knows.
- `read` tells the card how the request stands now. It asks when it appears, when the person comes back to the tab, and every
  10 seconds while the tab is in view. Without `read`, tell it with `actions.set({ id, state, … })`.
- After `approved` the agent's follow-up starts, as after `done`. After the other ends it does not.
- An answer without `review` keeps the page that is known, so a request never turns into a card with Confirm.
- A newer card does not replace such a request, because it may still be open. When the server takes it back, `read` answers `withdrawn`.

"Prepare it again" on a failed or ended card sends the sentence of `again` as the person's own message; without
`again` there is no button.

**The follow-up.** After `done` or `failed` the page asks for one more reply, so that the agent can say what happened
or prepare the next step. After Cancel it does not. It waits for a running reply to end, and does not start while the chat rests or under
the notice of a question that failed, whose Try again it would take away.

- The request is `{ turn_id, action_id }` in place of `text` (a `body` of your own gets `followUp`), with `retry: true` for a second try.
  **It holds no words**: the server checks that the action is the person's own, decided, of this conversation and not yet
  followed up, and writes the agent's note from its record.
- Answer 204 when there is nothing to add, such as at your own limit of follow-ups in a row. The page then shows nothing.
- Store the note as a `user` message with `metadata: { followUp: <action id> }`. The chat does not show it, and Try again works
  after a reload.
- `problem.followUp` tells `problemText` that no message of the person's was lost.

What stays in the product: storing, checking and running the change, the table for level and touches, the words in its
languages, the passkey prompt, and how many follow-ups may follow one another.

### Dictation: speak instead of typing

A microphone in the chat box and the report cards (from `web/v0.86.0`), off until the product turns it on. The person
presses it, speaks and presses again; the words show in the field as they are said, where the caret was. Send waits
until the take has ended, and nothing is sent by itself. The browser does the listening, so there is no service to pay
for and no server part.

**Before turning it on, say so on the privacy page.** The kit and the product never get the sound, but the browser may
send it to its maker (such as Apple or Google) to turn it into text.

```svelte
<ChatPanel … dictation />
<ReportCard … dictation={{ lang: "zh-CN" }} />
<ReportPanel … form={{ …, dictation: true }} />
```

- **Language.** `true` listens in the page's language (`<html lang>`); for a plain `en`, in the person's own English
  where the browser lists one (`en-GB`, `en-NZ`). `{ lang }` sets another, such as one the person picked in Settings.
- **Where it works.** A browser without speech recognition shows no microphone. Some offer it and have no service behind
  it: the line under the field then says so, as it does when the microphone is blocked or nothing was heard. The page
  has to be on HTTPS, and a `Permissions-Policy` header must not turn `microphone` off.
- **In a frame** the browser blocks the microphone unless the frame allows it. The landing page's chat frame does so with
  [`microphone`](#visitors-chat). There `Chat` shows the microphone only once the site's script has answered, and lets go of
  it when the panel closes, which a frame can't see by itself (from `web/v0.94.0`). Leave `dictation` out where the site
  does not set `microphone`: the button would only say that the microphone is blocked.
- A take ends by itself after a minute, when the page is hidden, and when the field goes away.
- On an iPhone or iPad a take ends on silence, and the next one can take a few seconds to start: the kit waits for the
  last one to end by itself, and plays a silent cue first, because iOS 27 otherwise hears nothing from the second take on.
  So after Stop the phone may go on listening for up to 10 seconds. What it hears then is dropped, and leaving the page or
  the field ends it at once.

For a text field of your own:

```svelte
<script lang="ts">
	import { Dictation, DictationButton, DictationStatus } from "@more-than-code/product-kit-web/dictation";

	let text = $state("");
	let field = $state<HTMLTextAreaElement | null>(null);
	const mic = new Dictation({ option: () => true, read: () => text, write: (next) => (text = next), element: () => field, max: 2000 });
</script>

<textarea bind:this={field} bind:value={text} readonly={mic.active}></textarea>
<DictationButton dictation={mic} label="Note" />
<DictationStatus dictation={mic} />
<Button disabled={mic.active} onclick={save}>Save</Button>
```

`max` cuts what was said, never what was typed. `label` names the field when a form has more than one microphone.

### Comments beside a record

`CommentPanel` and `CommentButton` show what `server/comments` keeps ("Comments on a record" above). Both read one
`createComments`, which holds the threads and calls the product's routes:

```svelte
<script lang="ts">
	import { CommentButton, CommentPanel, createComments } from '@more-than-code/product-kit-web/comments';
	import { onMount } from 'svelte';

	// Each call answers what the route answers, and rejects with its refusal.
	const comments = createComments({
		list: ({ closed, before }) => api.get(`/packs/${pack.id}/comments`, { closed, before }),
		start: (thread) => api.post(`/packs/${pack.id}/comments`, thread),
		answer: (id, text) => api.post(`/packs/${pack.id}/comments/${id}`, { text }),
		close: (id) => api.post(`/packs/${pack.id}/comments/${id}/close`),
		reopen: (id) => api.post(`/packs/${pack.id}/comments/${id}/reopen`),
		remove: (id, comment) => api.delete(`/packs/${pack.id}/comments/${id}/${comment}`),
	});
	onMount(() => void comments.load());
	let anchor = $state('');
	// The line an anchor names today, or null when it is gone.
	const line = (a: string) => { const scene = sceneOf(a); return scene && { label: scene.title, text: scene.opening }; };
</script>

<CommentButton line={scene.title} count={comments.openOn(a)} pressed={anchor === a} onclick={() => (anchor = a)} />

<CommentPanel {comments} {line} bind:anchor version={pack.version} oncompare={(from) => showChange(from)} />
```

- **`anchor`** is the line whose comments show, and which a new one is about. The panel shows all of them when it is
  empty. On a phone the panel goes under the record or in a sheet that the button opens.
- **`line(anchor)`** gives the line's name and its text. The text is quoted in a new comment; when an old quote
  differs from it, the thread says that the line has changed, and `oncompare` gets the version it was written on
  for a `VersionCompare`. For `null` the thread moves under "On lines that are no longer there" and is never hidden.
- **`audiences`** are the labels this person may write to, in the product's words, and the first is the default:
  put the narrowest first. A wider choice holds for one comment. With one or none there is no choice, and the one
  is sent. The server decides who sees what.
- **Call `load()` again** when the page learns that the record or its comments changed (`/live`). What somebody is
  writing stays: a thread that was closed meanwhile keeps its place and offers Reopen until the answer is sent or
  cancelled.
- **Another record needs a new `createComments` and a new panel.** Where the page can go from one record to another
  without closing, put all of the above in a component of its own inside `{#key pack.id}`. Otherwise the old threads
  and a half-written comment stay, while the routes already point to the new record.
- Everything is shown as text, never as HTML or Markdown, with hidden characters as their codes.

### Approve pages: one decision, and who it is for

The rule for every product (from `web/v0.52.0`), for every page whose job is one
decision: an approval, an agent's consent, a request to fill in, a change to save ("Save pages"). On a page whose header shows their own
organization, an operator can take a decision for the whole product for that organization's.

1. **The page stands alone.** The product's name, the decision and one link back into the app under the
   card. No navigation, organization or project menu, bell, account menu or footer. Signing in from the
   page comes back to it.
2. **Three lines stand above the buttons**, always in this order (`who`, a `Who`):

| Line | `Who` | What it says |
|---|---|---|
| Approving for | `scope`, `owner`, `notFor` or `note` | The owner of the decision. `product`: "Example, the public catalog", and `notFor`, the organization selected in the app (`null` when the person is in none), gives "Not for Northwind or any other organization." `organization` and `project`: its name, with that word under it; `note` replaces the word ("Project in Northwind"; `""` for none, as with several). `account`: "Your Example account" |
| Who it affects | `affects` | Who will see or get the result, in one sentence: "Everyone who uses Example can install this skill.", "Only you." |
| You approve as | `role`, `account` | The role that lets this person decide, never their role in the selected organization: "Example operator", "Owner of Northwind", "Yourself". Under it, "Signed in as" and `account` |

3. **The page shows at a glance how serious it is and what it touches** (from `web/v0.66.0`). Both
   cards require `impact`; see "The level and the touches" below.
4. **The decision is made on the page.** The note and what approving does stand above the buttons, so no
   confirm dialog follows. A list has no Approve button of its own: its row links to the page.

The API tells the page who the decision is for and which role allows it; the page never works it out from
what is selected in the app. On a consent card where the person picks the organization or project, `who`
follows the choice, and says so while nothing is picked.

One function says which pages stand alone. The layout and the guard both ask it:

```ts
// src/lib/bare-route.ts
export const isBareRoute = (path: string) => /^\/(oauth\/consent|catalog\/[^/]+\/review)\/?$/.test(path);
```

```svelte
<!-- src/routes/+layout.svelte. An app with a frame of its own leaves that frame out instead. -->
<AppShell bare={isBareRoute(page.url.pathname)} … >
```

```svelte
<!-- src/routes/catalog/[id]/review/+page.svelte -->
<PageBody>
	<ApprovalCard
		title="Approve {skill.name} {skill.version} for the public catalog?"
		{status}
		{statusText}
		who={{
			scope: 'product',
			owner: 'Example, the public catalog',
			notFor: selectedOrg?.name ?? null,
			affects: 'Everyone who uses Example can install this skill.',
			role: 'Example operator',
			account: me.login,
		}}
		impact={skillImpact(skill)}
		unverified={false}
		bind:note
		noteMaxLength={500}
		hint="Approving makes it live: …"
		declineLabel="Refuse"
		{error}
		{busy}
		onapprove={() => decide('approve')}
		ondecline={() => (note.trim() ? decide('refuse') : (error = 'Say why in the note.'))}
	>…</ApprovalCard>
	<a href="/catalog">Back to the Catalog</a>
</PageBody>
```

The guard's `decision-page` rule reports a route page that shows `ApprovalCard`, `ConsentCard`, `SaveCard`
(from `web/v0.101.0`) or `ApprovalWho`, itself or in a component it imports, unless `bareRoutes` says that the page stands alone.
Pass the function above. It gets the address as the folders spell it, without groups:
`/catalog/[id]/review`. It cannot see whether the layout really leaves the frame out, a card that comes
through an index file or an `import()`, a card reached through a variable (`const C = A.ApprovalCard`,
`<svelte:component this={A.ApprovalCard}>`), a card drawn in a `+layout.svelte`, or a decision page with
none of the four: those are for review.
An exception is `decision-page:<file>`, with the reason.

#### The level and the touches

`impact` is an `ApprovalImpact`: `{ severity, kind?, reason, touches }`.

| `severity` | Shape and colour | Means |
|---|---|---|
| `low` | Circle with a tick, `--color-success` | Only records change, and it can be undone |
| `medium` | Diamond with an exclamation mark, `--color-warning` | Gives someone power or lets them see something, or changes what runs |
| `high` | Octagon with a cross, `--color-destructive` | Stops, replaces or deletes something, or cannot be undone |

`kind` names the decision after the level's word ("Medium · Permission") and `reason` says why in one line.

The kit owns the touches, their icons and their order, so an icon means the same in every product. A
product's strip shows the ones its approvals can touch, always the same ones, each `true` (lit) or `false`
(struck out):

| Touch | Lit when the decision changes |
|---|---|
| `access` | Who or what may do something: a permission, a sign-in, a domain name |
| `host_files` | Files on a machine |
| `programs` | What is installed, started or stopped |
| `secrets` | A password, a token, a secret value |
| `data` | What is stored: a database, a person's records |
| `sharing` | Who else can see something: made public, sent to another person or company |
| `skills` | A skill: how AI agents do one kind of task |
| `rules` (`web/v0.95.0`) | A rule: a short standing instruction that AI agents always follow |

One table in the product turns a stored request into its `impact`. Name the strip as a type, so a page
that forgets a touch does not compile:

```ts
// src/lib/approval-impact.ts
import type { ApprovalImpact, ApprovalTouch } from '@more-than-code/product-kit-web/approval';

type Touch = Extract<ApprovalTouch, 'access' | 'data' | 'sharing'>;
type Impact = ApprovalImpact & { touches: Record<Touch, boolean> };

export function changeImpact(change: Change): Impact {
	if (change.kind === 'deletes')
		return { severity: 'high', kind: 'Delete', reason: 'It cannot be brought back', touches: { access: false, data: true, sharing: false } };
	return { severity: 'low', kind: 'Edit', reason: 'You can change it back', touches: { access: false, data: true, sharing: sharedWith(change) } };
}
```

- **The product decides, never whoever asked.** An agent has no field for the level or the touches.
  A request of several steps takes the highest level and every touch of its steps.
- **Unknown is not harmless.** A level the kit does not know shows as High, and only an explicit `false`
  strikes a touch out. A kind of request the table does not know must not show a card at all.
- `ApprovalEffects` goes in the card's `children` where approving does more than change the record shown:
  the same rows on every page, in one order, a row where nothing happens saying "Nothing".
  `null` means the product knows that nothing happens. A value it could not read says so in the
  `headline`; never pass `null` or an empty string for it, or leave the row out.
- What an agent wrote about its request goes in `ApprovalClaim`, after the facts, never among them. It
  shows characters that print nothing or turn the line around as their codes.
- The colours are the product's own tokens, as for the `Badge` tones. Without `--color-success` in its
  `app.css`, Low is grey. The kit darkens the words and shapes towards `--foreground`, so they read on
  the tint; the tint needs a browser with relative colours (2024 or newer) and is left out in an older one.

The guard's `decision-impact` rule reports a route page that shows `ApprovalWho`, itself or in a component
it imports, and not both `ApprovalLevel` and `ApprovalTouches`: a decision page with a form of its own
shows them too. For the cards the type check asks for `impact`. The rule follows imports as
`decision-page` does and misses what that rule misses; whether the three stand together in every state of
the page is for review. An exception is `decision-impact:<file>`, with the reason.

#### The whole story

`story` draws the order things happen in as a small flow, after the touches: who
asked, the decision that everything waits for, what it makes possible, and what the agent says comes
next. Steps run downwards on a phone and in one row where there is room.

```ts
// src/lib/approval-story.ts
import type { ApprovalStatus, Story } from '@more-than-code/product-kit-web/approval';

export function accessStory(request: Request, status: ApprovalStatus): Story {
	const refused = status === 'declined' || status === 'expired';
	return {
		asked: `An agent asked, ${ago(request.createdAt)}`,
		act: status === 'approved' ? 'You approved 1 permission' : refused ? 'Nothing changed' : '1 permission',
		next: refused ? 'The project cannot deploy here' : 'The project can deploy here',
		claim: request.reason,
		claimHint: 'Example starts nothing by itself.',
	};
}
```

| `status` | The decision | `next` | `claim` |
|---|---|---|---|
| `pending` | "Waits for you", filled, numbered 2 | "After you approve", a lock | a lock, dashed |
| `approved` | "Done", a tick | "Now possible", a tick | a question mark, dashed |
| `declined`, `expired` | "Declined" or "Expired", a cross | "Not possible", a dash | left out |
| `failed`, or one the kit does not know | "Failed", a cross | left out | left out |

- The kit picks the word and the shape from `status`; the product's texts must fit it, so work them out again
  when it changes. `act` follows what is ticked on the page.
- **Only what the product knows goes in `next`.** It says what becomes possible, not that it will happen. What
  the product does itself on approval is part of `act`. The compact view leaves the story out, so `act` and `next`
  never say something that stands nowhere else ("Compact by default").
- **What the agent will do is a claim.** It goes in `claim`, which is always last, dashed and in quotation marks,
  and never gets a tick. It is cut at 80 characters, so show the whole note in `ApprovalClaim` too.
- **Only where it helps.** With neither `next` nor `claim` nothing is drawn: the decision is the whole story.
- It says the order; `ApprovalEffects` says what changes. Keep these texts to a few words.

#### Long texts

An assistant's change to a note or a prompt can be pages long. The person must be able to read it, must see
that there is something to read, and must reach the buttons without scrolling past it. Give
each text of more than one line to the card in `texts`, and the one-line fields to `ApprovalFields` as before:

```svelte
<PageBody>
	<ApprovalCard {title} {status} {statusText} {who} {impact} unverified={false}
		texts={fields.filter(isText).map(({ key, label, before, after }) => ({ key, label, before, after }))}
		{onapprove} {ondecline}
	>
		<ApprovalFields fields={fields.filter((field) => !isText(field))} />
	</ApprovalCard>
</PageBody>
```

- **A long comparison starts closed**: a row above the buttons with the text's name, how many lines are added and
  removed, and "You have not opened it yet." It opens under the buttons, which stay at the top while the person
  reads. The card decides what is long: more than about 12 lines on the page, without the unchanged ones.
- **A short one is open** above the buttons. What a delete removes stays in `ApprovalRecords`, always open.
- `before` is what the record holds now; leave it out for a new record. The text is shown as it is, Markdown signs
  included, with hidden characters as their codes, so the person approves exactly what they see.
- When the change is read again with another text, that text is closed and unread again.
- **Width:** the page takes `PageBody`'s default, 768 px. `narrow` is for sign-in and consent, never for a page
  that shows a text.
- The buttons stay at the top of the nearest element that scrolls, so nothing between it and the card may have
  `overflow-hidden`, and no `class` on the card may set it.

#### Compact by default

From `web/v0.82.0` a waiting decision opens compact: on a phone most of them fit on one screen with both
buttons in view. The row right above the buttons says "Show everything", and "Show less" once it is open. The
choice is kept in the browser's `localStorage` (`product-kit.approval-view`), so every approve page of the
product opens in full on that device until the person presses "Show less". There is no setting for it.

| | Compact | Full |
|---|---|---|
| Level, the three `who` lines, an unverified app's warning | shown, the small print beside the name | shown |
| Touches | the strip; its heading and "Not touched" are for screen readers | with both |
| `ApprovalEffects`: what happens | every row, with its sentence | the same |
| `ApprovalEffects`: how long it lasts (`mark: "time"`) | the row; its sentence only when the level is `high` | with its sentence |
| `ApprovalEffects`: where nothing happens | one row that names them all | a row each, with its sentence |
| `ApprovalStory`, `ApprovalClaim`, what is in `ApprovalMore` | left out | shown |
| `statusText` while pending | for screen readers | shown |
| The change, `texts`, `note`, `hint`, `error`, the consent card's address and choices | shown | shown |

`ApprovalCard` and `ConsentCard` do this by themselves, also for the parts in their `children`. Once a card is not
pending it shows everything and has no row. A page with a form of its own puts the parts in `ApprovalView`, and
the fields, the passkey line and the buttons right after it:

```svelte
{#if waiting}
	<ApprovalView {impact}>
		<ApprovalLevel {impact} />
		<ApprovalWho {who} />
		<ApprovalTouches {impact} />
		<ApprovalStory {story} status="pending" />
		<ApprovalEffects {effects} />
		<ApprovalClaim text={request.reason} />
		<ApprovalMore><p>This link works until {time(request.expiresAt)}.</p></ApprovalMore>
	</ApprovalView>
	<form method="POST">…</form>
{/if}
```

- **Nothing the person must know may be left out.** A warning, a problem or a value that could not be read never
  goes in `ApprovalMore`, in the sentence of a row where nothing happens, in the sentence of a `"time"` row or in a
  pending `statusText`: put it in `hint`, in a `Notice`, or in a row that happens.
- **What approving does stands outside the story too.** A `story`'s `act` and `next` are left out with it, so a card
  with a `story` also says what they say in `ApprovalEffects`, in its fields or in `hint`.
- What the agent wrote is left out because nobody checked it. The facts must be enough to decide without it.
- A part outside a card and `ApprovalView` shows everything, as before.

#### Save pages

From `web/v0.101.0`. Where an agent tool can't save a change itself and gives the person a link instead, the link
opens a page with that one change and a Save button, not a general settings page with the values filled in somewhere.
It is the approval page's form, alone on its page, with Save in place of Approve. Nothing waits on the server, so there is no
Decline: closing the page is enough.

```svelte
<!-- src/routes/save/retention/+page.svelte, opened as /save/retention?days=30&project=a&project=b -->
<PageBody>
	{#if proposal}
		<SaveCard
			title="Delete records after {proposal.days} days"
			who={{ scope: 'project', owner: names(targets), note: '', affects: 'Everyone who uses them.', role: 'Owner of each project', account: me.login }}
			impact={retentionImpact(proposal)}
			changes={[{ key: 'days', label: 'New value', next: `${proposal.days} days` }]}
			{targets}
			settings={{ href: `/settings/retention?days=${proposal.days}`, label: 'Choose another value in Settings' }}
			{busy}
			onsave={save}
		>
			<ApprovalEffects effects={retentionEffects(proposal)} />
		</SaveCard>
	{:else}
		<ConsentUnavailable title="This link does not work" message="A value in it is missing or not allowed. Nothing was changed. Ask for a new link." homeHref="/" homeLabel="Open Example" />
	{/if}
</PageBody>
```

```ts
let targets = $state<SaveTarget[]>(read); // { key, name, now: 'no limit', state: 'ready' }
async function save(keys: string[]) {
	busy = true;
	for (const key of keys) {
		const target = targets.find((t) => t.key === key)!;
		target.state = 'saving';
		Object.assign(target, await saveOne(target)); // { state: 'saved' }, { state: 'failed', reason }, { state: 'changed', now }
	}
	busy = false;
}
```

| `state` | Drawn as | Saved? |
|---|---|---|
| `ready` | a tick the person can take away, on at first | when ticked |
| `changed` | the same, with `now` as it is today and a line that asks to check it | when ticked |
| `same` | a dash, "Already so, left out" | no |
| `refused`, or one the kit does not know | a dash and `reason` | no |
| `saving`, `saved` | a spinner; a tick mark, without `now` | |
| `failed` | a cross and `reason` | tried again by the next press, and the button says so |

- **One place is not listed**: `who` names it, and its `now` goes in `changes`. With several, `now` goes in each target and
  `changes` holds what is the same for all. Different changes need a link each.
- **A value that could not be read is `null`**, and the card says so. Leave `now` out only where nothing is there yet.
- **The card says how it went** in one line under the title, which is announced: saved, some saved, already so, changed,
  nothing to save. `status` replaces the words, never the colour. The button is gone when nothing can be saved.
- **The values are not fields.** What the person reads is what is saved. `settings` leads to the normal page with the same
  change filled in. `fields` is for what only the person may type, such as a password: start it empty, and it stays out of the link.
- **On a phone** the button stays at the bottom of the screen while the card is taller than it, so nothing between the card
  and the element that scrolls may have `overflow-hidden`.
- `SAVE_TARGETS_MAX` (16) is how many places a person still reads. It is fixed in the kit; check it where the link is made.
  A card with more saves nothing and says so. A link that names one place twice shows it once: the first target of a `key` counts.

What the product does:

1. **Every link an agent tool gives for saving a change opens such a page.** The guard can't see a tool's links: keep
   them in one list, with a test that each opens a page `isBareRoute` knows.
2. **The change may travel in the link when nothing in it is secret.** Anyone can make such a link, so the page never says
   who proposed it, ignores what it does not know and checks each value as it opens, and the API checks it again.
   A password, a token or a key never goes in a link.
3. **Opening only reads.** Save is the signed-in person's own request, with the product's request check and passkey; an
   agent's token is refused there. The page is never framed or cached.
4. **The level, the touches and the effects come from the product's table**, never from the link.
5. **Nothing is saved over a value the person did not see.** Send the `now` they saw and let the API refuse when it
   differs, or read again right before saving. Then set `changed` with the new `now`.
6. A change the server holds until someone decides keeps `ApprovalCard`, and one prepared in the product's own chat
   keeps the chat's card.

#### The choices of a connected app

The web half of `server/approval`'s "A choice for each connected app": the person says, for each app and each
area, whether its changes ask first. On the connect screen it goes in the card's children,
after the permissions:

```svelte
<ConsentCard {title} unverified={app.unverified} {returnsTo} {who} {impact}>
	<ConsentScopes {legend} bind:value={scopes} items={permissions} />
	{#if !app.unverified}
		<ApprovalChoices {items} {values} name="without_asking" onchange={(kind, asks) => (values[kind] = asks)} />
	{/if}
</ConsentCard>
```

- **`values` come from the server**, `DefaultChoices` for a new connection: `{ creates: false }`, as new records
  save at once until the person switches that on. The closed line then says so. An empty object
  shows every switch on, so new records would ask too: another start than the default.
- **`items`**: the areas this app may reach, in the product's words, then `creates`, then one `locked` row for what
  always asks ("Deleting, sharing and sending"). An app that can add records always gets the `creates` row: the
  closed line knows only the rows it is given, and without that one it says "It asks you first" while new records
  save at once. When the person unticks a permission, take its area out of the
  list: `ParseChoices` refuses an area that was not offered.
- **An app that named itself gets no list here**, only the "Unverified app" warning. It is in Settings.
- **In Settings**, each app has its own `ApprovalChoices`, without `name`: `onchange` saves one switch, and the
  product passes the saved `values` back.
- **After an approval**, give `ApprovalCard` `choices` with a link to that app in Settings, only for a change that
  has a switch: not for a delete, nor for a tool that always asks. It is a link and not a one-tap switch, so that
  saying yes once never means yes from now on.

### Settings pages: a short list of named groups

The rule for every product, for each page whose job is to change how the product
behaves for a person, an organization or a project:

1. **Groups, not a pile.** Every row sits in a named group; nothing stands outside one.
2. **Lists live on a second page.** Signed-in devices, connected apps, passkeys, tokens, members: one
   row with a count, which opens the list's own page.
3. **What matters most comes first.** Groups stand in the order below; in a group, the row used most.
4. **One row, one thing**: a control that changes in place, a link to a second page, or a line of
   information. Anything with more than one field (email, password) has its own page.
5. **A link row shows the state now** on its second line: the address, "3 devices", the plan.
6. **Two levels.** Settings, then one page with its own URL and a breadcrumb back. A record opened
   from a list on a second page is the one exception.
7. **Short.** At most 7 groups, and at most 6 rows in a group. A group that needs more gets a page.
8. **In-place settings save at once** and show a failure in their row (`error`). The primary page has
   no Save button; a form on a second page has its own.
9. **Rare and destructive things come last**, each behind a `Confirm`. Plain Sign out stays with the account.
10. **Actions at the top** of a second page ("Page layout" above), "Sign out everywhere else" too.
11. **Hide what a person cannot use**; don't show it disabled.
12. **The same words everywhere**: Account, Email, Password, Sign-in methods, Passkeys, Signed-in
    devices, Connected apps, Plan and usage, Appearance, What's new, About.

| `kind`, in order | Rows |
|---|---|
| `account` | Name, email and Sign out, then Profile, Email, Password, Sign-in methods, Passkeys, Signed-in devices |
| `plan` | One link: the plan, with its usage |
| `product` | The product's own groups, 1 to 3 |
| `connections` | Connected apps, Connect an AI assistant, tokens; each with a count |
| `appearance` | Language, theme, notifications |
| `tester` | Tester and developer tools, shown to testers only |
| `about` | "Help and feedback" first, a group of its own: Report a problem or an idea ("Report button" above). Then About: What's new with the version, Terms, Privacy |
| `danger` | Sign out everywhere, Delete account |

A product leaves out a group it does not have. Things a person makes or collects are content, not
settings: they belong in the navigation, and until then get one link row each. Organization and
project settings follow the same shape: General, Members, Access, the product's groups, Danger.

```svelte
<script lang="ts">
	import { SettingsGroup, SettingsRow } from '@more-than-code/product-kit-web/settings';
</script>

<PageHeader title="Settings" />
<div class="flex flex-col gap-6">
	<SettingsGroup title="Account" kind="account">
		<SettingsRow title={user.name} description={user.email}>
			{#snippet control()}<Button variant="outline" onclick={signOut}>Sign out</Button>{/snippet}
		</SettingsRow>
		<SettingsRow title="Signed-in devices" description="{devices} devices" href="/settings/devices" />
	</SettingsGroup>
	<SettingsGroup title="Learning" kind="product">
		<SettingsRow title="Read replies aloud" error={voiceError}>
			{#snippet control(props)}<Switch {...props} checked={voice} onCheckedChange={saveVoice} />{/snippet}
		</SettingsRow>
	</SettingsGroup>
</div>
```

The guard's `settings-page` rule holds rules 1, 2, 3 (the groups' order), 4 and 7 on every
`src/routes/**/settings/+page.svelte`, and on the files listed in its `settingsPages` option. Such a
page holds only headers (a component named `…Header` counts), `Notice`, `NoticeList`, the loading, error and empty
states, dialogs, `SettingsGroup` and `SettingsRow`; plain `<div>`s and the page's shell component may
wrap them. `kind` is written out, not computed. It reads that one file: it does not look into a
component inside a row, and a group in a component of its own is reported, so keep the groups on the
page. `{#if}` and `{:else}` count as one. A page that has to wait is an `allow` entry,
`settings-page:<file>`, with the reason and item id. **Rules 5, 6, 8, 9, 11 and 12 and the order inside
a group are checked by eye in review.**

### Server settings: a page for each section, and which value wins

What the product's owner may change about the server itself: spending caps, message limits, sign-up. The
rule for every product:

1. **The main page has one link row per section**, in named groups ("Settings pages" above), with its state
   now on the second line: "US$5.00 a day · US$0.42 spent today". No fields there.
2. **Each section has its own page** with every detail: the state first, then the fields.
3. **A saved value wins over the environment variable, and the variable over the default.** The page says
   for every value where it comes from, and offers the next one in that order.
4. **The server wins where the product says so.** `ServerWins` is for what whoever runs the host must be able
   to hold in place: while the variable is set, the page shows it locked. `ServerOnly` is for what is needed
   before the database can be read, and for what protects the server. The page only says whether a secret is set.
5. **A saved change is in use at once**, or the page says until when the old value counts.

**Where a setting belongs.** Ask when a change can count:

| The value | Belongs in | A change counts |
|---|---|---|
| Is read once, when the app starts | The environment variables, in the project's settings where the app is hosted | From the next deploy |
| Is kept in the database and can change while the app runs | Server settings | At once |
| Is needed before the database can be read, such as the database's address or the key that opens saved secrets | The server's own environment or file, never only the database | When the app starts next |

- Not everything can or needs to be on the page. Put a value there when the owner has a reason to change it
  while the app runs.
- A value on the page may have an environment variable too. The variable is then its starting value, and
  counts only while nothing is saved (3 above), unless the setting is `ServerWins` or `ServerOnly` (4).
- A value that belongs on the page, but that some code still reads only at the start, stays on the page with
  `Effect: settings.Restart`, so the page says that the old value counts until then.

The product lists its settings once (`server/settings`):

```go
import "github.com/more-than-code/product-kit/server/settings"

budget, err := guardrail.NewBudget(0) // nothing to spend until the first Load
conf, err := settings.New(settings.Config{
	Settings: []settings.Setting{
		{Key: "chats.day_usd", Section: "chats", Kind: settings.USD, Env: "EXAMPLE_CHAT_DAY_USD",
			Default: "2", Min: 60_000, Zero: true}, // micro-USD; 0 stops the chats
		{Key: "chats.messages", Section: "chats", Kind: settings.Count, Env: "EXAMPLE_CHAT_MESSAGES", Optional: true, Min: 1},
		{Key: "chats.keep", Section: "chats", Kind: settings.Switch, Env: "EXAMPLE_CHAT_KEEP", Order: settings.ServerWins},
		{Key: "chats.key", Section: "chats", Kind: settings.Secret, Env: "EXAMPLE_CHAT_API_KEY", Order: settings.ServerOnly},
	},
	Store: settingStore{pool},
	OnChange: func(v settings.Values, keys []string) {
		day, _ := v.USD("chats.day_usd")
		if err := budget.Set(day); err != nil {
			slog.Error("chat budget not set", "err", err)
		}
	},
})
if err != nil {
	return err // a mistake in the list, or a variable that can't be used: it names the variable, never its value
}
if err := conf.Load(ctx); err != nil {
	return err
}
go conf.Run(ctx, time.Minute) // only with more than one process: reads what the others saved
```

- A value is read where it is used: `conf.Values().Count("chats.messages")`, whose `ok` is false for no limit.
  What holds a copy hears of a change through `OnChange`; the first read that works names every setting.
- An `Optional` number can be "no limit", the text `none`. It is never 0:
  0 is refused, in the variable and the default too, unless the setting has `Zero`.
- `Check` refuses values that do not fit each other, with `settings.Refuse(key, code)`.
- `Effect` says when a new value counts, if not at once: `Restart`, or `Elsewhere` when another program asks
  for it (the product then fills in `View.InUse`).
- When the database can't be read, the last values stay in use. A saved value that no longer fits does not
  count, and the page and the log say so.
- Never change a `Key`: it names the saved row.

The table and its SQL are the product's. Each write names the value the page showed, so nobody overwrites a
change they have not seen:

```sql
CREATE TABLE server_settings (
  key      text        PRIMARY KEY,
  value    text        NOT NULL,
  saved_by text        NOT NULL,
  saved_at timestamptz NOT NULL
);
```

```go
type settingStore struct{ pool *pgxpool.Pool }

func (s settingStore) Saved(ctx context.Context) ([]settings.Saved, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value, saved_at FROM server_settings`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[settings.Saved])
}

func (s settingStore) Save(ctx context.Context, by string, at time.Time, writes []settings.Write) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, w := range writes {
			var tag pgconn.CommandTag
			var err error
			switch {
			case w.Old == nil:
				tag, err = tx.Exec(ctx, `INSERT INTO server_settings (key, value, saved_by, saved_at) VALUES ($1, $2, $3, $4)
					ON CONFLICT (key) DO NOTHING`, w.Key, *w.New, by, at)
			case w.New == nil:
				tag, err = tx.Exec(ctx, `DELETE FROM server_settings WHERE key = $1 AND value = $2`, w.Key, *w.Old)
			default:
				tag, err = tx.Exec(ctx, `UPDATE server_settings SET value = $3, saved_by = $4, saved_at = $5
					WHERE key = $1 AND value = $2`, w.Key, *w.Old, *w.New, by, at)
			}
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return settings.ErrChanged
			}
		}
		return nil // write the audit row here, in the same transaction
	})
}
```

`settingstest.Run` checks it on a real database. The routes ask first who it is (`server/owner` or
`server/operator`), and a save asks for a fresh passkey where the product has them:

```go
views, err := conf.Section(ctx, "chats")                    // GET: {"settings": views}
views, err := conf.Save(ctx, "chats", caller.ID, body.Changes) // PUT: []settings.Change
if status, code, fields, ok := settings.Status(err); ok {
	httpx.WriteError(w, status, code, fields) // 400 invalid_settings with "fields", 409 settings_changed
}
```

The section's page (`web/v0.97.0`), under its header and its state now:

```svelte
<script lang="ts">
	import { ServerSettings, type ServerSettingChange } from '@more-than-code/product-kit-web/server-settings';
	let { data } = $props();
	let settings = $derived(data.settings);

	async function onsave(changes: ServerSettingChange[]) {
		settings = (await api.put('/server-settings/chats', { changes })).settings; // throws the answer's code and fields
	}
</script>

<ServerSettings
	{settings} {onsave} onreload={invalidateAll} note="Asks for your passkey once" bind:dirty
	groups={[{ title: 'Spending caps, in US dollars', keys: ['chats.day_usd'] }, { title: 'Limits', keys: ['chats.messages', 'chats.keep'] }]}
	words={{
		'chats.day_usd': { label: 'All visitors, a day', hint: (usd) => (usd === '0' ? '0 stops the chats.' : undefined) },
		'chats.messages': { label: 'Messages in one chat' },
		'chats.keep': { label: 'Keep what visitors ask' },
		'chats.key': { label: 'API key' }
	}}
/>
```

- Nothing is saved until Save. The bar lists each change with its old and new value, and marks one that raises
  a limit (`limit: false` in its words turns that off; a length of time is marked only with `limit: true`).
- What only the server can change goes into a last group by itself, and a setting in no group still shows.
- `onsave` returns `false` when the person closed the passkey prompt: their changes stay. A refusal shows
  at its field; `errors` in the words gives the product's own sentence for a code, such as one of `Check`.
- `dirty` is for the page's `beforeNavigate`, to ask before changes are lost.
- On the main page, `settingText(setting, words)` writes a value as this page does.

### Email accounts: the sign-in pages

Entry `/sign-in` (`web/v0.36.0`): one card for each page of a product whose accounts run on
`server/account`. A card is the page's content with its `h1`; the product keeps the routes, the calls and
where to go next. The password is asked for once, on the page the mailed link opens.

| Export | What it is |
|---|---|
| `SignInCard` | `methods` (`{ email, google, github, apple }`, as the server says), `onsubmit({ email, password })`, `onresend(email)`, `googleHref` (a route that sends the browser on) or `ongoogle()`, `githubHref` or `ongithub()` the same for GitHub, `apple` (below), `error` (why the last sign-in failed; gone at the next try) or `refusal` (its code, such as `signup_full` or `account_blocked`: the card has the sentence) with `contact` (the address a blocked person can write to) and `signInFirst` ("An address that already has an account" below), `signUpHref`, `forgotHref`. An address that is not confirmed yet gets its own view with a new link |
| `SignUpCard` | `onsubmit({ name, email })`, `onresend(email)`, `signInHref`, `forgotHref`, and what `SignInCard` takes for its buttons and an opening refusal: `methods` (email only when left out), `googleHref` or `ongoogle()`, `githubHref` or `ongithub()`, `apple`, `error`, `refusal`, `contact`. `agreement` adds a box to tick first (below). No password field. Afterwards the text is the same for a new and a taken address; with `tellsOwner` it promises an email to either (below). The name may be empty: the server fills it in |
| `ForgotPasswordCard` | `onsubmit(email)`, also called by Send again; `signInHref` |
| `SetPasswordCard` | The page a mailed link opens. `purpose` (`verify`, `reset` or `add`), `oninspect(token)` (resolves to `{ email }`, without using the link up), `onsubmit({ token, password })`, `signInHref`, and `onresend(email)` for `verify`, `forgotHref` for `reset` or `methodsHref` for `add` (["A second email"](#a-second-email-with-a-password)) |
| `postAccount(url, body, fetchFn?)` | Posts JSON and returns the answer (or an envelope's `payload`); rejects with an `AccountRefusal` (`code`, `status`, `retryAfter`) |
| `accountErrorText(error)` | The sentence for a refusal of `server/account`, `server/signup` or `server/standing`, in the current language |
| `PASSWORD_MIN`, `PASSWORD_MAX` | 10 and 1024, as in `server/password` |

Every card also takes `title`, `lead` (not `SetPasswordCard`), `footer` (a snippet: the terms, a
`LanguageSwitch`) and `class`. Each card that sends a mail also takes `humanCheck` (["A check on a busy day"](#a-check-on-a-busy-day)): all but
`SetPasswordCard` with `purpose="reset"`.

```svelte
<!-- src/routes/signin/+page.svelte -->
<script lang="ts">
	import { csrfFetch } from '@more-than-code/product-kit-web';
	import { postAccount, SignInCard } from '@more-than-code/product-kit-web/sign-in';

	let { data } = $props(); // methods from GET /auth/methods, next checked by the product
	const post = <T,>(url: string, body: object) => postAccount<T>(url, body, csrfFetch('X-Example-CSRF'));
</script>

<SignInCard
	methods={data.methods}
	onsubmit={async (values) => location.assign((await post<{ next: string }>('/auth/signin/password', { ...values, next: data.next })).next)}
	onresend={(email) => post('/auth/verify/resend', { email })}
	{ongoogle}
	signUpHref="/signup"
	forgotHref="/forgot"
/>

<!-- src/routes/verify/+page.svelte -->
<SetPasswordCard
	purpose="verify"
	oninspect={(token) => post('/auth/verify/inspect', { token })}
	onsubmit={async (values) => location.assign((await post<{ next: string }>('/auth/verify', values)).next)}
	onresend={(email) => post('/auth/verify/resend', { email })}
	signInHref="/signin"
/>
```

- **A box to tick before an account is made**, for an age limit or the terms. `agreement` is the words beside
  it, with their links; `agreementError` is what it says when it was not ticked. Until it is ticked the form
  and the Google, GitHub and Apple buttons look off, a press marks the box and moves to it, and none of them calls
  the product or has an address to open. So whatever arrives was ticked, and the product says so in its call.
  The server still checks it. When it turns back a Google sign-in for a new account without it, send the
  person to this page with `agreementMissing`, which opens with the box marked:

  ```svelte
  <SignUpCard
  	methods={data.methods}
  	googleHref="/api/auth/google/start?age=1"
  	onsubmit={(values) => post('/api/register', { ...values, ageConfirmed: true })}
  	onresend={(email) => post('/api/verify-email/resend', { email })}
  	signInHref="/login"
  	agreementError="Confirm you’re 16 or older to create an account."
  	agreementMissing={page.url.searchParams.get('error') === 'age_required'}
  >
  	{#snippet agreement()}I’m 16 or older and agree to the <a href="/terms" target="_blank" rel="noopener">Terms</a>.{/snippet}
  </SignUpCard>
  ```

- **What a taken address reads** (`web/v0.70.0`). Set `tellsOwner` once the server mails the owner of a taken address
  how they sign in ("Telling the owner of a taken address", `server/v0.64.0`): the text after sending is then "We’re
  sending an email to …", for every address. Before that it is untrue, so leave it out.
- **When the day's sign-ups are used up** (`RateLimited.Everyone` from a sign-up), answer with the code `sign_ups_full`:
  the form says "Too many sign-ups right now. Try again later." `rate_limited` says "too many tries" and when to
  come back, in hours when that is more than 90 minutes away.
- **An address that already has an account** (`web/v0.75.0`). When `server/account` answers `ErrSignInFirst` to an outside
  sign-in, the callback sends the person back here with the code and the provider, and the notice says what to do next:

  ```svelte
  <!-- /signin?error=sign_in_first&provider=github -->
  <SignInCard … refusal={page.url.searchParams.get('error') ?? undefined}
  	signInFirst={{ provider: page.url.searchParams.get('provider'), opensMethods: true }} />
  ```

  It reads "This email address already has an account. Sign in below the way you did before. We then take you to
  “Sign-in methods”, where you can add GitHub." Set `opensMethods` only when the product does open that page after this
  sign-in; without it the text is "…, then add GitHub under “Sign-in methods”". Nothing joins by itself: adding stays a step of
  the signed-in person. A provider the kit does not know is not shown, since anyone can type one in the address bar, and
  the page cannot say how the account signs in: only the mail to its owner does (`TellOwner`). A product
  that calls the page something else gives its own text for `signin_first_opens`, `signin_first_with`, `signin_error_first` and
  `signin_error_identity_conflict`.
- **The order** (`web/v0.67.0`) is the kit's, the same in every product: Google, Apple, GitHub, then email. `methods` only says
  which of them show.
- **GitHub's button** has GitHub's logo, the unchanged mark of its own [icon set](https://github.com/primer/octicons),
  black on a light page and white on a dark one (as the only way in, the button's text colour). GitHub's [logo rules](https://github.com/logos) apply to it.
- **Google's button** follows Google's [branding rules](https://developers.google.com/identity/branding-guidelines),
  which its app verification asks for: Google's logo, and Google's light or dark colours in place of the
  product's. Only the font is the product's own. A product adds no logo and needs no guard exception; a
  Content-Security-Policy needs `data:` in its `img-src`.
- **Apple's button** (`web/v0.64.0`) follows Apple's [rules for a button of one's own](https://developer.apple.com/design/human-interface-guidelines/sign-in-with-apple):
  black on a light page, white on a dark one, as large as the others. Apple allows only its own logo files, and
  they are not the kit's to pass on, so the product downloads "Sign in with Apple Logo" from
  [Apple's design resources](https://developer.apple.com/design/resources/), serves the black and the white
  file made for a button with text (uncut, not redrawn) and names them. Without `apple` there is no button:

  ```svelte
  <SignInCard methods={data.methods} apple={{ logo: { black: '/apple-black.svg', white: '/apple-white.svg' }, href: '/auth/apple' }} … />
  ```

- **Callbacks** resolve when it worked and reject with the refusal. After a sign-in, a confirmed sign-up or
  `ongoogle` the card stays busy while the product goes to the next page. After a reset it says so and
  links to sign in, since a reset opens no session.
- **A 401 here is not an ended session.** It is a wrong password or a used link. Use `postAccount`, not the
  product's own API client, if that one answers a 401 by sending the person to sign in.
- **The link's token** is the whole fragment, `https://app.example/verify#<token>`, so it reaches no server
  log or referrer. The card takes it out of the address bar; the product does not read it. A page reloaded
  after that shows the dead-link view, and the mailed link still works. The page needs JavaScript.
- **Text** is the kit's own (`signin_…` in `kitEnglish`), in English and Simplified Chinese. For other
  languages add those keys to the product's `kit` file ("Translation" below).

#### A check on a busy day

From `web/v0.72.0`: the page's half of ["Asking for a person on a busy day"](#asking-for-a-person-on-a-busy-day). With `humanCheck`, a
card that is refused with `human_check_needed` shows Cloudflare Turnstile's box, and sends the form again by itself
once the check passed. The person types and presses nothing twice, and can still take Google, Apple or GitHub instead. What they change while the box waits is what goes out. Before that nothing shows, and nothing loads from
Cloudflare.

```svelte
<script lang="ts">
	// The site key is public; it comes with the page's settings, so a product without one passes undefined: no check.
	const humanCheck = data.turnstileSiteKey ? { siteKey: data.turnstileSiteKey } : undefined;
</script>

<SignUpCard
	{humanCheck}
	onsubmit={(values) => post('/auth/signup', values)}
	onresend={(email, humanToken) => post('/auth/verify/resend', { email, humanToken })}
	signInHref="/signin"
/>
<ForgotPasswordCard {humanCheck} onsubmit={(email, humanToken) => post('/auth/forgot', { email, humanToken })} signInHref="/signin" />
```

- **Every card with "send again" needs it**: `SignInCard` and `SetPasswordCard` with `purpose="verify"` too, whose `onresend` gets the token the
  same way. Without it a card says "Confirm you’re a person, then try again" on a busy day, and has no box to do it in.
- **Release the page before the server's key.** With the key set and no `humanCheck` on the page, a busy day refuses everybody.
- **A Content-Security-Policy** needs `https://challenges.cloudflare.com` in `script-src` and `frame-src`.
- **When the box cannot load** (blocked, offline, a wrong key), the card says to sign in another way or to come back tomorrow.
- **A form of the product's own** shows the box itself, and asks its server with `humancheck.Checker`. A token works once and
  lasts five minutes; `null` means it ran out, and the box starts again by itself. For a second token, show a new box with `{#key}`:

  ```svelte
  <HumanCheck siteKey={data.turnstileSiteKey} action="contact" onpass={(token) => (humanToken = token)} />
  ```

### Sign-in methods: more than one way in to an account

Entry `/sign-in-methods`, the web half of `server/account`'s `Methods`, `AddIdentity` and `RemoveIdentity`
(`signin/google` above). A row in Settings' Account group, after Password, opens a page of its own:

```svelte
<SettingsRow title="Sign-in methods" description={signInMethodsText(methods)} href="/settings/sign-in" />
```

```svelte
<script lang="ts">
	import { SignInMethodsCard } from '@more-than-code/product-kit-web/sign-in-methods';
</script>

<PageHeader title="Sign-in methods" />
<SignInMethodsCard
	methods={data.methods}
	providers={['google']}
	email={user.email}
	passwordHref="/settings/password"
	refusal={page.url.searchParams.get('error') ?? undefined}
	onadd={async (provider, password) => {
		const { url } = await postAccount<{ url: string }>(`/api/account/methods/${provider}`, { password });
		location.assign(url);
	}}
	onremove={async (provider, password) => {
		await removeMethod(provider, password);
		await invalidateAll();
	}}
	onsigninagain={signOutAndBackHere}
/>
```

- `methods` is the server's answer as it is: `{ password, identities: [{ provider, label }], fresh }`.
  `providers` are the ones the product offers, in any order: the rows are always Google, Apple, GitHub, then the
  password. One the account still has from before shows too, with Remove.
- **The icons** are the kit's. Google's is a `data:` picture (`img-src`). Apple's row has a plain sign-in icon,
  because Apple allows its logo only inside a Sign in with Apple button.
- **The proof.** With `fresh` an add starts at once. Otherwise the card asks for the password, or, on an
  account without one, for a new sign-in (`onsigninagain`: sign out, sign in, come back to this page). The server
  decides: when it answers `proof_needed` on a page left open, the card asks then.
- **The only way in has no Remove**, and the card says why.
- `refusal` is the code the provider's callback came back with (`identity_taken`, `identity_conflict`,
  `wrong_account`). On the sign-in page, `SignInCard`'s `refusal="sign_in_first"` says to sign in as before, and with `signInFirst` which one to add here afterwards.
- With 6 rows in the Account group already, leave Password out: this page links to it.
- **Text** is the kit's own (`methods_…`), in English and Simplified Chinese.

#### The help text

`SignInMethodsHelp` (`web/v0.75.0`) is the explanation for the product's help or documentation page, the same in every product: one
account can have several ways in, each with an email address of its own, and the same button opens the same account on the sign-up page too; how to add one; that the main email, the one
the person signed up with, is the one shown; and that two accounts are never merged. It has four `h2` sections, in the
page's language. Give the page's address to `SignInMethodsCard` as `helpHref`: a link stands under its list.

```svelte
<!-- src/routes/help/sign-in/+page.svelte, open without signing in -->
<PageHeader title="Signing in" />
<SignInMethodsHelp providers={['google', 'github']} />
```

Use it once the product offers a second email too (`onaddemail`, below), or "each can have a different email address" is not
true of the password. Show the main email everywhere (the account menu, members, mail); the addresses of the
other ways in stand only on the Sign-in methods page, where the person needs them to know what they added.

#### A second email with a password

From `web/v0.74.0`, with `server/v0.67.0`: the page's half of `server/account`'s `AddEmailSignIn`, `InspectEmailSignIn` and `ConfirmEmailSignIn`. With `onaddemail`,
a person who signs in with Google, GitHub or Apple and has no password gets **Add** beside "Email and password". They
type an address, their account's own is filled in, and choose the password on the page the mailed link opens.
The account's main email stays what it was.

```svelte
<SignInMethodsCard … onaddemail={(email) => postAccount('/api/account/methods/email', { email })} />

<!-- src/routes/add-email/+page.svelte, which the link opens: https://app.example/add-email#<token> -->
<SetPasswordCard
	purpose="add"
	oninspect={(token) => postAccount('/api/account/methods/email/inspect', { token })}
	onsubmit={async (values) => {
		await postAccount('/api/account/methods/email/confirm', values);
		location.assign('/settings/sign-in');
	}}
	methodsHref="/settings/sign-in"
	signInHref="/signin"
/>
```

- **Every address gets the same answer.** The card says that an email is on its way; only a mail to a taken address says
  that it has an account. So the route answers the same too.
- **The added address** has a row of its own, "Second email", from `added_email` in the server's answer. Its Remove
  calls `onremove("email", password)`. The password stays, and works with the account's own
  address, so the question before it sends a person who did not add the address to the password reset: changing
  the password needs the current one, which they do not know.
- **The link's page is for the signed-in person.** Leave it out of the product's redirect to the sign-in page: that would lose
  the token. The card itself says "Sign in first" when `oninspect` is refused with a 401 other than `invalid_token`; the link
  still works after that. `invalid_token`, `has_password` and `email_taken` lead back to `methodsHref`.
- Without `onaddemail` the card looks as before.

### A person's profile

Entry `/profile` and package `server/profile`. A row in Settings' Account group opens a page of its own, with the
picture, the name others see, and the email address, which is changed under Sign-in methods:

```svelte
<script lang="ts">
	import { ProfileCard } from '@more-than-code/product-kit-web/profile';
</script>

<PageHeader title="Profile" />
<ProfileCard
	name={user.name}
	picture={user.picture_url}
	email={user.email}
	methodsHref="/settings/sign-in"
	onsavename={async (name) => {
		await api.put('/api/me/name', { name });
		await invalidateAll();
	}}
	onsavepicture={async (picture) => {
		await api.put('/api/me/picture', picture); // the Blob is the request's body
		await invalidateAll();
	}}
	onremovepicture={async () => {
		await api.delete('/api/me/picture');
		await invalidateAll();
	}}
/>
```

- **Each callback** rejects with the API's refusal (an `AccountRefusal`, or an error with its `code`), and reads the person
  again, so the page and the account menu show what was saved. The card has a sentence for `invalid_name`,
  `invalid_picture` and `picture_too_large`; anything else shows as on the sign-in pages.
- **The picture.** The person picks a PNG, JPEG or WebP of any size, moves and zooms it under a circle, and the browser sends
  a JPEG of 256 by 256, about 30 KB. The photo itself, with its place and time, never leaves the device. No `blob:` or
  `data:` address is used, so the content security policy needs nothing new for a picture on the product's own origin.
- **A picture from a sign-in provider** shows until the person sets their own. The product decides what Remove leaves; the
  card says that the first letter shows, so don't fall back to the provider's picture after it.
- **Text** is the kit's own (`profile_…`), in English and Simplified Chinese.

The server does not trust the browser. It checks both again, and keeps what `CheckPicture` returns, not what was sent:

```go
func (s *Server) putPicture(w http.ResponseWriter, r *http.Request) {
	// One byte over the limit is enough to know.
	body, err := io.ReadAll(io.LimitReader(r.Body, profile.MaxPictureBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	picture, err := profile.CheckPicture(body)
	switch {
	case errors.Is(err, profile.ErrPictureTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "picture_too_large")
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_picture")
	default:
		s.savePicture(w, r, picture) // the bytes, the content type and a new version
	}
}
```

- **`profile.Name`** answers the name to store, or `ErrName` (`invalid_name`). Run it on a name from a sign-in provider too, and keep
  the old rule for names stored before. Names are not unique: show the address or the unique name where it
  matters who somebody is.
- **Storage is the product's**: a table with the bytes, or a private bucket. Take the picture along when the account
  is deleted.
- **Serve it** from the product's own origin with the stored content type, `X-Content-Type-Options: nosniff`,
  `Cross-Origin-Resource-Policy: same-origin` and `Content-Security-Policy: default-src 'none'; sandbox`, to signed-in people
  who may see that person. An unknown person and one without a picture get the same 404. With a version in the
  address (`/api/users/7/picture?v=3`) it can be `Cache-Control: private, max-age=31536000, immutable`: a new picture has a new address.
- Limit how often a person may save (`server/ratelimit`), and check the write as any other (`server/writecheck`).

### Deleting an account

Entry `/account-deletion`, the web half of `server/standing`. Settings' last group has a row that opens a
page of its own, and that page is `DeleteAccount`:

```svelte
<!-- Settings, in the "danger" group -->
<SettingsRow title="Delete account" description="You can keep it for 7 days after you ask" href="/settings/delete-account" />

<!-- src/routes/settings/delete-account/+page.svelte, under the page's header -->
<DeleteAccount
	days={7}
	what={[t('delete_sign_in'), t('delete_projects'), t('delete_usage')]}
	confirm={{ name: user.login }}
	plan={() => api.get('/account/deletion')}
	orgHref={(org) => `/orgs/${org.id}/members`}
	ondelete={(typed) => postAccount('/v1/account/deletion', { confirm: typed }, csrfFetch('X-Example-CSRF'))}
/>

<!-- The root layout, in place of every page while the API answers account_leaving -->
<AccountDeletionWait deletionAt={leaving.deletion_at} onkeep={keep} onsignout={signOut} />
```

- `plan` answers `standing.Plan` as it is. Leave it out where the product has no organizations. While one
  needs another owner there is no form, only what to do about each, also when someone
  joins after the page opened: a refusal `organizations_need_owner` asks `plan` again. `ondelete` answers
  `{ deletion_at }` (RFC 3339) and throws on a refusal.
- `confirm` is `"password"` for an account that has one, else the name the person types. The server checks
  it again (`account.ConfirmOwner`, `standing.ConfirmName`).
- After `ondelete` the session is gone and the page shows the date. The product clears what it kept in the
  browser, and does not send the person to sign in by itself.
- `onkeep` resolves once the account is kept, and the product loads the app again. A date that has passed
  (`deletion_started`) leaves only Sign out.
- `what` is the product's own list, complete and in plain words. Dates show in the page's language and the
  person's time zone; `formatDate` changes that.

### Organizations

The web half of `server/handle` and `server/org`. The product keeps the pages, the calls and the list
of organizations, which marks the person's account with `personal: true`:

```svelte
<!-- The header; on a phone the same switch goes in AccountMenu's extra("sheet"), with showLabel -->
<OrgSwitch orgs={data.orgs} value={data.orgId} onswitch={switchOrg} />

<!-- In the form of a create dialog or a rename card -->
<HandleField bind:value={name} current={org.name} gitHub error={refusal} />
```

- `error` takes the API's answer (`{ error: "name_unavailable" }`) or an error with its fields. For
  `rename_too_soon`, answer the day as `rename_after` (RFC 3339) and the sentence names it.
- When a rename is not possible yet, show `orgErrorText({ error: 'rename_too_soon', rename_after })` in
  a `Notice` instead of the box.
- Set `gitHub` where the product asks GitHub about names (`handle.Config.GitHub`).

**What the person's own account is called** (from `web/v0.83.0`): what they first signed up with, and it
stays when they add another way to sign in. After a sign-up with email, Google or Apple it is the main email
address. After one with GitHub it is the username, also when GitHub gives an address.

- The username is the account's own name in the product, which `org.SignUp` takes from the GitHub login and
  `server/handle` keeps unique. Do not show the login as GitHub sends it: somebody else may hold that name here.
- An account that got no name, because it was taken, shows its main email address until the person picks one,
  and "Your account" where the product has no address either.
- This shown name is for the lists of `OrgSwitch`, `MoveProject` and `DeleteAccount` (the answer of
  `standing.Plan`). Give it as the account's `name` there and keep the stored one in a field of its own:
  `orgs.map((o) => (o.personal ? { ...o, handle: o.name, name: me.accountName } : o))`.
- A form that names something takes the stored unique name, empty for none, never the address: `current` of
  `HandleField`, and `name` of `AccountToOrg` and of `ProjectPeople`'s `account`, which start the
  organization's name with it.
- The kit does not record which way came first; the product's tables do. A provider's identity made together
  with the user is the sign-up; with none, it was email. If that way in is removed later, use the main email address.
- `OrgSwitch` shows the name alone. Moving a project and deleting the account say
  "Your account (ann@example.com)", so that nobody takes the address for another person's.
- A menu or page of the product's own follows the same rule. Only the person sees their address this way: do
  not send it to others as the account's name.

**The Verified badge** (`/verified-badge`) goes after a verified organization's name wherever the name
shows, with one value, `verified`, that says what was proved:

```svelte
<script>
	// The API answers "github", "operator" or null for an organization (server/handle).
	const proof = (org) =>
		org.verified === 'github' ? { kind: 'github', name: org.name }
		: org.verified === 'operator' ? { kind: 'operator', by: 'Your Product' } : null;
</script>

<PageHeader title={org.name}>{#snippet help()}<VerifiedBadge verified={proof(org)} />{/snippet}</PageHeader>
<p>Ann invites you to <strong>{org.name}</strong> <VerifiedBadge verified={proof(org)} /></p>
```

- `OrgSwitch` takes it on each organization and shows the badge of the current one beside the switch.
  `ApprovalCard`, `ConsentCard` and `ApprovalWho` take it in `who.verified` when `scope` is `organization`.
- An organization that is not verified shows nothing: no "unverified" mark.
- Give `HandleField` `verified`, true or false. True says that another name has no badge; false says that a
  verified organization can still take the name. Without it the box promises that nobody else can, which is
  right only in a product without verified names.
- `orgErrorText` has the sentences for a takeover's refusals, for the operator's page.

Moving a project, in the settings of a project whose organization the person owns:

```svelte
<MoveProject
  name={project.name}
  orgs={ownedOrgs}
  preview={(orgId) => api.get(`/projects/${project.id}/move?org_id=${orgId}`)}
  move={(orgId) => api.post(`/projects/${project.id}/move`, { from_org_id: project.orgId, org_id: orgId })}
  onmoved={(orgId, { warnings }) => openIn(orgId, warnings)}
  blockerText={(kind, count) => t(`move_${kind}`, { count })}
  note={t('move_note')}
/>
```

- `orgs` are the other organizations the person owns. With none, a line says so.
- `preview` answers `org.Preview` and `move` answers `org.Moved` as they are, and both throw on a
  refusal: the API's answer, or an error with its fields.
- The dialog shows how many people lose access and how many invitations and share links stop working,
  and can be confirmed only once they show. What holds the project shows there instead.
- `blockerText` is one line for each of the product's own kinds. `note` is what the product has to add,
  such as what follows the project. Show the warnings on the page the person lands on.

#### A project's people

The web half of `server/project` (`server/v0.74.0`), entry `/project-people` (`web/v0.81.0`). For a
project's page:

```svelte
<script>
	import { ProjectPeople, ProjectVisibility } from '@more-than-code/product-kit-web/project-people';
	import { orgText } from '@more-than-code/product-kit-web/org-switch';
	const at = `/projects/${project.id}`;
	// `handle` is the account's stored unique name, not the shown one ("Organizations").
	const account = org.personal
		? { name: org.handle, note: t('convert_note'), onconvert: (name) => api.post(`/orgs/${org.id}/convert`, { name }).then(reload) }
		: null;
</script>

<ProjectVisibility
	value={project.visibility}
	project={project.name} org={orgText(org)} manages={access.manages} account={org.personal}
	onchange={(visibility) => api.put(`${at}/visibility`, { visibility }).then(reload)}
/>
<ProjectPeople
	project={project.name} org={orgText(org)} visibility={project.visibility} manages={access.manages}
	{people} {candidates} {account}
	onadd={(person, role) => api.post(`${at}/members`, { person_id: person.id, role }).then(reload)}
	oninvite={canInvite ? (email, role) => api.post(`${at}/invites`, { email, role }) : undefined}
	onrole={(person, role) => api.put(`${at}/members/${person.id}`, { role }).then(reload)}
	onremove={(person) => api.delete(`${at}/members/${person.id}`).then(person.you ? home : reload)}
/>
```

- `manages` is the server's `Access.Manages()`. Without it both are for reading, and a person can leave
  (`onremove` with `person.you`). The server decides every call again.
- Every callback throws on a refusal: the API's answer, or an error with its fields. The sentence shows
  where it was asked, and nothing changes on the page until the product's data does.
- `people` holds `project.Access` for each: `{ id, name, email, avatarUrl, you, role, source, own }`. Send
  everybody with a role of their own, the organization's owners and admins, and who is marked `Outside`.
  Whom only the visibility lets in is one line at the top, from `visibility`.
- **Emails show where the answer has one.** Leave them out on the server for everybody who may not see
  them; the page hides nothing.
- `candidates` are the members of the organization without a role of their own on the project. Pass
  `oninvite` only to the organization's owners and admins; for the others the dialog says whom to ask. It
  takes an email address, or what `inviteLabel` names ("GitHub login").
- `roles` and `values` are what the product offers, all by default. One without a role between viewer and
  admin passes `roles={['admin', 'viewer']}` and `values={['private', 'org_view']}`. `roleNotes` says what a role may do
  in the product, and `ProjectVisibility`'s `notes` adds a sentence to its question ("They see its logs too.").
- A role with rules of the product's own, such as one owner a project, goes in the person's `fixedRole`
  ("Owner"): the row shows it and offers no change, removal or leaving. `actions(person)` adds the
  product's own items to a row's ⋯ menu, such as handing it over.
- **In the person's own account** pass `account`. "Add people" then asks to turn the account into an
  organization (`org.Converter`), and goes on to add the first person in the same dialog once the product
  no longer passes it. `AccountToOrg` takes the same props, for the account's settings.

`MemberList` is the organization's own list, `{ id, name, email, avatarUrl, you, role }` with a role of
`server/role`, for everyone in it; `actions(member)` is the row's ⋯ menu. The page has its heading and the
button that invites.

### Translation

Entry `/i18n` (`web/v0.31.0`). The kit owns the setup, the language control and the saved choice, date
and number formats, its components' own text, and the check for missing translations. Each product owns
its text, its translations and its list of terms. English is the base and the default; a product that
does not call `createI18n` sees no change.

| Export | What it does |
|---|---|
| `createI18n({ key, base, locales, kit?, detect?, regions? })` | One object per product: `t(key, values?)`, `tIn(locale, key, values?)`, `has(key)`, `locale` (reactive), `locales`, `isLocale`, `start()`, `setLocale(id)`, `errorText(error)`, `formatDate`, `formatTime`, `formatNumber`, `formatBytes`, `relativeTime` |
| `LanguageSwitch` | The control that changes the language in place: a language icon, the current language in its own name and the browser's own list. For a page header, a Settings row, the sign-in page or a footer. Nothing shows with one language |
| `LanguageLinks` | The same look for a site with one page per language: a list of links (since `web/v0.32.0`). Works without JavaScript |
| `matchLocale(tag, ids)` | The language of `ids` that reads as a browser's tag does (`zh-HK` finds `zh-TW`) |
| `kitEnglish`, types `KitTextKey` and `KitMessages` | The list of the kit's own texts with their English, and the type of a translation of them (since `web/v0.33.0`) |

**To adopt it:**

1. Put the English text in one table and each translation in its own file. Keys are flat; a value is
   `{name}`; a counted text has two keys, `_one` and `_other`. A language with one form, such as Chinese,
   needs `_other` only.

   ```ts
   // src/lib/i18n/en.ts
   export const en = { hosts_title: 'Hosts', hosts_count_one: '{count} host', hosts_count_other: '{count} hosts' } as const;
   // src/lib/i18n/zh-CN.ts
   export default { hosts_title: '主机', hosts_count_other: '{count} 台主机' };
   ```

2. Make the object once and export it. A loader keeps a language out of the first download.

   ```ts
   // src/lib/i18n.ts
   import { createI18n } from '@more-than-code/product-kit-web/i18n';
   import { en } from './i18n/en';

   export const i18n = createI18n({
   	key: 'example.locale', // localStorage
   	base: en,
   	locales: { 'zh-CN': () => import('./i18n/zh-CN') },
   	regions: { en: 'en-NZ' }, // whose dates and numbers English uses
   });
   export const { t, errorText, formatDate, relativeTime } = i18n; // not `locale`: read i18n.locale
   ```

3. Apply the saved choice before the first render: `await i18n.start()` in the root `+layout.ts`'s
   `load`. A prerendered page was built in English and must start in it, so there call `start()` in the
   root layout's `onMount`. A first visit is in English; `detect: true` starts in the browser's language.
   The language is one per page load, held in the module: fine for a static build or `ssr = false`, but a
   server that renders per request would share it between visitors.
4. Show text with `t('hosts_title')` and `t('hosts_count', { count })`. In a script, read it where it
   follows the language: in the markup, a function or a `$derived`. A plain `const` and a prop's
   default keep the first language.
5. Show the choice: `<AccountMenu {i18n} … />`, and `<LanguageSwitch {i18n} />` on the sign-in page.
   The kit's own text follows by itself in Simplified Chinese; for another language, see below.
   Never build a language switch from plain header links or labels.
6. Turn on the check in the product's guard test (below), with the folders that are done, and add
   folders as pages are translated.

**The kit's own text** ("Cancel", "Clear filters", "Select page") is built in in English and Simplified
Chinese. For any other language the product supplies it (since `web/v0.33.0`): one more file per
language, loaded with that language. `kitEnglish` is the list to translate; a `{name}` in it is a value
the kit fills in.

```ts
// src/lib/i18n/kit-zh-TW.ts
import type { KitMessages } from '@more-than-code/product-kit-web/i18n';
export default { cancel: '取消', clear_filters: '清除篩選', selected_count: '已選取 {count} 項' } satisfies KitMessages;
// src/lib/i18n.ts, in createI18n
locales: { 'zh-CN': () => import('./i18n/zh-CN'), 'zh-TW': () => import('./i18n/zh-TW') },
kit: { 'zh-TW': () => import('./i18n/kit-zh-TW') },
```

A text the file leaves out shows the kit's own for that language if it has one, else English. So a
product can also change a few of the kit's Simplified Chinese texts and keep the rest. The English is
not changed here: pass the component's label prop.

**A landing page with one page per language** doesn't need `createI18n`. Give `LanguageLinks` this page in
every language, the current one included, and the control's name in the page's language:

```svelte
<LanguageLinks
	label="语言"
	current="zh-CN"
	languages={[
		{ id: 'en', label: 'English', href: '/' },
		{ id: 'zh-CN', label: '简体中文', href: '/zh-cn' },
	]}
	compact
/>
```

It is a `<details>` with real links, so it works on a prerendered site with `csr = false`, and search
engines find the pages. Keep the `<link rel="alternate" hreflang>` tags in the head.
Without JavaScript a press outside closes the list, except in a header with `transform`, `filter`,
`backdrop-filter`, `contain` or `will-change` (a blurred sticky header, say): there only the button closes it.
`compact` hides the language's name below 640 px, for a header with no room, and keeps the icon and arrow.
The list lines up with the button's right edge; `align="start"` is for a switch on the left. A page that changes language in place
(a landing page, say) uses `LanguageSwitch`; it takes any `{ locale, locales, setLocale }`, not only a
`createI18n` object. A site that has no kit yet adds the web package as a development dependency. Its Tailwind
`@source` line can name `…/product-kit-web/dist/components/i18n` alone, so the page's CSS grows by this
control only.

**API errors.** The API sends a code, not a sentence, and the client translates. `errorText(error)` looks
for `error_<code>_<reason>`, then `error_<code>`, and fills in the answer's other fields; then the
server's own sentence (in English), then `error_general`. It reads the kit's answer
(`docs/api-answers.md`), a `{ code, msg, payload }` answer and an `Error` carrying either. A code that
covers many refusals needs a `reason` before it can be translated.

**Formats** give `""` for a value that is missing or can't be read, so the product writes its own "Never".
`formatDate('2026-12-22')`, a day with no time, is that day in every time zone. `formatBytes` counts in
1024s, or in 1000s with `{ base: 1000 }`.

**The check.** Pass the tables themselves, not loaders:

```ts
checkKitGuard({
	root,
	i18n: { base: en, locales: { 'zh-CN': zhCN }, folders: ['src/routes/login'], words: ['Example', 'GitHub'] },
});
```

It fails on a text a language lacks or has empty, on a translation that names a value the English does
not, and on English typed into a `.svelte` file in `folders`: text between tags, and attributes and props
a person reads. `<code>`, `<pre>`, `<kbd>` and anything marked `translate="no"` are left alone, and so are
the names in `words`. `values` lists values the product fills in every text. A file that has to wait is an
`allow` entry, `i18n:<file>`. Text in a `<script>` (a toast, a table's columns) is not seen: review holds that.

Pass `kit: { 'zh-TW': kitZhTW }` as well (since `web/v0.33.0`), and it also fails on each of the kit's
own texts that a language in `locales` still shows in English, so a kit release that adds a text is
noticed. A text the kit has in that language itself is not missing. `kit: {}` lists everything still to
translate; without `kit` these texts are not checked.

The guard (`web/v0.11.0`), entry `/guard`, is one test every product runs so the freeze rule
holds the same way everywhere. `checkKitGuard` reports a local copy of a component the installed
kit ships (a folder or file `src/lib/components/ui/<name>`) and a colour literal in a `.svelte`
file outside `src/lib/components/ui/` (hex, `rgb()`, `hsl()`, `oklch()` and the like, a
`color-mix()` of anything but `var(--token)`s, Tailwind palette classes such as `bg-red-500`), and
a form, or a button that starts something, under the list it acts on ("Page layout" above), and a
Settings page that is not a short, ordered list of named groups ("Settings pages" above), and a page
that sets its own width ("Page width" above), and an approval or a consent card on a page that does not
stand alone ("Approve pages" above), and an `ApprovalWho` without the level and the touches ("The level
and the touches" above), and a page that does not show its place ("Breadcrumbs" above), and a long page with no
list of its sections ("Long pages" above). For a product that passes its translations it also reports a
missing one ("Translation" above).
Comments, `href`, `id` and `for` values, Svelte blocks and HTML entities are not colours. The list
of kit components comes from the installed package, so taking a new kit tag needs no test edit.
Each exception names its reason; one that matches nothing is reported, so it gets removed. It
reads files, so it runs only in Node: under Vitest, in a file marked `// @vitest-environment node`.

```ts
// tests/kit-guard.test.ts (node --test or Vitest)
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkKitGuard, formatViolations } from '@more-than-code/product-kit-web/guard';
import { isBareRoute } from '../src/lib/bare-route.ts';

test('no local copies of kit components, no colour literals, page and Settings layout', () => {
	const violations = checkKitGuard({
		root: new URL('..', import.meta.url), // the folder that holds src/
		bareRoutes: isBareRoute, // the function the layout asks; needed once a page shows an approval or consent card
		topPages: ['/projects', '/people', '/signin'], // nothing is above these, so they show no breadcrumbs; `/` always is one
		allow: {
			'ui/command': 'not in the kit yet',
			'src/lib/components/GoogleLogo.svelte': "Google's brand colours",
			// One rule each; the plain path above allows colours only.
			'action-below-list:src/routes/members/+page.svelte': 'moves to the header (#12)',
			'settings-page:src/routes/settings/+page.svelte': 'groups come with #34',
			'page-width:src/lib/components/Landing.svelte': 'the public landing page has its own layout',
			'page-trail:src/routes/projects/[id]/+page.svelte': 'comes with #56',
			'long-page:src/routes/numbers/+page.svelte': 'the tiles of a dashboard',
		},
	});
	assert.deepEqual(violations, [], formatViolations(violations));
});
```

A product keeps its own rules beyond these (raw `<table>` or `<button>` in routes, runes only,
data through `$lib/api`) in its own test.

The UI package lists Svelte and SvelteKit (and, as components arrive, Tailwind, bits-ui and the
other UI libraries) as peer dependencies at the versions the products pin, so a product keeps one
copy of each. The tarball holds the built `dist` and runs no script on install, so the product
needs no `allowBuilds` entry for it. `web/v0.2.0` was only installable from git
(`github:more-than-code/product-kit#web/v0.2.0&path:/web`, which needs git and a build allowance);
move to the `web/v0.2.1` tarball, which has the same code.
Tailwind must also scan the package's components; add this to the product's `app.css`:

```css
@source "../node_modules/@more-than-code/product-kit-web";
```

Each product moves to a shared piece in its own repository, in its own PR, after the tag exists.

## Landing page frame (`site`)

What every landing page site shares around its own content: the header, the footer, the way back, the
navigation of its docs pages, the head tags, the video, the button for a visitors' chat and the Updated date. The order, the labels and the behaviour are the kit's; the look and
the words are the site's. The components are Svelte 5 with their own scoped CSS, so a site needs no
Tailwind. Everything works without JavaScript, and no component writes an inline style or script, so a strict
content security policy holds.

```bash
pnpm add -D https://github.com/more-than-code/product-kit/releases/download/site/v0.6.0/more-than-code-product-kit-site-0.6.0.tgz
```

The look is a few values on `body`, in the site's stylesheet. They usually point at the site's own tokens,
so dark mode follows by itself:

```css
body {
	--site-bg: var(--background);
	--site-fg: var(--foreground);
	--site-muted: var(--muted-foreground);
	--site-border: var(--border);
	--site-primary: var(--primary);
	--site-on-primary: var(--primary-foreground);
	--site-radius: 8px; /* 999px for round buttons */
	--site-width: 64rem; /* the page's own content width, its side space included */
}
```

| Also, when the default does not fit | Default |
|---|---|
| `--site-pad`, the space at the sides | `16px` |
| `--site-footer-bg` | `--site-bg` |
| `--site-header-font-size`, `--site-header-gap` | `1rem`, `8px` |
| `--site-button-weight`, `--site-menu-weight` | `600` |
| `--site-menu-border`, `--site-menu-divider` | none, `1px solid var(--site-border)` |
| `--site-accent`: the section being read in `DocsNav`, when the brand colour is too light for text (under 4.5:1 on the page) | `--site-primary` |
| `--site-video-radius`, `--site-chat-radius` | `12px` |
| `--site-play-place`, `--site-play-margin`: where the play sign sits on the cover (`place-self`, `margin`) | `center`, `0` |

The header and the footer go in the root layout, once:

```svelte
<SiteHeader
	name="Example"
	text="Example"
	links={[
		{ href: '/#how-it-works', label: 'How it works', icon: 'steps' },
		{ href: '/docs', label: 'Docs', icon: 'docs' }
	]}
	github={{ href: APP_REPO_URL, label: 'Example on GitHub' }}
	signIn={{ href: SIGN_IN_URL }}
>
	{#snippet logo()}<img src="/favicon.svg" alt="" width="32" height="32" />{/snippet}
</SiteHeader>
<main>{@render children()}</main>
<SiteFooter privacy="/privacy" terms="/terms" source={SITE_REPO_URL} email={SUPPORT_EMAIL} updated={data.updated} />
```

- **Header.** Leave out `text` when the picture holds the name, `github` when the product's repository is
  private, and `signIn` while the product takes no sign-ins. `shortText` replaces `text` below 360 px. The row
  scrolls away on a computer and stays at the top at 640 px and below, so set `scroll-padding-top` to 72px
  there when the page links to its own sections.
- **Icons.** Every page link has an `icon`, named by what it leads to: `docs` (docs or a guide), `steps` (how it
  works), `compare`, `skills`, `install` or `region` (using it in one country). Another kind of page gets its icon in
  the kit first. From 641 to 799 px the page links show words only. Sign in has no icon, because it is an action.
- **Languages.** Give `languages` (`id`, `label` and `href`, this page's own included) and `language`. A site
  that switches language in the browser leaves `href` out and gets the chosen `id` in `onlanguage`.
  `labels` holds the frame's few words in the page's language; each component has it.
- **Footer.** Docs and `/llms.txt` are there unless they are `null`. The order is fixed: Docs, `extra`, the guide for AI
  agents, Privacy, Terms, Site source, the email, and the date. `family` lists sister products under
  them. What is
  between the tags (a licence line, say) stands under the links.
- **Way back.** `<WayBack href="/docs" label="Docs" />`, right above the title of a page under another page.
  Not inside `DocsNav`.
- **Docs navigation.** `DocsNav` goes around every docs and guide page: see [Docs pages](#docs-pages).
- **Head tags.** Keep what every page shares in one place and wrap it once:
  `<SiteHead site={{ origin, name, image: '/og.png', imageAlt }} title="…" description="…" path="/docs" />`.
  The picture is a 1200x630 PNG. `alternates` lists the page in each language.
- **Updated date.** `siteUpdated(['src', 'static'], { repo })` from `@more-than-code/product-kit-site/updated`, in
  `+layout.server.js` or `vite.config.js`: the day of the last commit that changed those paths, in UTC. Cloudflare
  Pages clones one commit, so it fetches the rest from `repo`; when git gives no day, the build fails.

#### Docs pages

Every docs and guide page, however short, stands inside `DocsNav` (not privacy and terms).
From 1024 px it is a bar on the left that stays in view; below that, a row "On this page" under the header
that opens the same list. It replaces a list of sections of the page's own.

```svelte
<main class="page"><!-- as wide as the header: --site-width, with --site-pad at the sides, no space at the top -->
	<DocsNav
		sections={[{ id: 'start', label: 'Get started' }, { id: 'safety', label: 'Safety' }]}
		pages={[{ href: '/docs', label: 'Overview' }, { href: '/docs/security', label: 'Security' }]}
		path="/docs"
	>
		<h1>Docs</h1>
		<section id="start">…</section>
		<section id="safety">…</section>
	</DocsNav>
</main>
```

- `sections`: each `id` stands on the section or its heading. Short labels read best; a long one wraps.
- `pages` and `path` only where the site has more than one docs page in that language. The build fails when
  `path` is not one of them.
- No `<WayBack>` inside: the bar lists the docs pages on one level, so none is above another (needs `site-check/v0.3.1`).
- `labels`: `page`, `docs` and `more`, in the page's language.
- The space above the page's first line is the component's. The text is about 270 px narrower than the header
  from 1024 px on, so check rows and drawings that filled the whole width there.
- Below 1024 px the ids `on-this-page` and `on-this-page-closed` open and close the list, so Back closes it too.
  Nothing between `DocsNav` and the page may clip (`overflow: hidden`), or the bar scrolls away.
- When a page scrolls inside `body` (`overflow-x: hidden` on both `html` and `body`), set the header's
  `scroll-padding-top` on `body` too.
- Lightning CSS may warn that it does not know `target-current`; it keeps the rule.

The section being read is marked by a small script (since `site/v0.3.0`). A site that runs Svelte in the browser
has it by itself. A site that ships no JavaScript serves it as a file and names it:

```js
// src/routes/docs-nav.js/+server.js
import { docsNavScript } from '@more-than-code/product-kit-site/docs-nav';

export const prerender = true;
export const GET = () => docsNavScript();
```

```svelte
<DocsNav script="/docs-nav.js" …>
```

```js
// site-check.config.mjs: `prune` then keeps the file, and the check wants it on every docs page
scripts: [{ tag: '<script src="/docs-nav.js" defer=""></script>', pages: ['docs.html', 'docs/security.html'] }]
```

A content security policy needs `script-src 'self'`. Without the script, or with JavaScript switched off, all the
links and the phone's list still work; Chrome and Edge then mark the section by CSS alone, Safari and Firefox mark
none. At the page's end, where the last sections can't come up to the top, the script marks the one chosen last,
or the page's last one when no section down there was chosen.

#### Video

The video is a cover that opens a small page of the site in a frame, whose `<video>` plays at once with the
browser's own controls. Nothing of the film loads before that:

```svelte
<PitchVideo player="/video/player" cover="/video/cover.webp" title="Example in one minute" length="1:00" words={['…']} />
```

```js
// src/routes/video/player/+server.js
import { playerPage } from '@more-than-code/product-kit-site/player';

export const prerender = true;
export const GET = () =>
	playerPage({
		film: '/video/pitch.mp4',
		cover: '/video/cover.webp',
		title: 'Example in one minute',
		tracks: [{ src: '/video/pitch.vtt', lang: 'en', label: 'English' }]
	});
```

A site whose `_headers` forbid frames must allow this one. `site-check` says which line is missing:

```
/video/player
  ! X-Frame-Options
  ! Content-Security-Policy
  X-Frame-Options: SAMEORIGIN
  Content-Security-Policy: frame-ancestors 'self'
```

A policy that limits styles needs `style-src` with `PLAYER_STYLE_HASH` (from the same module) on that path,
and one that limits frames needs `frame-src 'self'` on the pages. In a browser with JavaScript switched off
the frame loads with the page, and the film waits for a second press.

`site-check` checks all of this on the built pages ([Checking the frame](#checking-the-frame)).

**Counting plays.** A site that [counts visits](#counting-visits) can also count how many visitors play the film and
how much of it they watch, in its own GoatCounter (since `site/v0.6.0`). It serves a small script and names it on the
player's page:

```js
// src/routes/video-count.js/+server.js
import { videoCountScript } from '@more-than-code/product-kit-site/player';

export const prerender = true;
export const GET = () => videoCountScript();
```

```js
// src/routes/video/player/+server.js
playerPage({ …, script: '/video-count.js' });
```

```js
// site-check.config.mjs: the check then allows the script on the player's page only, and wants it there
scripts: [{ tag: '<script src="/video-count.js" defer=""></script>', pages: ['video/player.html'] }]
```

- GoatCounter gets up to seven events: `video-play` when the film starts, `video-3s`, `video-10s`, `video-20s`, `video-30s`
  and `video-45s` when the visitor has watched that many seconds of it, and `video-end` when they have watched all but
  the last second. A part skipped, a pause and a part seen twice add nothing, so who jumps to the end is not counted there.
- The figures are people, not plays: GoatCounter counts each event once per visitor in about 8 hours. It keeps no
  number with an event, so there is no average watch time. The steps show where people stop.
- GoatCounter's dashboard adds events to the total of page visits, unless its settings leave events out.
- A policy that limits scripts needs `script-src 'self'` on the player's path. With `frame` set, `site-check` says
  when it is missing (since `site-check/v0.5.0`).
- The film plays the same with JavaScript switched off or GoatCounter blocked; nothing is counted then. Nor is a
  visitor who opened the site with `#toggle-goatcounter`.

#### Visitors' chat

A button in the bottom corner that opens a chat with the product's agent (since `site/v0.5.0`). The kit has the
button, the panel, its title and Close; the conversation is a page of the product's own server, shown in a frame.
Put it once in the root layout, after the footer:

```svelte
<SiteFooter … />
<SiteChat page="https://ask.example.com/ask?lang=en" title="Ask about Example" script="/site-chat.js" />
```

- `page` is on another origin than the site, best on a host under the site's own domain, so that the chat's cookie is
  no third-party cookie. What the chat's page has to know (the language, a site that is always dark) goes in its query.
- `labels`: `open` ("Ask a question"), `enlarge` ("Enlarge", the size button's name), `close` and `wait` ("Opening the
  chat…"), in the page's language.
- The browser opens and closes the panel: with Close, Escape, or a press on the page beside it. The conversation and a
  half-typed question are still there when it opens again. Another page of the site starts a new frame, so a chat that
  goes on from page to page reads its conversation back from its server.
- The chat's server is asked for nothing until the button is pressed. In a browser with JavaScript switched off the
  button is hidden, but the frame loads with the page: loading the chat's page must set no cookie and call no model.
- The chat's page may run scripts, send forms and open links in a new tab. It can't move the visitor's tab, use the
  camera or location, or learn which page the visitor reads. `microphone` lets it, and no page of another origin, ask for
  the microphone, for [dictation](#dictation) (from `site/v0.7.0`). It is off by default; it needs the script below, and
  the site's privacy page has to say it first. A `Permissions-Policy` header of the site must then allow it:
  `microphone=(self "https://ask.example.com")`.
- The chat's page sets a background of its own: "Opening the chat…" stays under the frame and shows through a page
  that has none.
- When the chat's server is down, the frame shows the browser's own error. The contact email stays in the footer.

**The script.** The frame and the site are two origins, so what follows needs a small script on the site. A site that runs
Svelte in the browser has it by itself. A site that ships no JavaScript serves it as a file, names it in `script` as
above, and lists it for the check. It gives the visitor:

- **Escape** closes the panel while they type in the chat. A key pressed inside a frame never reaches the site.
- **A larger chat** (from `site/v0.7.0`). A button beside Close, which a screen reader hears as pressed or not, makes the
  panel a pane of 26rem at the side of the page, from 1200 px. The page makes room with a padding on `body`, both can be
  used, and a press on the page leaves it open. From 641 to 1199 px it is a larger box over the page. A phone has no such
  button: the chat fills the screen. The frame is never loaded again, so a reply or a take of dictation goes on.
- **Links that change the page** (from `site/v0.7.0`, and `web/v0.94.0` in the chat). A link in the chat to a page of this
  site opens in the same tab, and the chat opens again there at its size; it reads its conversation back from its server.
  The larger box becomes small, and on a phone the chat closes, so that the visitor sees the page. The tab remembers
  whether the chat was open, and its size, in `sessionStorage`.

**What the two may say to each other.** The chat's page is not trusted, although it is the product's own. Each side takes a
word only from the other's window and origin (`page` here, `closeTo` in `Chat`), and sends its own to that origin alone:

| From | Word | Effect |
|---|---|---|
| chat | `kit-site-chat:close` | closes the panel |
| chat | `kit-site-chat:hello` | the site answers `kit-site-chat:here`; it says that by itself too when its script loads after the panel was opened, and the chat then says hello again |
| chat | `{ type: "kit-site-chat:go", href }` | shows `href` in this tab, only when it is a whole address on the site's own origin and protocol, the panel is open, and the visitor has just pressed something |
| site | `kit-site-chat:here` | links to the site no longer open a new tab, and the microphone may show |
| site | `kit-site-chat:closed` | lets go of the microphone |

An older version on either side leaves the other's new words unanswered: links open in a new tab, as before.

```js
// src/routes/site-chat.js/+server.js
import { siteChatScript } from '@more-than-code/product-kit-site/chat';

export const prerender = true;
export const GET = () => siteChatScript();
```

```js
// site-check.config.mjs
chat: 'https://ask.example.com/ask', // the one address a frame may load from another site (site-check/v0.4.0)
scripts: [{ tag: '<script src="/site-chat.js" defer=""></script>' }]
```

Without the script the panel stays small, a link opens in a new tab, there is no microphone, and Escape closes only
while the focus is on the panel's bar.

**Headers.** A site whose content security policy limits frames adds the chat's address to `frame-src`; `site-check`
says when it is missing. The chat's page sends `Content-Security-Policy: frame-ancestors https://example.com` with the
site's origin, on that page only, and no `X-Frame-Options`, so no other site can show it.

## Landing page check (`site-check`)

One test for the built pages of a landing page site, run in the site's own repository after its build
and with its other gates, before anything goes live. It reads the build folder the way Cloudflare Pages
serves it (`/docs` is `docs.html`, `_redirects` count) and never opens the network or the live site.

It fails when:

- **Scripts**: a page carries a script the settings do not list, in a tag, an `on…` attribute or a
  `javascript:` link, a listed one is changed, missing or there twice, a built `.svg` carries one, or a
  JavaScript file is built that no page should load.
- **Addresses**: a page or file names an address outside the site that is not in `urls`, or a page loads
  anything (picture, style, font, frame, video) from another site, but for the frame named in `chat`. An approved address may be linked
  to, never loaded from; the only things from outside a page can load are a listed script and the visitors' chat. An address in a
  stylesheet's comment does not count.
- **Unread**: a tag or a style it cannot read for certain, such as an odd quote, a comment with no end or a
  tag inside a `<title>`. Write it the plain way.
- **Links**: a link, picture or `#section` on a page, a file a style loads, a redirect, or one of the site's own addresses in a
  `.txt` file leads to nothing that is built. The 404 page's addresses must start with `/`, because it
  answers at any depth.
- **Link previews**: a page lacks one title, description, canonical link to itself, or its Open Graph and
  X tags, or the preview picture is not a 1200x630 PNG on the site.
- **Crawler files**: `404.html`, `robots.txt`, `sitemap.xml` or `llms.txt` is missing, `robots.txt` does
  not name the sitemap or closes the site, or the sitemap and the built pages differ. A page with a
  `noindex` robots tag is not a page here: it needs no preview and stays out of the sitemap.

Install the release's tarball (its hash lands in the site's lockfile), so the build needs no download of
its own:

```bash
pnpm add -D https://github.com/more-than-code/product-kit/releases/download/site-check/v0.5.0/more-than-code-product-kit-site-check-0.5.0.tgz
```

The settings are `site-check.config.mjs` at the site's root:

```js
/** @type {import('@more-than-code/product-kit-site-check').Settings} */
export default {
	origin: 'https://example.com',
	scripts: [
		// The whole tag, as built. On every page unless `pages` names files.
		{ tag: '<script async src="https://count.example.net/count.js" integrity="sha384-…" crossorigin="anonymous"></script>' },
		{ tag: '<script src="/search.js" defer=""></script>', pages: ['skills.html'] }
	],
	// Each allows the address and everything below it. A RegExp must match the whole address.
	urls: ['https://app.example.com', 'https://github.com/more-than-code']
};
```

- `javascript: 'sveltekit'` for a site whose pages start SvelteKit in the browser. The
  default, `'none'`, is for pages that ship no JavaScript but `scripts`.
- An inline script is listed by its hash: `{ inline: 'sha256-…' }`. The failure prints the hash to copy;
  read the script before you do.
- `llms: false` when the site has no `llms.txt`.

```json
"scripts": {
	"build": "vite build && site-check prune",
	"guard": "site-check && node --test tests/guard.build.mjs"
}
```

- `site-check prune` deletes what SvelteKit builds for the browser and a site with no JavaScript never
  loads (`.js` files that `scripts` does not name, `__data.json`, `version.json`). It refuses a site with
  `javascript: 'sveltekit'`.
- `--dir` (default `build`) and `--config` (default `site-check.config.mjs`) pick another folder or
  settings file, such as a build with a flag on.
- `checkSite(dir, settings)` from the package returns `{ problems, pages }`, for a site that checks
  several builds in its own test.
- It exits 0 only after it checked a built site and found nothing. Settings are part of the gate: review a
  new `urls` or `scripts` entry as you would code.
- What one site promises (its wording, pictures, languages, other `_headers`) stays in that site's own
  tests.

### Checking the frame

A site that uses the [`site` package](#landing-page-frame-site) says what its frame holds (since
`site-check/v0.3.0`), and the check reads it on every built page:

```js
frame: {
	name: 'Example', // the brand, and og:site_name
	links: [{ label: 'How it works', href: '/#how-it-works' }, { label: 'Docs', href: '/docs' }],
	// Pages in another language, by their <html lang>.
	languages: { 'zh-CN': { home: '/zh-cn', links: [{ label: '安装指南', href: '/zh-cn/install' }] } },
	github: 'https://github.com/more-than-code/example', // the product's public repository
	signIn: 'https://app.example.com/login',
	email: 'support@example.com',
	source: 'https://github.com/more-than-code/example-site', // this site's own repository
	sections: ['value', 'how-it-works', 'start'] // the home page's sections, in the ranking table's order
}
```

It also fails when:

- **Left out**: a page shows GitHub, Sign in or Site source and the setting is not there, or the other way
  round. Docs, Privacy and Terms must be in the footer when those pages are built.
- **Way back**: a page whose address has a parent (`/docs/security`) does not lead back to it, once, above its
  title. When no parent is built (`/guides/worker` with no `/guides`), any other page of the site will do.
  A page inside `DocsNav` needs none (since `site-check/v0.3.1`); one it still has must lead to the right page.
- **Video**: the player page has no video, or a header in `_headers` or a policy in the page itself (SvelteKit's
  `kit.csp`) stops it: a browser then shows an empty frame and says nothing on the page. The message names
  what to change. The same goes for the site's own script on the player page (since `site-check/v0.5.0`): the film
  would play and never be counted.

A `<section>` counts by its `id`, or its `aria-labelledby` when it has none; one with neither is left out.
`404.html` may go without the frame, but a frame it has must be right.

### Checking the visitors' chat

`chat: 'https://ask.example.com/ask'` allows the frame of [`SiteChat`](#visitors-chat), and nothing else, to load that
address or one below it from another site (since `site-check/v0.4.0`). It works with or without `frame`. On each page with the button
the check wants the button, Close, the plain link and the frame together, the frame loaded only when asked for and with
the limits `SiteChat` writes, and no content security policy (in `_headers` or in the page) that keeps it out. The frame's `allow` is empty, or `microphone` alone (since `site-check/v0.6.0`).

### Counting visits

Landing pages count page visits with [GoatCounter](https://www.goatcounter.com), one site code per
product (since `site-check/v0.2.0`). Add the code to the settings and `count` to the build, after `prune` where the
site has it:

```js
goatcounter: 'example', // counted at https://example.goatcounter.com
```

```json
"build": "vite build && site-check prune && site-check count"
```

- `count` puts GoatCounter's script on every page and `404.html`, pinned to one version by its hash; the
  browser refuses any other file. Remove a script tag the site added by hand, and its entry in `scripts`.
- With `goatcounter` set, `site-check` fails when a page lacks the script, or when a content security policy
  (a page's own, or `/*` in `_headers`) would stop it. Such a policy needs `https://gc.zgo.at` in `script-src` and
  `https://example.goatcounter.com` in `connect-src`.
- A site with `javascript: 'sveltekit'` also needs `<body data-sveltekit-reload>` in `src/app.html`. GoatCounter
  counts a page when it loads, and SvelteKit's links otherwise change the page without loading one.
- It counts page visits: the page's path is its name in GoatCounter on every site. The only events are those of the
  [video](#video), where a site turns them on.
- Name GoatCounter in the site's privacy policy. The browser sends the page's address with its query, its title,
  the referring site and the screen size. GoatCounter works out the browser, system and country, and by default the
  region for visitors in the US, Russia and China. It sets no cookie. What a site collects is set in its GoatCounter
  settings.
- A site that counts plays of its video says that too. For each event the browser sends its fixed name, such as
  `video-10s`, with the screen size and the query of the page's address. No cookie and no visitor id is set. Text to
  start from: "We count how many visitors play our video and roughly how much of it they watch, with GoatCounter and
  without cookies."
- Do not write that GoatCounter never stores the IP address, although its own help pages say so. It holds the IP
  address and the browser's name string in memory for less than a day after the last visit: up to 8 hours to tell
  visitors apart, and up to about 18 to limit requests. When its server shuts down it saves the first of these to
  its database, and deletes them from there at the next start (checked in its v2.7.0 source: `memstore.go`,
  `handlers/mw.go`, and the cleanup defaults of `go-limiter` v1.1.0).
- `localhost` is not counted, preview addresses are. To leave out your own visits, open the site once with
  `#toggle-goatcounter` at the end of its address, in each browser.

## CI path gates (`actions/path-gates`)

A required CI job keeps one name and always reports one result, but skips its checks when the
change cannot affect them. The job's first step after a full-history
checkout runs the action; every later step runs only when it says so:

```yaml
steps:
  - uses: actions/checkout@v4
    with:
      fetch-depth: 0
  - id: gate
    uses: more-than-code/product-kit/actions/path-gates@<full commit SHA> # actions/path-gates/vX.Y.Z
    with:
      check: server        # this job's name in the map's skip lists
  - run: go test ./...
    if: steps.gate.outputs.run == 'true'
```

`base` empty on a pull request means its target branch; empty on any other event runs every check.
Leave it empty on pull requests: `github.event.before` is set there too from the second push on, and
would check only that push instead of the whole pull request. To gate a push, write
`base: ${{ github.event_name == 'push' && github.event.before || '' }}`.
A `pull_request_target` workflow must use the pinned action, never a copy from the PR's tree.

The map, `.github/path-gates.json`, lists groups (this repository's own map is an example):

```json
{ "groups": [
  { "name": "server", "paths": ["server/**"], "except": ["server/CHANGELOG.md"], "skip": ["web"] },
  { "name": "docs", "paths": ["docs/**", "*.md"], "skip": ["server", "web"] },
  { "name": "ci", "paths": [".github/**", ".gitignore"], "skip": [] }
] }
```

- `paths` and `except`: globs from the repository root (`*` within one segment, `**` across). A
  file another check reads (a changelog a web test parses, a route folder an API test lists) goes in
  `except` and in a group of its own that skips less.
- `json` (optional): `{"file.json": [["key", "prefix*"]]}`; the file is in the group only when
  every difference lies under a listed key path.
- `skip`: the checks the group may skip, never the ones it runs, so a new check runs by default.
  A group may skip a check only if that check reads none of its files.
- A check is skipped only when every changed file is in a group that may skip it. A file in no
  group, an empty diff, a missing base or map, or any error runs every check. The map is read from
  the base, so a change to it takes effect after it merges.
- `checks` (optional, top level): every check name. With it, a `skip` that names anything else
  fails the coverage test.
- Keep one group that skips nothing for the workflows, the map and `.gitignore`, and run the
  coverage test in CI: `with: { coverage: 'true' }` fails when a tracked file is in no group, is in
  groups with different `skip` lists (from `actions/path-gates/v0.2.0`), or a glob matches no
  tracked file.
- Locally, `node <path to the action>/index.mjs [base] [map]` (base `origin/dev`) prints which
  checks the branch may skip, counting uncommitted and untracked files. The map comes from the base.

### Running the gates before a merge into `dev`

Where CI runs only on release PRs, the same file runs the selected checks on a machine (from the
release after `actions/path-gates/v0.2.0`). The map also says how to run each check:

```json
{
  "checks": ["server", "web"],
  "commands": {
    "server": ["cd server && go vet ./...", "cd server && go test ./..."],
    "web": "cd web && pnpm install --frozen-lockfile && pnpm check && pnpm test"
  },
  "groups": [ ... ]
}
```

A product's AGENTS.md then needs only this, which takes the version its workflows pin:

```bash
git fetch origin dev && git merge origin/dev
pin=$(grep -rhoE 'actions/path-gates@[0-9a-f]{40}' .github/workflows | head -n1 | cut -d@ -f2)
gates=$(cd "$(mktemp -d)" && pwd -P)/path-gates.mjs
curl -fsSL "https://raw.githubusercontent.com/more-than-code/product-kit/$pin/actions/path-gates/index.mjs" -o "$gates"
node "$gates" run          # exit 0 only if every selected check passed
```

- `run` refuses a branch without the latest `origin/dev`, checks the map's coverage, picks the
  checks with the map from `origin/dev`, runs them in the order of `checks`, stops at the first
  failure and prints a table for the PR. No table means nothing ran, whatever the exit code: up to
  `actions/path-gates/v0.3.0` it did nothing and exited 0 when its path went through a symlink, as
  macOS's temp folder does, which is why the recipe has `pwd -P`.
- Each command runs from the repository root in its own `bash -eo pipefail`, so `cd` does not carry
  over to the next one. Put a long command in a script. Databases and other needs come from the
  environment; a command must fail, not skip, without them.
- With `commands`, the coverage check fails when a check has none. A check in no group's `skip`
  always runs.
- The commands come from the branch. When one differs from `origin/dev` (changed, added or removed),
  `run` prints both versions, runs nothing and exits 1. Read the difference, then add
  `--accept-commands`; the table marks each accepted command. A product's first map with `commands`
  needs it once.

## Contributing

Pull requests go into `dev`. See [AGENTS.md](AGENTS.md) for the gates and the change workflow,
and [CONTRIBUTING.md](CONTRIBUTING.md) for the licence and DCO sign-off.

## License

Apache License 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE). The packages are public and
permissively licensed so that every product can use them, whatever its own licence.
