# github.com/more-than-code/product-kit/server release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move.
`server/llm` is its own module with its own notes (`llm/CHANGELOG.md`).

## v0.87.0 — 2026-12-31

- `storage`: `Bucket.Info` answers a stored file's size and content type without downloading it, and `ErrNotFound` when it is not there: to check what a signed upload left, or that a file exists. It works for a bucket of `New` and one of `NewS3`.
- Not breaking: additions only. No new dependency, and no new right for the role or the access key.

## v0.86.0 — 2026-12-30

- `storage`: `NewS3(S3Config)` opens a bucket of a storage with the S3 API, such as Cloudflare R2 or AWS S3, and gives the same `Bucket` as `New`, with the same calls and errors (README, "Files in S3 storage"). It signs with AWS Signature Version 4 on the standard library.
- `storage`: `Bucket.SignUpload` gives a link with which a browser uploads one file straight into an S3 bucket. Size, content type and end time are signed, and a taken key is not replaced unless `Overwrite`. A `Bucket` of `New` answers `ErrNoUpload`.
- Not breaking: additions only. Nothing changes for a `Bucket` of `New`. No new dependency.

## v0.85.0 — 2026-12-30

- `oauth/connect`: `Config.Lock` seals and opens the stored token in the product's own way, for a product whose key stays in a key service and not on its server. `Lock` is two methods, `Seal` and `Open`, each with a context. When the lock does not answer, `Start`, `Callback`, `Status` and `Token` return the new `ErrLock`: the connection did not change and does not read as ended. A `Box` beside a `Lock` opens what it sealed before, for the change-over (README, "`oauth/connect`").
- `oauth/connect`: `Service.Reseal` gives a stored connection's token sealed anew, under the `Lock` or the first key of the `Box`, so that an old key can be removed without connecting again.
- `oauth/connect/connecttest`: `RunLock`, the contract suite for a product's `Lock`.
- Not breaking: additions only. With a `Box` and no `Lock` nothing changes, and `ErrLock` never comes. No new dependency.

## v0.84.1 — 2026-12-29

- `guardrail`: an off-topic message in Traditional Chinese is no longer refused in the default language at times. When the topic check says no without a known language tag, or with another one for the same language (`zh-TW`, `pt` for `pt-BR`), the line is now found all the same. For a message in Chinese its own characters decide, also between Simplified and Traditional.
- Not breaking: a fix. Which messages are refused does not change, nor do the texts that the models get.

## v0.84.0 — 2026-12-29

- `guardrail`: `Guard.SetLimits` changes a chat's limits while the server runs: the day's amount and the part kept for trusted people, one person's day and 30 days, the messages a day and the replies at once. They count from the next message on, a running reply finishes under the ones it started with, and what was spent and counted stays. `Guard.Limits` returns the ones in use (README, "Guardrails for a chat").
- Not breaking: additions only. Without a call of `SetLimits` the values in `Rules` hold, as before.

## v0.83.0 — 2026-12-29

- `guardrail`: `Rules.Refusals` holds the refusal line in other languages, by language tag (`"zh-Hans"`). A person gets the one in the language of their message, from the topic check and from the model that writes the replies, and `Rules.Refusal` in any other language (README, "Guardrails for a chat"). Without `Refusals`, every refusal is the one line, as before.
- `guardrail`: a plain question that leaves out the product's name, such as "Do I need a server?", is no longer refused for that. The topic check and the model that writes the replies are told that people ask on the product's own page, and the check says yes when it is not sure. It refuses what is clearly about something else, as before.
- `guardrailtest`: `CheckQuestions` asks a product's real topic check about questions of its own, and fails for each one it judges wrong. It needs a key and costs one small model call for each question.
- Not breaking: additions, and new wording for both models. A chat may answer a question near the edge of its topics that it refused before: run `CheckQuestions` with your own topics before you deploy. No new dependency.

## v0.82.0 — 2026-12-29

- `settings`: a new package for the server's own settings that its owner may change on a page (README, "Server settings"). A value saved on the page wins over the environment variable, and the variable over the default; one setting can let the server win, or be changed on the server only. `Save` checks everything and saves all or nothing, and the new values are in use without a restart. A variable that can't be used stops the start with its name, never its value. `settingstest` has the contract suite for a product's table, and an in-memory one.
- Not breaking: a new package, no new dependency.

## v0.81.0 — 2026-12-29

- `visitorchat`: `GET {path}/conversation` has a new field `running`, `{"turn_id", "text"}`, while the answer to that question is still being written, so that the site's next page can wait for it. A question asked again is no longer also among the messages meanwhile.
- Not breaking: the field is missing when nothing is being written.

## v0.80.0 — 2026-12-29

- `guardrail`: a `Budget` is one day's amount that several chats share (`Config.Budget`, also in `visitorchat.Config`). A call in any of them counts against it, also while it runs. `Set` changes the amount while the server runs, and `Today` reads the amount and what is spent, for a settings page. `Spend.Day` is optional beside it. A chat with neither is still refused at the start.
- `guardrail`, `visitorchat`: the message counts are optional. `Rules.MessagesPerDay`, `Rules.MessagesPerConversation`, `Config.PerAddress` and `PageConfig.StartsPerAddress` may be 0, which is no count; until now `New` refused that. A chat that sets them keeps them.
- `usage/price`: `ParseUSD` reads an amount in US dollars that a person set, such as "5" or "2.50", as micro-USD, and refuses anything unclear.
- `visitorchat`: an address at `PerAddress` gets the code `chat_network_limit` (`CodeNetwork`), still with 429 and the time. It was `chat_limit`, the same as a full conversation. A page with a sentence of its own for `chat_limit` should add one for the new code; the web package goes by the status, and `web/v0.93.0` has words for it.
- `guardrailtest`: a harness without message counts skips the check of them, and one without `Spend.Day` works with a `Budget`.
- Not breaking: additions, and one new code. Every chat that starts today starts with the same limits. No new dependency.

## v0.79.0 — 2026-12-29

- `storage`: a product can give `Config.Email` and `Config.Password`, an account of the Supabase project whose role is `Config.Role`, instead of a long-lived `Token` (README, "Files in Supabase Storage"). The package signs in at the first call and renews the token before it ends; calls that come at once share one sign-in, and a failed one is not tried again for 30 seconds, or 5 when there was no answer. `ErrSignIn` is a refused account, and `ErrRole` one whose token is for another role.
- `storage`: `Bucket.Check` asks for the bucket itself, for a settings form or right after the setup.
- Not breaking: additions only, no new dependency. A fixed `Token` works as before.

## v0.78.0 — 2026-12-29

- `feedback`: `CheckCopy` checks the small JPEG copy of a report's picture that a product keeps to show the person what they sent (README, "server/feedback"). It takes any shape up to the bytes and pixels given, reads type and size from the bytes, takes the metadata out and decodes nothing. The web package's `copyPicture` makes such a copy.
- Not breaking: additions only, no new dependency.

## v0.77.0 — 2026-12-29

- `visitorchat`: a page can show its conversation again after a reload or on the site's next page. `GET {path}/conversation` answers the messages so far, only to the browser that holds the conversation's cookie, and only while the conversation lives.
- `visitorchat`: `Config.Keep` takes a `Keeper`, which hands the product each ended conversation for its own store (README, "Keeping conversations"). Off unless the product makes one and switches it on. Private details are taken out first, the conversation gets an id that leads back to nobody, and it arrives at a random time within 6 hours. Nothing is kept unless the page said with the start and with every message that it shows the notice (`"keep": true`); `POST {path}/forget` is the visitor's "Don't keep this chat".
- `visitorchat/chatsummary`: a new package that sums up what visitors asked, with one model call and no tools. Its items are checked and counted by the program, because the model read what strangers wrote.
- `privatetext`: a new package that takes keys, email addresses, web addresses, IP addresses, long numbers and home folders out of text before it is stored. It does not find a person's name in a sentence.
- `guardrail`: `Redact` cleans a text outside a turn as a `Guard` cleans a message.
- Not breaking: additions only, no new dependency. A chat without a `Keeper` answers its routes as before, and has the two new ones.

## v0.76.0 — 2026-12-28

- `visitorchat`: a new package that runs an agent chat for people who are not signed in, on top of `guardrail` (README, "A chat for visitors of a website"). `NewPage` has the routes that start a conversation after a human check, answer a message as a stream and stop an answer, keeps the conversations behind a `__Host-` cookie, counts starts and messages by address, and keeps a budget for the day. `Page.Framed` lets one website, and no other, show the chat's page in a frame. `New` is the same chat for a conversation that the product keeps itself, with tools. Settings that would leave the chat open are refused at the start.
- Conversations are in one server's memory, and so is the day's budget unless the product gives a store: for a product that runs one copy of its server.
- Not breaking: a new package, no new dependency.

## v0.75.0 — 2026-12-28

- `guardrail`: a turn that the person did not type, in which the agent says what became of an action they decided on (README, "A follow-up"). `Turn.FollowUp` takes the program's fixed result word and any free text; the kit writes the note, with the word as the program's own and the text cleaned, cut and marked as data. The turn passes the same limits, spend caps and topic check as a message. `Guard.Note` makes the same note for the next message, such as after Cancel, and `RoleNote` keeps a stored one whole in the history.
- `guardrailtest`: `Harness.FollowUp`, optional, checks a product's own follow-up route.
- Not breaking: additions only, no new dependency. A chat without follow-ups sends its models what it did.

## v0.74.0 — 2026-12-28

- Breaking: `org`: an account refuses everybody but its person. Ask the new `Facts.Join`, with the organization locked, before every way into an organization; `Facts.SetRole` answers `ErrPersonal` for every change of a role in an account. `orgtest.Run` fails until `Harness.Join` refuses an account. The kit removes nobody: before moving to this version, turn each account that has other people into an organization (`Converter`, below), or remove the people.
- `project`: a new package for who may open a project inside an organization (README, "Projects: who can open one"). `Person.Access` answers a person's role (`admin`, `member`, `viewer`) and whether it is their own, their organization role's or the project's visibility's (`private`, `org_view`, `org_work`). `Facts` and `Store` add, change and remove people, set the visibility, and accept an invitation into the organization and the project in one step. `project/projecttest` has an in-memory store and the contract suite.
- `org`: `Converter` turns a person's account into an ordinary organization where it stands, and gives them a new, empty account (README, "Turning an account into an organization"). `ConvertStore` is the product's storage for it, checked by `orgtest.RunConvert`. New refusal code `not_personal_org`.
- `orgtest`: the optional `Harness.Before` writes a member into an account directly, and the suite then checks people who were there before: they can go, and cannot take the account over.
- Nothing else breaks: `project` and `Converter` are additions. No new dependency.

## v0.73.0 — 2026-12-27

- Comments, examples and test data name no product. No code changed.
- `profile`: a new package that checks what people give about themselves (README, "A person's profile"). `Name` answers a typed name as it is stored: trimmed, 1 to 100 characters on one line, without control, direction or hidden characters (the two joiners that some languages and emoji need are fine). `CheckPicture` takes a still, square PNG, JPEG or WebP of at most 256 KiB and 512 pixels a side, reads its type from the bytes, and takes out its metadata.
- Not breaking: a new package, no new dependency. `feedback` cleans its pictures with the same code as before, which moved to an internal package.

## v0.72.0 — 2026-12-27

- `uploadlink`: a new package with which an agent sends files to a product through a temporary link (README, "Upload links for agents"). `Links.Make` answers the link for the product's own tool, and `Links` is the handler that takes the files. The link is sealed, so there is no table; it takes many files, for 15 minutes unless the product asks for more and an hour at most, and its secret travels in the `Authorization` header. For every file the kit asks the product's `Allowed`, limits size, time and number, and gives `Take` the file with its SHA-256.
- `uploadlink/uploadlinktest`: `Send` is a pretend sender for a product's own tests.
- Not breaking: a new package, no new dependency, and nothing else changes.

## v0.71.0 — 2026-12-27

- `humancheck`: `ErrSecretKey`, which `errors.Is` finds in `Check`'s error when Cloudflare does not know the secret key (README, "Check a key before it is saved"). A product can then tell a wrong key from an outage without reading the text.
- Not breaking: `Check` answers as before. The text of this one error is new, and still ends in Cloudflare's code (`invalid-input-secret`). No new dependency.

## v0.70.0 — 2026-12-27

- `mail`: one look for all of a product's mails (README, "Branded mails"). `NewLayout` takes the product's `Brand` (name, logo, light and dark colours, site, support address) and refuses colours that do not read. `Layout.Message` takes a mail's `Content` (title, text, rows with a level, a button, a quiet box, a reason and an opt-out link) and returns a `Message` with both the HTML and the plain text, every value escaped. The layout's own words are in English, Simplified and Traditional Chinese.
- Not breaking: additions only, and a `Message` written by hand goes out as before. No new dependency.

## v0.69.0 — 2026-12-27

- `guardrail`: a new package that puts an in-app agent chat under rules (README, "Guardrails for a chat"). `Guard.Run` takes the place of `agent.Run` and checks, in one order: the message's length and count, one reply at a time, the spend caps before every model call, secrets in known shapes, the length of the history, the topic (a small model call that reads the same history as the model, always for visitors), only the listed tools up to a number of calls, and each tool result cut, cleaned and marked as data. It records each call's cost, so the product must not call `RecordTurn` for these turns. `New` returns an error when a rule is missing.
- `guardrail/guardrailtest`: `Run` checks a product's own chat route against its rules with a stand-in model.
- Not breaking: a new package, no new dependency, and nothing else changes.

## v0.68.0 — 2026-12-27

- `account`: the reset mail (`MailReset`) says in `Mail.Ways` how the account signs in, as the mail to the owner of a taken address does (README, "The reset mail"). The product can then write "This account has no password yet. You sign in with Google." to a person who never had one. `Ways` is nil when it could not be read, and the mail goes out all the same.
- Not breaking: no signature, `Store` method or table changes, and a mail text that ignores `Ways` stays as it is. A product that takes any mail with `Ways` for one without a link must look at `Kind` instead. No new dependency.

## v0.67.0 — 2026-12-26

- `account`: a person who signs in with Google, GitHub or Apple and has no password can add another, unused address with a password as one more way in (README, "A second address, with a password"). `AddEmailSignIn` asks, `InspectEmailSignIn` and `ConfirmEmailSignIn` are for the page the link opens. The account's own address stays, and product mail with it. New `MailAddEmail` and `MailAddressTaken`, `ErrHasPassword`, `EmailProvider`, and `Methods.AddedEmail` (`added_email`).
- `account`: an added address signs in, resets the password, and counts as taken for sign-up, a change of address and an outside sign-in. Each of these asks the store one more question, `UserByIdentity`. An `Identity` with the provider `email` is refused.
- `accounttest.Fixture.EmailSignIn`: set it when the product calls `AddEmailSignIn`, to check that its store takes the provider `email`.
- Not breaking: additions only, and no `Store` method changes. A product that does not call `AddEmailSignIn` behaves as before. To use it, a table that allows only some providers must allow `email`. No new dependency.

## v0.66.0 — 2026-12-26

- `approval`: a person can choose, for each connected app and each area of the product, what it may save without asking (README, "A choice for each connected app"). `Gate.Area` names each edit tool's area, `Choices` is what the person chose for one connection, `ParseChoices` and `Choices.Set` read it from the connect screen and Settings and refuse an area that was not offered, and `Gate.DecideFor` decides a call with it. Every delete waits there, whatever was chosen.
- `approval`: `Gate.Always`, the tools that wait whatever the person chose, with the reason. `Decide` honours it too. `Gate.Check` also reports an `Always` tool that is not gated or has no reason and, once `Area` is used, an edit tool without an area.
- Not breaking: additions only. A gate without `Area` and `Always` decides and checks as before. No new dependency.

## v0.65.1 — 2026-12-26

- `signin/github`: GitHub now asks which account to use at every sign-in (`prompt=select_account`), as Google already did. Before, it silently reused the account signed in at github.com, so a person whose sign-in was refused could not try another one. A product changes nothing, unless a test of its own compares GitHub's whole address.
- Not breaking: no signature changes. No new dependency.

## v0.65.0 — 2026-12-26

- New `humancheck`: asks Cloudflare Turnstile whether a person filled in a form. `NewTurnstile` takes the secret key and the product's host names; `humancheck/humanchecktest` has checkers for tests.
- `account.Config.HumanCheck`: on a busy day sign-up, "send again" and the password reset ask for that check, so a robot no longer closes them for everybody (README, "Asking for a person on a busy day"). After 20 sign-ups or 10 resets a day without one, or 5 and 3 from one client address (`Limits.SignUpUnchecked`, `ResetUnchecked`, `SignUpUncheckedIP`, `ResetUncheckedIP`), a request needs a token, which the product passes with `WithHumanToken`. New refusals `ErrHumanCheckNeeded`, `ErrHumanCheckFailed` and `ErrHumanCheckUnavailable`. `New` refuses an `Unchecked` rule that is not under its total. Off unless set.
- Not breaking: additions only, and no `Store` method or table changes. No new dependency.

## v0.64.0 — 2026-12-26

- `account`: every mail it causes is limited by day, without a setting, so a robot cannot use up what the mail provider sends (README, "Limits on mail"). For the whole product: 40 sign-ups, 20 password resets, and 10 changes of address or added sign-in methods a day, counted apart. Also by client address, by mail address and by person. **Behaviour changes on upgrade:** requests past these limits, accepted until now, are refused with `*RateLimited`, which `AddIdentity` could not answer before. Check that its caller handles that, choose the numbers for the product's mail plan, and raise them in test suites that make many accounts.
- `account.Limits`: 12 new rules, and any part left unset takes its default, so an override names one number. A rule longer than 24 hours or below zero is refused by `New`; before, it failed at the first request.
- `account.RateLimited.Everyone` says the whole product's total is full, not the caller's own; `Config.OnFull` is told once a window (unset, one warning in the log).
- `account.RegisterLater` answers before it looks the address up, and `Config.TellOwner` lets it and `ResendVerification` return the new `MailAlreadyRegistered`, which tells the owner of a taken address how they sign in (README, "Telling the owner of a taken address"). Off unless set.
- `account`: past an address's sign-up limit no link is stored any more; before, one was made that nobody received.
- New `mail.Limit`: a `Sender` with a daily share for one kind of the product's own mail.
- `limits.Mailer`: mails all people together at most 10 times a day (`MailsPerDay`); the rest go out later.
- Not breaking for the Go API: no signature, `Store` method or table changes. No new dependency.

## v0.63.1 — 2026-12-26

- `comments/commentstest`: "the list" no longer fails at random on a database that sorts text by its language, as Postgres's own image and Supabase do. Two threads that started at the same moment may come in the store's own order of their ids, as long as every page keeps to it; `comments.Store` now says so. A product changes nothing: its SQL and its data are right as they are, and `COLLATE "C"` on the ids is not needed, nor in the way.
- Not breaking: a check of the test suite is looser, and nothing else changes.

## v0.63.0 — 2026-12-26

- New `speech/azure`: Azure Speech's neural voices as a third `speech.Speaker` (README, "Text to speech"). It takes a key and its region, lists the region's voices with their languages, and counts a Chinese character twice, as Azure bills it. The HD voices and OpenAI's voices on Azure are left out, since the neural price does not cover them.
- `speech/speechtest` answers as Azure too, so one pretend service serves all three connections.
- Not breaking: additions only. No new dependency.

## v0.62.0 — 2026-12-26

- New `speech`, `speech/openai` and `speech/google`: a text, a language and a voice in; an MP3, its length and what it used out (README, "How products use it"). OpenAI speaks with `gpt-audio-1.5`, behind checks that it reads the text and does not answer it; Google with its Chirp 3 HD voices. Each connection lists its voices with their languages, and reports the usage also when it fails. The product keeps the prices, the audio and the choice of voice.
- New `speech/speechtest`: a pretend service for both connections, with silent MP3s, that can misread or fail.
- Not breaking: additions only. `golang.org/x/text` v0.34.0, until now an indirect dependency, is a direct one.

## v0.61.0 — 2026-12-25

- New `comments`: comment threads on a record or one line of it, with the version and a quote of what was read, for people and agents (README, "How products use it"). Start, answer, close, reopen, delete one's own, open counts, and an audience label so that a client never sees the team's threads. The MCP tools' contract is in it too: `list_comments`, `add_comment` and `close_comment`; an agent closes only a thread it started, and none reopens, deletes or approves. `Service.Add` runs `add_comment`, and refuses an answer that names an audience of its own. The product owns the tables and their SQL.
- New `comments/commentstest`: `Run` checks a product's store, and `Mem` is an in-memory database for tests.
- Not breaking: additions only. No new dependency.

## v0.60.0 — 2026-12-25

- New `signin/apple`: Sign in with Apple for a website (`Start`, `Return`, `Callback`) and for the product's iPhone app (`App`), and `Revoke` for when a person deletes their account (README, "How products use it"). The callback route takes a POST, which is Apple's form, and a GET. The product keeps each sign-in's `Grant`, sealed.
- New `signin/apple/appletest`: a fake Apple for a product's tests.
- Not breaking: additions only. No new dependency.

## v0.59.0 — 2026-12-25

- New `versions`: every save of a record kept whole and numbered, with who saved it, when and a note (README, "How products use it"). `Save` writes in the product's own transaction, refuses a save made from an old version (409 `version_conflict` with the newest number) and keeps no version when nothing changed; `Restore` saves an old document as a new version; `Check` answers the exact version, by number and hash, that a person approved. The MCP tools' contract is in it too: `list_versions` and `get_version`, and none to restore or approve. The product owns the table and its SQL.
- New `versions/versionstest`: `Run` checks a product's store, saves at the same moment included, and `Mem` is an in-memory database for tests.
- Not breaking: additions only. No new dependency.

## v0.58.0 — 2026-12-25

- Breaking: `account.SignInWithIdentity` joins an account that proved its address only when the provider runs that mailbox (new `Identity.HostsMailbox`: Google, for Gmail and Google Workspace). Otherwise it answers the new `ErrSignInFirst` and stores nothing (README, "How products use it"). To move: show the refusal on the sign-in page (`sign_in_first`), and mail `IdentitySignIn.NoticeTo` when it is set. A product that fills in an `Identity` itself sets `HostsMailbox` by Google's rule, or nobody is joined any more. Sign-ins already on an account keep working.
- Breaking: `account.Store.LinkIdentity` takes a `Join` and answers three more results, and the `Store` has three new methods: `Identities`, `UnlinkIdentity` and `LabelIdentity`. To move: add a nullable text column for the label to the identities table, write the four methods, and run `accounttest.Run`, which checks them, races included.
- `account`: people see, add and remove their ways to sign in, with `Methods`, `ProveOwner`, `AddIdentity` and `RemoveIdentity`. A change needs the password or a session at most 10 minutes old (`Proof`), the last way in stays, an account whose address is not confirmed gets no new one (`ErrEmailUnverified`), and a removal signs the other devices out. New refusals `ErrIdentityTaken`, `ErrProofNeeded` and `ErrLastMethod`, and `Limits.Methods`, 10 proofs an hour when unset.
- `signin/google`: `Callback` and `Verifier.Verify` fill in `HostsMailbox` and `Label`.
- `signin/github`: `Result.Identity` carries the login as its `Label`. GitHub never joins an account that proved its address, so it can now be offered beside other sign-ins; v0.57.0 said to wait.
- No new dependency.

## v0.57.0 — 2026-12-25

- `signin/github`: new `Config.Email`, which asks GitHub for `user:email` and returns the person's verified primary address as `Result.Email` (README, "How products use it"). It is empty when GitHub has not verified the address or the person withheld the permission; the sign-in still works.
- `signin/github`: new `Result.Identity`, the person for `account.SignInWithIdentity`.
- Do not offer GitHub yet on accounts that also sign in another way (`account.SignInWithIdentity`): in this release an address GitHub verified still joins an account that proved the same address. A later release narrows that rule.
- `signin/github/githubtest`: new `SetEmails`, and `Approve` takes a sign-in that asks for `user:email`.
- Not breaking: without `Email` the handshake asks for nothing, as before. No new dependency.

## v0.56.0 — 2026-12-25

- New `owner`: which one account owns the product itself, the only one who sees its Users page (README, "How products use it"). It is one row in the product's own database, set by hand in SQL. `Lookup` wraps the product's query: `Check` answers anyone else 404 `not_found`, `CheckNotOwner` keeps the owner's account from being blocked or deleted (409 `account_owns_product`), and `ListMax` is how many accounts a list holds.
- New `owner/ownertest`: `Run` checks a product's query and its real migrations, and fails when the database takes a second owner. `Mem` is an in-memory product.
- Not breaking: additions only. No new dependency.

## v0.55.0 — 2026-12-25

- `limits`: new `NewMailer`, which mails a person once at 80 % of a limit and once at the limit, and operators about the server's own limits, with a reminder after 7 days (README, "Emails near a limit"). The product keeps the record of what was sent (`MailStore`); `DefaultText` has the words, and `Text` replaces them.
- `limits/limitstest`: new `RunMails`, which checks a product's `MailStore`, and `MemMails`.
- Not breaking: additions only. No new dependency.

## v0.54.0 — 2026-12-25

- `limits`: new `Added.Warning`, a sentence for the call that takes an account to 80 % or to its limit, and `ToolGetLimits` with `ToolDescription`, `ToolInput`, `ToolOutput` and `Answer`, the tool with which an agent reads the limits (README, "Warnings for agents, and the server's own limits").
- `limits`: new `Server`, what a product measures of itself, for its operators: `Database` (its size against the size at which it stops taking data), `SignUps` (the day's cap of `signup`) or any `Measure`, each read at most once a minute.
- Not breaking: additions only. No new dependency.

## v0.53.0 — 2026-12-25

- New `limits`: how much an account may keep (README, "Limits per account"). A product lists its limits (normal amount, operator's amount, words) and counts its own tables; the kit gives the check under a lock (`Room`), the check without one for a busy path (`Check`), one refusal (409 `limit_reached`, or 429 `rate_limited` for a daily limit) and `Summary`, each limit with used, allowed, percent and a level: `fine`, `near` from 80 %, `full`.
- New `limits/limitstest`: `Run` checks a product's counting and additions, two at once for the last place included, and `Mem` is an in-memory product.
- Not breaking: additions only. No new dependency.

## v0.52.0 — 2026-12-25

- New `agentchat`: the contract of the MCP tools with which a connected app talks to a product's in-app agent (`send_agent_message`, `get_agent_chat`, `list_agent_chats`, `update_agent_chat`), their names and shared error codes, and `Check`, which holds a product's own tools to it in a test (README, "How products use it").
- `uistream`: new `NewRecorder`, a writer that keeps a turn and sends it nowhere, and `Writer.Text`, what the turn said.
- Not breaking: additions only. No new dependency.

## v0.51.0 — 2026-12-25

- `toolparity`: new `CheckAll`, which also covers the app's own screens (README, "How products use it"). A `Row` has `App`, the app's routes for the action, and `NoApp`, why there is none; `Channels` holds the names of all three sides. An action of the app that neither the in-app agent nor MCP has now fails the test until a row gives the reason. A product with no in-app agent leaves that side empty.
- Not breaking: `Check` answers as before for every row there is today. It refuses a row with `App` or `NoApp`, which only `CheckAll` compares. No new dependency.

## v0.50.0 — 2026-12-25

- `pgdb`: new `PoolConfig`, one way to build a Postgres pool with limits for a small shared host (README, "Database connections"): at most 4 connections, closed after 30 idle seconds, replaced after 5 minutes, and jit off on a direct connection. The `pool_*` settings in the database URL override them. `PoolOptions` has `Pooler`, `Serverless` and `KeepJIT`.
- `pgdb`: new `SQLLimits` and `Limits.Apply`, the same limits and URL settings for `database/sql`.
- `pgdb`: new `Check` and `CheckSQL`, a warning at start when the pool may open more connections than its database role or the server allows, and `Stat` and `StatSQL`, the pool's numbers in one shape.
- Not breaking: additions only. No new dependency.

## v0.49.0 — 2026-12-25

- `webui`: new `Options.NoIndex`, which keeps a signed-in app out of search engines (README, "How products use it"). Every answer has `X-Robots-Tag: noindex`, `/robots.txt` lets crawlers read it and `/sitemap.xml` is 404. An app that closes itself with `Disallow: /` as well hides the noindex from Google: remove that when you turn this on.
- Not breaking: additions only, off by default. No new dependency.

## v0.48.0 — 2026-12-24

- `handle`: new `Verifier`, for verified organizations (README, "How products use it"). `Verify` keeps the proof that a name is an organization's own, by GitHub or by an operator's hand, and locks the name. `StartTakeover` and `FinishTakeover` give a verified organization a name that an unverified one holds: an operator says yes, the holder has 14 days to pick another name, and then it becomes `name-` and four random characters.
- `handle`: new `VerifyStore`, what a product's store adds for it, and `handletest.RunVerified`, which checks it. The store keeps with each name whether a rename took it (`renamed` in the reference table). `Status` knows the new refusals.
- Not breaking: a product that does not use `Verifier` keeps its `Store` as it is, and `handletest.Run` has not changed. No new dependency.

## v0.47.0 — 2026-12-24

- `account`: new `RegisterWithoutPassword`, for a sign-up page that asks only for an address (README, "How products use it"). The person chooses the password on the page the emailed link opens (`ConfirmRegistration`). With `SkipVerification` it refuses with `ErrWeakPassword`, and `Register` is the call.
- `account`: new `InspectVerify`, the address a sign-up link is for, without using it up. It is `InspectReset` for sign-up links, and what the web `SetPasswordCard` asks for in `oninspect`.
- `accounttest`: set the new `Fixture.WithoutPassword` when you call `RegisterWithoutPassword`. Its links have an empty `Pending.PasswordHash`, and a store that takes that for "no registration" loses the person's name.
- Not breaking: additions only. No new dependency.

## v0.46.0 — 2026-12-24

- `oauth/authserver`: new `Config.TokenTTL`, a fixed lifetime for the one token of `SingleToken` (README, "How products use it"). The answer then has `expires_in`, and `RedeemCode` gets the lifetime as `AccessTTL` with a nil `RefreshHash`. 0 keeps today's token with no expiry. Before setting it, make the store and `Verify` honour `AccessTTL` for a single token.
- `authservertest`: new `Fixture.TokenExpires` checks that a single token ends with its lifetime; `MemStore` keeps it.
- Not breaking: additions only. No new dependency.

## v0.45.0 — 2026-12-24

- New `standing`: block a person, and delete an account with some days to undo (README, "How products use it"). `State.Act`, `State.SignIn` and `OrgActs` are the gate for every session, agent connection, token and sign-in. `Service` has `Block`, `Unblock`, `Plan`, `Delete`, `DeleteFor`, `Keep` and the erase job `EraseDue`. `standingtest.Run` checks a product's Store and its doors.
- Not breaking: additions only. No new dependency.

## v0.44.0 — 2026-12-24

- New `signup`: who may make a new account, by invitation, open with an optional cap a day, or closed (README, "How products use it"). The rule lives in the product's database and holds from the next sign-up. `signuptest.Run` checks a product's sign-in.
- `operator`: `Service.Named` says whether the setting names an identity, for a first sign-in without an invitation.
- Not breaking: additions only. No new dependency.

## v0.43.0 — 2026-12-24

- New `signin/github`: sign-in with GitHub (README, "How products use it"). `Start` and `Callback` as in `signin/google`, with a signed state cookie and PKCE; the answer is the person's GitHub id and login, and GitHub's token is dropped. `githubtest` has a fake GitHub.
- Not breaking: additions only. No new dependency.

## v0.42.1 — 2026-12-24

- `usage/price`: `Claude()` prices Claude Opus 5.6 and Sonnet 5.6. Until now a report showed their calls as unpriced, and an allowance charged them at the dearest Opus or Sonnet row. Every row was checked against Anthropic's pricing page on 2026-12-23; no other price changed.
- Not breaking.

## v0.42.0 — 2026-12-23

- New `operator`: who a product's own operators are, a flag on the person and never an organization role (README, "How products use it"). `ParseIdentities` reads the setting that names the first ones by provider and id, and refuses a login or an email address. `Service.SignedIn` gives the flag at sign-in, `Check` refuses everyone else with 403 `forbidden`, and a flag taken away stays away. The product keeps the column; `operatortest.Run` checks its Store.
- Not breaking: additions only. No new dependency.

## v0.41.0 — 2026-12-23

- New `storage`: a product's files in one Supabase Storage bucket (README, "Files in Supabase Storage"). `Put` streams a file with a content type and refuses a taken key unless `Overwrite` is set; a body that is cut off or not the declared size leaves nothing behind. `Get`, `List`, `Delete`, and `SignDownload` for a download link that expires. It takes a token of the product's own Postgres role and refuses another role's, so a pasted service key stops the server.
- Not breaking: additions only. No new dependency.

## v0.40.0 — 2026-12-23

- `feedback`: `Sender.Summaries` lists what others already reported or asked for: only the lines the product's owner approved in Defect Drainer, the newest items first, at most 50. It needs the scope `intake:check`. No answer is `ErrUnavailable`, never an empty list. `feedbacktest.DD.Approved` sets the lines.
- `feedback`: the docs of `Sender.Check` say when a product may call it: only for a draft that is about to be sent, and with a limit for each user.
- Defect Drainer has to have the route first. Until then `Summaries` is `ErrUnavailable`.
- Not breaking: additions only.

## v0.39.1 — 2026-12-23

- `feedback`: `Sender.Check` keeps the whole approved line. A line with emoji or rare characters lost its end, because the limit of 120 counted some characters twice.
- `feedback`: the docs of `Delete` follow Defect Drainer's final answers. A report whose item a member deleted there is `Removed`, not `ErrGone`. The README lists what a delete cannot reach. `feedbacktest.DD` answers an addition to a deleted report, and a `match_id` without a key, as Defect Drainer does.
- Not breaking.

## v0.39.0 — 2026-12-22

- `feedback`: a person can add to a report they sent, and delete it. `Sender.Add` sends a note, up to 4 pictures or both, cleaned as a report is, with 5 additions a report and 10 a day (`Config.AdditionsPerReport`, `AdditionsPerDay`). `Sender.Delete` deletes the report in Defect Drainer and then in the product. `ReadAddition` reads the route's body. New errors `ErrNotFound`, `ErrClosed`, `ErrFull` and `ErrGone`, with their codes in `Status`.
- `feedback`: `Sender.Check` asks whether something similar is already open, and gets at most the one line the owner approved. Every failure is no match. `Report.MatchID` ("Me too", `match_id` in the route's body) joins that item, or files a new one when the match no longer holds.
- They need `FollowUpStore`, a `Store` with four more methods, checked by `feedbacktest.RunFollowUps`; the pgx example has the tables. `feedbacktest.DD` takes the new requests, and `DD.Similar` sets what the check finds.
- Defect Drainer has to have these routes first. Until then an addition and a delete are `ErrNotSent` (try again later), and the check finds nothing.
- Not breaking: additions only. A product whose Store has not the new methods works as before, and files a report with a `match_id` as a new one. `ReadReport` now refuses a malformed `match_id`, a field it ignored.

## v0.38.0 — 2026-12-22

- `feedback`: `Row.Reference` is the code Defect Drainer makes for each report and shows beside the reporter's role, such as `7K4Q-M2XD`. Store it to find a report, and the person, by its code. It is `""` until Defect Drainer sends codes. What the kit sends has not changed: a role, and nothing that names or links a person. `feedbacktest.DD` answers with a code (`feedbacktest.Reference`).
- `oauth/connect`: `Config.OptionalScopes` asks for more than the one needed scope, such as `intake:check`, and `Info.Scopes` says what the approver granted. An answer with the needed scope alone is accepted. A scope the service does not list in its metadata is not asked for, so a product can set it before the service has it. The table does not change; a connection made before this has the needed scope only, until the owner connects again. In `connecttest`, `Service.Approve` takes the optional scopes to tick.
- Not breaking: additions only. A store that ignores `Row.Reference` works as before. No new dependency.

## v0.37.0 — 2026-12-22

- `feedback`: a report can carry up to 4 pictures. `Sender.SendWithPictures` sends PNG, JPEG or WebP files with the report to Defect Drainer, under the same key, as one item. Place, time, device and file names are taken out; the pixels are not touched. New refusal `invalid_pictures` (400). `feedbacktest.DD` takes them too (`Post.Fields`, `Post.Pictures`).
- Not breaking: additions only; a report without pictures is sent as before. No new dependency.

## v0.36.0 — 2026-12-22

- New `live`: tells an open page that something it shows has changed, so it reads it again through the product's own API (README, "Live updates"). A signal is a topic and an optional stamp, never data. `Hub` holds the pages' streams in the server's own process (server-sent events on one GET route) and asks the product who may listen to each topic; it ends a stream after 10 minutes so that access is checked again, allows 20 streams a person, refuses a page of another site, and never lets a slow page hold up a write. `Supabase` sends each signal through Supabase Realtime for a product on short-lived functions; `Topics` makes the unguessable names it needs. Both are a `Publisher`. The web half is `/live` and `/live-supabase` in the web package.
- `signin/google`: tests only. The key rotation and key outage tests no longer fail at random under load.
- Not breaking: a new package only. No new dependency.

## v0.35.0 — 2026-12-22

- `org`: moving a project between two organizations one person owns. `NewMover` over the product's own `MoveStore`; `Preview` says who and what will not follow and what holds the project, and `Move` checks, rewrites and logs in both organizations in one transaction, or changes nothing. New refusals: `project_move_blocked` (`MoveBlocked`, whose `Fields` are the counts and `name_taken`), `project_same_org` and `project_changed`, all in `Status`; `ToolMove` names the MCP tool. `orgtest` has `RunMove`, the contract suite, and `MemStore` moves projects too.
- Not breaking: additions only.

## v0.34.0 — 2026-12-22

- New `org`: accounts, organizations and their members, over the product's own tables. `Service.SignUp` gives each person one account, an organization marked personal and named after the login GitHub proved, or without a name when they cannot have it. `Create` makes another organization with a name from `handle`, up to 20 owned (`org_limit`). `SetRole` is the owners'; `Remove` is an owner's for anyone, an admin's for everyone below an admin, and everyone's for themselves. The last owner stays (`last_owner`), and an account keeps its one owner (`personal_org`). `Status` gives each refusal, `handle`'s included, its HTTP status and code, and `ToolList`, `ToolCreate` and `ToolRename` name the MCP tools. The product implements `Store` and asks `Facts` inside its transaction; `orgtest` has `Run`, the Store contract suite, and `MemStore`.
- Not breaking: a new package only.

## v0.33.0 — 2026-12-22

- New `handle`: unique GitHub-style names for accounts and organizations, one set per product. `New(Config)` over the product's own table; `Check` says whether a person could take a name for a new organization, `Rename` gives an organization its first name, a new one or an old one of its own, and `Hold` keeps a name from everyone. A name never passes to another organization, also after a rename or a deletion. Reserved names (`Reserved`, plus the product's own in `Config.Reserved`) and held ones get one answer, `name_unavailable`; a name that is a GitHub account goes only to the person who proved that login, and is refused when GitHub cannot be asked. Renames are the owner's, one in 30 days. `CheckRule` is the limit of 10 names an hour per person, and `Status` gives each refusal its HTTP status and code. The product implements `Store`; `handletest` has `Run`, the Store contract suite, and `MemStore`.
- Not breaking: a new package only.

## v0.32.0 — 2026-12-22

- Breaking: `account`: `Service.ConfirmEmailChange` takes the session to keep: `(ctx, userID, keepSessionID, token, ip)`. A finished change of email now signs out every other device of the account. To move: pass the id of the session making the request (`""` signs every device out).
- Breaking: `account`: `Store.ConfirmEmailChange` takes `keepSessionID` last and deletes the user's other sessions in the same transaction as the change; a taken address deletes none. `accounttest.Run` checks it. No table changes. To move: add the parameter and the delete, as in `ChangePassword`.
- `account`: new `Confirmed.NoticeTo`, the old address after a finished change of email. Mail it that the change is done and how to reach support, beside the mail sent when the change is asked for (`EmailChangeRequest.NoticeTo`).
- Moving from v0.30.0 or earlier: take this version instead of v0.31.0 and adopt `ConfirmEmailChange` once. To go back, pin the previous version.

## v0.31.0 — 2026-12-22

- Breaking: `account`: `ConfirmLink` refuses a change-of-email link with `ErrInvalidToken` and leaves it unused; it takes sign-up links only. Security fix. The signature is unchanged, so an upgrade without the step below is safe, but nobody can finish a change of email in the product until it is done.
- `account`: new `Service.ConfirmEmailChange(ctx, userID, token, ip)` finishes a change of email for the signed-in user who asked for it, and new refusal `ErrWrongAccount` (`wrong_account`) when another account is signed in; the link stays usable. To move: link `MailChangeEmail` mails to a page that posts to a signed-in route calling it, with the session's user id. Signed out, the person signs in with the current address and comes back to the page.
- `accounttest`: `Run` now also checks that `PeekLink` returns the link's user, purpose and address, as documented; `ConfirmEmailChange` reads them. The `Store` interface and the tables are unchanged. To go back, pin the previous version.

## v0.30.0 — 2026-12-22

- Breaking: `account`: `ConfirmLink` on a sign-up link no longer keeps the password given at registration. It confirms the address and leaves the account without a password. Security fix; every product that uses `account` should upgrade. The signature is unchanged, so an upgrade without the step below is safe, but a new user then has to set a password by a reset link.
- `account`: new `Service.ConfirmRegistration(ctx, token, newPassword, ip)` confirms a sign-up link, first or resent, and sets the password the person chooses on the confirm page. A weak password leaves the link usable. To move: link sign-up mails (`MailVerify`) to a page with a password field and post the token and password to a route that calls it; keep `ConfirmLink` for change-of-email mails (`MailChangeEmail`).
- `Store`, its contract tests and the tables are unchanged. To go back, pin the previous version.
- `account`: `Register` hashes the password before it looks the address up, so it does the same hashing for every address.

## v0.29.0 — 2026-12-22

- `signin/google`: a product can now accept Google sign-in from its own iPhone and Android apps. New `NewVerifier(VerifierConfig)` and `Verifier.Verify(ctx, rawIDToken)`: checks the ID token's signature, issuer, expiry, audience (`ClientID`, the web client the apps request it for) and authorized party (`AppClientIDs`, the apps' own client ids; a missing or unlisted one is refused), and returns the same `account.Identity` as `Callback`. `ErrToken` means the token is not valid, `ErrUnavailable` that Google's discovery document or keys could not be read. It needs no client secret, state key or cookie.
- Not breaking: additions only. `Handshake`, its errors and the redirect sign-in behave as before.

## v0.28.0 — 2026-12-22

- `signin/google`: a product can now connect a Google API on the person's behalf with the same handshake. New `Config.Scopes` (asked beside openid, email and profile; Callback fails with the new `ErrScope` unless Google granted them all) and `Config.Offline` (`access_type=offline` and `prompt=consent select_account`, so Google returns a refresh token). With either set, `Result.Token` carries the access token, its expiry, the refresh token and the granted scopes. New `Handshake.Refresh` (a new access token from a refresh token; `ErrRefresh` only when Google refuses the refresh token with `invalid_grant`, `ErrUnavailable` for a passing failure such as a 5xx or a cancelled request) and `Handshake.Revoke` (the discovery document's `revocation_endpoint`; a token Google no longer holds, 400 `invalid_token`, counts as revoked; any other refusal or an empty token is `ErrRevoke`). Nothing here stores a token: the product keeps the refresh token, encrypted.
- Not breaking: additions only. A sign-in handshake that sets neither field asks for and returns exactly what it did, with `Result.Token` nil.

## v0.27.0 — 2026-12-22

- New `feedback`: files a signed-in person's report (a problem or an idea) in the product's Defect Drainer project through its intake push v1. `ReadReport` and `ReadDraft` check the fields, `Sender.Send` applies a daily limit per user and a daily cap for the product (200 by default), pushes, and stores the report once in the product's own table; the same report sent again files nothing new. `Status` gives a route its answer (`invalid_…`, `rate_limited`, `report_not_sent`, `reports_unavailable`). The reporter must be one of the role labels the product declares, and the idempotency key is hashed, so what the kit adds to a report neither names a person nor links their reports; the route loses its query and fragment. A send finishes when the person closes the connection. `ProposeTool` (`propose_report`) drafts a report for the in-app chat's card; `ToolSend` (`send_report`), `DraftSchema` and `DraftID` are for the MCP server. The product implements `Store`; `feedbacktest` has `Run`, the Store contract suite, `MemStore`, and `NewDD`, a stand-in for Defect Drainer.
- New `seal`: a stored secret the product must read back, sealed with AES-256-GCM. `Parse` reads the keys from one setting (`<id>:<base64>`, the first seals, the rest only open), `Seal(secret, binding)` and `Open(sealed, binding)`; a value moved to another row does not open. Standard library only.
- New `oauth/connect`: one connection from a product's server to a service that runs `oauth/authserver` with `SingleToken`. `Start`, `Callback`, `Status`, `Disconnect`, `Token` and `MarkEnded` over a six-method `Store`: metadata discovery, client registration, PKCE S256, state tied to the caller's session, the code swap, RFC 7009 revocation. The token is stored sealed, prints as `[redacted]` and is in no error or log line.
- New `oauth/connect/connecttest`: `Run`, the Store contract and a whole connection against the kit's own server; `MemStore`; `NewService`, a stand-in service for route tests.
- Not breaking: new packages only.

## v0.26.0 — 2026-12-22

- `oauth/authserver`: new `Config.ResourcePath`, the protected path (default `PathResource`, `/mcp`), used in the resource, its metadata and the 401 challenge. For a second server beside the MCP one.
- `oauth/authserver`: new `Config.SingleToken`. A code issues one token under `AccessPrefix` that lasts until it is revoked: no `refresh_token` and no `expires_in` in the answer, the `refresh_token` grant is refused, and `Store.Rotate` is never called. `RedeemCode` gets a `NewPair` with a nil `RefreshHash` and lifetimes of 0, which means no expiry. `RefreshPrefix` must be empty and the store must be a `Revoker`; a code whose scopes are not this server's is refused.
- `oauth/authserver`: new `Result.Extra`, more fields for the token answer from the store (such as the connected project's name). A standard field's name is left out, in any letter case.
- `authservertest`: new `Fixture.SingleToken` runs the Store contract for such a server; `MemStore` keeps a single token without expiry and has an `Extra` hook.
- Not breaking: additions only. Every new field's zero value answers as before, and `Store` keeps its six methods, so existing stores and contract tests need no edit.

## v0.25.0 — 2026-12-22

- New `approval`: a write an assistant asks for waits until the signed-in person approves or declines it. `Gate` lists a product's write tools by kind (`Edits`, `Deletes`, `Creates`): `Decide` says whether a call is held (a write tool in neither list always is) and `Check` is the write check for a test. `Settings` says which kinds wait (`Defaults`: edits and deletes). `Service` holds a call as a pending `Change` (7 days, at most 50 a user and 256 KiB of arguments by default; a retry finds the one waiting), and `Approve` runs the product's code and writes the status in one transaction, once; a refusal leaves the change `failed` with nothing saved. `CodeApprovalRequired` (`approval_required`) and `ToolGetChange` (`get_change`) are the names every product uses. The product implements `Store` on its own table; `approvaltest` has `MemStore` and `Run`, the Store contract suite. Nothing here checks who is calling: approve and decline only from a signed-in session (README has the checklist).
- New `toolparity`: `Check` fails a test when a tool of a product's in-app agent or MCP server has neither a counterpart on the other side nor a reason.
- Not breaking: new packages only.

## v0.24.0 — 2026-12-22

- `account`: new `Service.ConfirmOwner(ctx, userID, current, typedEmail)`, the check before a destructive step, such as scheduling an account's deletion. An account with a password must give it, also when it signs in with a provider as well; one without types its own address, which is no proof of ownership: keep the step reversible for a while and mail the address about it. It returns the account's address and changes nothing. New limit `Limits.ConfirmOwner`, 5 an hour per user, every call counted; a product that sets its own `Limits` gets this default until it sets the rule.
- The deprecated `console` alias is still here; a later server minor removes it, not this one.
- Not breaking: additions only. `Store` and its contract tests are unchanged.

## v0.23.0 — 2026-12-19

- New `webui`: the embedded web UI handler, under the generic name for every product's front end. It is `console` moved as is: `Handler`, `Options` (`Prerendered`, `NotFound`, `ImmutableCacheControl` and the rest), `Redirect` and `ByHost` answer exactly as before; only the error texts of `Redirect` and `ByHost` now start with `webui:`.
- Deprecated: `console`. It forwards to `webui` for this release (`type Options = webui.Options`, the same functions) and is removed in the next server minor. To move, change the import to `github.com/more-than-code/product-kit/server/webui` and the `console.` qualifier to `webui.`; nothing else changes.
- Not breaking: a new package, and the old one still works.

## v0.22.0 — 2026-12-18

- New `skillstore`: versioned skill and system-prompt text in the product's own database, loaded live. `Version` (skill, version, source, content, extra files, hex SHA-256; `NewVersion`, `Digest`, `Verify`), a four-method `Store` the product implements over its own `skill_versions` and `skill_pins` tables (`Put` never overwrites a version, `ErrConflict`; `Pin`, `Pinned`, `Versions`), and `Loader.Get`: the pinned version with its hash checked, kept per instance for `TTL` (a minute by default), else the product's embedded copy, logged with the skill, version and reason only (`no_pin`, `store_error`, `hash_mismatch`). Rollback is pinning the older version. `FromRegistry` checks files fetched from the Skill Forge registry against that commit's `registry-lock.json` (file set, each sha256, the package integrity) before they are stored. `skillstoretest` has `MemStore` and `Run`, the Store contract suite.
- Not breaking: a new package only.

## v0.21.0 — 2026-12-18

- New `pgdb`: `Pooler(cc)` sets pgx for a transaction pooler (exec mode `PoolerMode`, statement and description caches off); `JSON(v)` is the argument for a json or jsonb parameter that works in every exec mode (`[]byte`, `json.RawMessage` and `string` are checked JSON text, never base64'd; anything else is marshalled; `ErrInvalidJSON`). A `[]byte` bound to jsonb works in pgx's default mode and fails through a pooler (22P02).
- New `pgdb/pgtest` for database tests: `Config(t, envVar, open)` builds the test pool config with the product's own production function, so tests run in production's exec mode (nil: `Pooler`); it skips when the variable is unset. `Schema(t, cfg)` gives a fresh schema, dropped after the test.
- The module now requires `github.com/jackc/pgx/v5` v5.9.2, the first release without GO-2026-5004 (SQL injection under the simple protocol with dollar-quoted literals) and GO-2026-4771/4772 (pgproto3 memory safety). A product below v5.9.2 moves up to it when it adopts this release; a newer pin stays.
- Not breaking: a new package only.

## v0.20.0 — 2026-12-17

- `agent`: new `Tool.EndsTurn func(output any) bool`. Asked after a call whose `Run` succeeded; when it says true, the turn ends once the step's other calls have run, with no further model call (a tool that asks the person something). The turn ends as `EndFinish` with the step's finish reason, and the results still reach `Model.AddResults`.
- `agent`: new `Options.PrepareStep func(StepInfo) StepPlan`, called before each model call with the turn's earlier steps (each call, Run's value and the result the model got). `StepPlan.Final` locks the tools for that call, which then ends the turn; `StepPlan.Note` is a system note for that call only, passed to the Model as the new `Request.Note` (`server/llm` sends it from its next release).
- `agent`: new `Options.StepTimeout`. A step (its model call and its tools) that runs longer ends the turn as the deadline does: an abort part, what was written kept, `End` `EndDeadline`, and `Outcome.Err` the new `ErrStepTimeout`.
- Not breaking: additions only; unset, each behaves as before. A Model that does not read `Request.Note` sends no note.

## v0.19.0 — 2026-12-15

- `oauth/redirect`: new `Rule` (`Valid`, `Matches`, `Describe`) with two rules: `Claude`, today's rule (the package functions `Valid` and `Matches` stay and mean it), and `AnyHTTPS`, any https URI or an http URI on `localhost`, `127.0.0.1` or `[::1]` with any port and path (loopback matches on any port with the same host, path and query). `AnyHTTPS` accepts ASCII only, so an international host is registered in its `xn--` form and no look-alike, invisible or bidi character reaches the consent page.
- `oauth/authserver`: options for a product that moves its own OAuth server onto the kit and keeps its connected apps: `Config.Redirect` (the redirect rule), `Config.AcceptClientID` (client ids a ported server issued), `Config.CodeTTL`, `Config.ClientNameMax` and `Config.Handoff` (store the checked authorize request and redirect with its id instead of passing the query to the consent page).
- `oauth/authserver`: RFC 7009 revocation. A store that also implements the new optional `Revoker` (`RevokeToken`) gets `Server.Revoke` at `PathRevoke` (`/oauth/revoke`, 200 with an empty body for every form request, the grant of the token revoked), `revocation_endpoint` in the metadata and the `TokenRevoked` event. Without it `Revoke` answers 404 and the metadata is unchanged.
- `authservertest`: `Fixture.Scopes` (the scopes the suite's codes carry) and `Fixture.NoReach` (no access to lose: the "lost access" subtest does not run and `RemoveAccess` is not needed), and a "revoke" subtest that runs when the store is a `Revoker`. `MemStore` implements `Revoker`.
- Not breaking: additions only. Every new field's zero value answers as before, and `Store` is unchanged, so existing stores and contract tests need no edit.

## v0.18.0 — 2026-12-14

- `agent` and `uistream` write JSON without escaping `<`, `>` and `&` (as `JSON.stringify` writes them, not as `\u003c`, `\u003e`, `\u0026`): every stream part, and a tool's `Run` result on the stream and for the model. A result whose `MarshalJSON` writes its own bytes, such as a `jsjson.Object`, keeps them as written (key order, U+2028). Clients that parse the JSON see the same values.
- `agent`: new `Tool.SchemaJSON json.RawMessage`, the input schema as written, keys in order, for a model adapter to send in place of `Schema` (a Go map sorts its keys). `server/llm` sends it from its next release.
- Not breaking: an addition, and the same JSON values; only the bytes of escaped characters change.

## v0.17.0 — 2026-12-14

- `agent`: new `Tool.ModelOutput func(c Call, output any) string`. When set, the model gets its text for a call whose `Run` succeeded (for example the result cut down and wrapped as untrusted data), while the stream's `tool-output-available` keeps `Run`'s result as JSON. A panic in it fails the call with `ToolPanicText`, as a panic in `Run` does. It covers this turn's calls only: a product that replays stored tool results to the model calls it itself.
- `agent`: new `Options.MessageID`, written as the start part's `messageId` when set.
- Not breaking: additions only; unset, both behave as before.

## v0.16.1 — 2026-12-14

- Security: `github.com/go-jose/go-jose/v4` (indirect, through go-oidc in `signin/google`) moves from v4.1.4 to v4.1.6 for GO-2026-6810, GO-2026-6812 and GO-2026-6813, so a product that imports `signin/google` passes govulncheck without its own override.
- Not breaking: no API change.

## v0.16.0 — 2026-12-14

- `account` trims and lower-cases addresses, and trims and cuts names, as the Node servers it replaces did (`value.trim().toLowerCase()`, `name.trim().slice(0, 200)`): a leading or trailing U+FEFF is trimmed and U+0085 is not; "İ" lower-cases to "i" plus a combining dot, so `NormalEmail` and `SignIn` refuse such an address instead of reading it as "i"; a capital sigma ending a word lower-cases to "ς"; a name is cut at 200 UTF-16 units (a halved emoji is stored as U+FFFD), not 200 characters.
- New `jsjson.ToLower`: String.prototype.toLowerCase.
- Not breaking: no product uses `account` yet; the API is unchanged and `jsjson` gains a function.

## v0.15.0 — 2026-12-14

- `ratelimit`: `Limiter.Blocked` reads a window without taking a slot, so a product can count only failed attempts: refuse a key that is `Blocked` before the work, and call `Allow` only when an attempt fails. It needs the Store to be a `Counter` (new optional interface, `Count`); `MemStore` is one, any other Store gets `ErrNoCount`.
- Not breaking: additions only; the `Store` interface is unchanged.

## v0.14.1 — 2026-12-14

- `httpx.AccessLog` logs a method net/http does not name (GET, HEAD, POST, PUT, PATCH, DELETE, CONNECT, OPTIONS, TRACE) as `other`, so a client can no longer put a long or chosen token in the log line. A product that logs WebDAV-style methods sees them as `other`.
- Not breaking: the field and its key are unchanged.

## v0.14.0 — 2026-12-13

- New `jsjson`: JSON written byte for byte as Node's `JSON.stringify` writes it (key order, escaping, numbers), for the Go ports that must answer as Node did. `Number(NaN)` is `"NaN"`; `Marshal` still writes `null`.
- Not breaking: a new package only.

## v0.13.0 — 2026-12-07

- New `usage/price`: dated AI price rows in micro-USD, with Anthropic's Claude list as `price.Claude()`; `Cost` for reports, `Meter` for allowances (a model with no price never counts as free).
- New `usage`: the usage meter (`Record`, `TurnRows`, `Check`, `Summary`, periods `Cycle`, `Window` and `Day`) over a product's store, with `MemStore` for tests.
- `agent`: `Outcome.Calls` lists each model call's usage; a call cut off before it streamed anything is still billed for what it reported.
- Not breaking: new packages, and `agent` gains fields only.

## v0.12.0 — 2026-12-07

- `httpx`: `RequestID` and `RequestIDFrom`, `AccessLog` (route pattern and status, never the path's values or the query), and the API answer writers `WriteJSON` and `WriteError` (`{"error": "<snake_case>"}` plus the product's fields; `docs/api-answers.md`).
- Not breaking: additions only.

## v0.11.0 — 2026-12-07

- `console`: `Options.Prerendered` serves pages the build wrote as HTML, `Options.NotFound` replaces the fallback page, `Options.ImmutableCacheControl` lets a CDN keep hashed files, `Redirect(origin)` sends a 308 to a fixed origin, and `ByHost` picks a handler by host.
- Not breaking: the zero values keep the old behaviour.

## v0.10.1 — 2026-12-07

- `ratelimit`: a full `MemStore` gives up a bucket to make room instead of refusing every new caller.
- `safefetch`: `Get` never returns a body cut off by its deadline as a success; it fails with `timeout`, as documented.
- `oauth/authserver`: the `invalid_redirect_uri` text names both loopback callback paths.

## v0.10.0 — 2026-12-07

- New `release`: reads a product's release notes in the one changelog format (`Parse`, `ParseSet`, `Latest`, `Highlights`, `IsUnseen`, `Anchor`) for its What's new page, MCP `whats_new` tool and MCP instructions.

## v0.9.0 — 2026-12-07

- New request safety packages: `clientip` (the caller's address behind trusted proxies), `ratelimit` (fixed clock-aligned windows over a store, `MemStore` in memory), `writecheck` (the console write check: header, `Origin`, `Sec-Fetch-Site`) and `httpx` (`Headers` for the safety headers, `Recorder` for a status-recording writer).
- New `safefetch`: fetches a user-given address without reaching private networks (checked at dial time, on every redirect).
- `account` counts through `ratelimit`; `session` and `mcpkit` use `writecheck` and `httpx`. `session.Config.Origins` now matches `Origin` in any letter case.
- Not breaking. `go vet` now asks for named fields in an `account.Rule{...}` literal.

## v0.8.0 — 2026-12-07

- New `mail`: the account mail sender (Resend over plain HTTP) for verify, reset and change-address mail; `mailtest.Recorder` for tests. The mail text stays in the product.

## v0.7.0 — 2026-12-07

- Personal sign-in, new packages: `password` (scrypt hashes), `session` (sessions by cookie or bearer, the signed-in devices list, revoke, cross-site write check), `account` (sign-up, sign-in, verify, reset and change flows) and `signin/google` (the Google sign-in handshake).

## v0.6.0 — 2026-12-07

- Chat turns, new packages: `uistream` (the AI SDK UI message stream), `agent` (the model and tool loop) and `turns` (stopping a running turn, also from another instance).

## v0.5.0 — 2026-12-06

- New `oauth/authserver`: the MCP OAuth server (metadata, registration, authorize, token, PKCE, refresh rotation, `Bearer`), over the product's store; `authservertest.Run` checks a store.

## v0.4.0 — 2026-12-06

- New `mcpkit`: the `/mcp` Streamable HTTP handler and its call log.

## v0.3.0 — 2026-12-06

- New packages: `oauth/redirect` (MCP OAuth redirect-URI rules), `signin` (session, sign-in state and next cookies), `role` (the org role names and `AtLeast`) and `console` (the embedded console handler).

## v0.2.0 — 2026-12-06

- Breaking: the module moves from `github.com/more-than-code/product-kit/go` (tag `go/v0.1.0`) to `github.com/more-than-code/product-kit/server`; change the imports and the `go.mod` line.
- `token`: bearer token minting, hashing (`Hash` raw SHA-256, `HashHex`) and shape check.
