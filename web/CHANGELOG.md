# @more-than-code/product-kit-web release notes

Newest first, in the kit's one changelog format (`server/release`). Every release before 1.0 says
whether it breaks anything; a breaking change starts with `Breaking:` and says how to move. Install
a release from its GitHub release tarball (README, "Install").

## v0.102.0 — 2027-01-01

- `data-table`: a short list at every width. `limit={3}` shows the first three rows in the table's order, then a button that opens the whole list in place: "Show 6 more", or "Show all" when the list then has pages (`pageSize`). `keep` names rows that the short list shows too, such as one still running; in the open list they page like the rest. Once opened, the list stays open.
- `data-table`: new helper `firstRows(rows, limit, keep)`.
- Not breaking: an addition only, with texts the kit already has. A table without `limit` is as before.

## v0.101.0 — 2027-01-01

- `approval`: `SaveCard`, the card of a page that an agent tool's link opens so that a person saves one proposed change (README, "Save pages"). It is the approval page's form with Save in place of Approve: the level, who it is for, what it touches, what changes from what, then one button. The same change can go to up to 16 places (`SAVE_TARGETS_MAX`), each with a tick and a result of its own; pressing again tries only the ones that failed. On a phone the button stays in view. New types `SaveChange`, `SaveState` and `SaveTarget`.
- Guard: `decision-page` knows `SaveCard`, so a page that shows it must stand alone.
- The kit's own text has 20 new texts for this (`save` and those that start with `save_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: nothing changes on a page that does not use the card.

## v0.100.0 — 2027-01-01

- `chat`: a card for a bigger job that the person answers on its own page (README, "A change the agent prepared"). `review` in a `ChatActionRecord` is that page's path: the card then has one button, Review, which opens it in a new tab, in place of Confirm and Cancel. An address that is not a path on the product's own site is refused, and the card has no button.
- `chat`: three new states, `approved`, `declined` and `withdrawn`, with the product's own text. `ChatActions` takes `read`, which the card asks while such a request waits: when the person comes back to the tab, and every 10 seconds while it is in view. After `approved` the agent's follow-up starts. `ChatActions.refresh(id)` asks at once.
- The kit's own text has 6 new texts for this (`chat_action_approved`, `chat_action_declined`, `chat_action_withdrawn`, and those that start with `chat_action_review`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a record without `review` looks and works as before. Code that lists every `ChatActionState` by name, such as a `Record<ChatActionState, …>`, needs the three new ones.

## v0.99.0 — 2026-12-31

- `terminal`: a new entry for a shell on a server that the person types in, on a computer or a phone (README, "Terminal"). The product moves the bytes; the kit draws them, reads the keys, fits the terminal to its box and above a phone's keyboard, and has a row of keys that a phone lacks.
- What the server sends is only drawn: no link, no clipboard, no title, no change of colours, and a program that asks gets only fixed texts and numbers. The terminal limits repeat counts in output. Pasted text loses its control characters, and text with line breaks is shown and asked about first, unless the program asked for paste marks.
- It needs `@xterm/xterm` `6.0.0`, exactly, a new optional peer: only a product with a terminal installs it.
- The kit's own text has 16 new texts for this (`terminal_*`), in English and Simplified Chinese. A product with another language adds them to its `kit` file (the README has them in Traditional Chinese); until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: an addition only.

## v0.98.0 — 2026-12-29

- `section-nav`: a long tab lists its sections too (README, "Long pages"). `<SectionNav inTab>` around the sections of one tab draws the list from three sections on; around a page it stays five. New export `SECTION_NAV_MIN_IN_TAB`.
- `section-nav`: in a tab that is hidden but still in the page, as the kit's `Tabs` keep it, it leaves the address alone. Until now it could put a section of the hidden tab there.
- The rule for pages with tabs changes with this: until now such a page got no list. Put `SectionNav` in each tab that has three or more titled sections and does not fit on one computer screen. The guard does not check it.
- Not breaking: additions and a fix, no page changes by itself.

## v0.97.1 — 2026-12-29

- `section-nav`: in the sidebar, the entries under a group's heading are indented from it, so the levels are easy to tell apart. A list without headings of its own looks as before, and so does the "Jump to" menu.
- `section-nav`: a sidebar taller than the window scrolls itself to the entry it marks when that one changes. Until now the mark could be out of view.
- Not breaking: fixes only, no prop changed.

## v0.97.0 — 2026-12-29

- `server-settings`: a new entry for the page behind one section of a product's server settings (README, "Server settings"). `ServerSettings` shows where each value comes from and what counts without it, locks what the server holds in place, never shows a secret, and has one Save that lists every change and marks one that raises a limit. `settingText` writes a value for the section's row on the main page. It shows what `server/settings` answers.
- The kit's own text has 52 new texts for this (`server_setting_*`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: an addition only.

## v0.96.0 — 2026-12-29

- `chat`: the line about keeping a visitor's conversation is short now, with a small button at its end: "Kept 30 days, may be read to improve. [Don't keep]". It stands right under `notice`, so both read as one block. On a phone the button's touch area is still 44 px high, and a screen reader still hears "Don't keep this chat". What is kept, and when, does not change.
- The line no longer says "Please leave out private details". A product that keeps visitors' chats says it itself, for example in `placeholder`: "Ask a question, no private details".
- The kit's own text has 1 new text for this (`chat_keep_button`) and a shorter `chat_keep`, in English and Simplified Chinese. A product with another language adds the first and shortens its own `chat_keep`; until then the button shows in English there, and the guard's `i18n` rule lists it if the product passes `kit`.
- Not breaking: no prop changed.

## v0.95.0 — 2026-12-29

- `approval`: a new touch, `rules`, with an icon of its own (a scroll) and the name "Rules" ("规则"), for a decision about a standing instruction that AI agents follow. Until now such a page could only light up `skills`, which is for a skill. It stands last in the strip, after `skills`, and only in a product that puts it in its `touches`.
- The kit's own text has 1 new text for this (`approval_touch_rules`), in English and Simplified Chinese. A product with another language adds it to its `kit` file; until then it shows in English there, and the guard's `i18n` rule lists it if the product passes `kit`.
- Not breaking: an addition only. A product with a full table of its own over every `ApprovalTouch` adds `rules` to it, or it does not compile.

## v0.94.0 — 2026-12-29

- `chat`: in a landing site's frame (`closeTo`), a link to a page of that site changes the site's page and the chat stays open, when the site runs the script of `site/v0.7.0`. With an older site it opens a new tab, as before.
- `chat`: `ChatSession.load()` also shows a reply that was still being written when the page changed: the question at once, and the reply when it is whole. Needs `server/v0.81.0`.
- `chat`: in a landing site's frame, `dictation` shows its microphone only when the site's script has answered, and stops when the site closes the panel.
- Not breaking: additions only. `dictation` in such a frame could not work before, because the frame blocked the microphone.

## v0.93.1 — 2026-12-29

- `chat`: the page gets its full width back when `ChatPanel` was open beside it, the window was made narrower than 1024 px and the chat was closed. Until now it stayed squeezed, with an empty strip on the right, until a reload. A chat opened in a narrow window that is then made wider no longer covers the page, and closing it leaves no thin strip. The panel's room is now a right padding on the root element (`html`) instead of `body`.
- Not breaking: a fix only. A product whose own CSS or test reads the padding on `body` looks at the root element instead.

## v0.93.0 — 2026-12-29

- `chat`: a limit says which one it is. `chat_resting` with a time says that today's budget for answers is used up, `chat_network_limit` that the network has reached its messages for the day, and `chat_limit` without a time that this chat is full and a new one helps, with no Try again. Other limits read as before, and `problemText` still comes first.
- The kit's own text has 3 new texts for this (`chat_limit_budget`, `chat_limit_conversation`, `chat_limit_network`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only.

## v0.92.0 — 2026-12-29

- `report-card`: `copyPicture(file, { maxBytes })` makes a small JPEG copy of a picked picture in the browser, for a product that shows people the pictures they sent (README, "Report card"). At most 2,000 pixels on the longer side, the right way up, on white where the picture is transparent, and within the size given. It answers `null` when that is not possible, so the report goes without a copy. `server/feedback`'s `CheckCopy` checks it.
- `report-panel`: an addition in `ReportList` shows its pictures under its note, when the product gives them as the `pictureList` of a `SentAddition` and the list has its `pictures` words. `pictures` of an addition stays the count.
- Not breaking: additions only.

## v0.91.1 — 2026-12-29

- `markdown`: a bare address in Chinese or Japanese text ends before a full-width mark such as `。`, `，` or `）`, or a typographic one such as `”`, `…` or `—`. Until now the link took in the mark and the words after it, so it was broken. An address with Chinese letters in its path stays whole, and `<https://…>` and `[text](https://…)` are as before. An address that really holds such a mark is written in one of those two forms.
- Not breaking: a fix only.

## v0.91.0 — 2026-12-29

- `live-output`: a new entry. `LiveOutput` shows what runs on a server while it runs: it reads from the product's own API with an `OutputReader`, follows the newest output until the person scrolls up, and catches up after a lost connection. Its body is `CommandOutput` (commands, how each ended and what it printed) or `LineOutput` (the lines of a log). Output is only ever text: terminal codes are removed and hidden characters are made visible (README, "Live output").
- The kit's own text has 27 new texts for this (those that start with `output_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only.

## v0.90.0 — 2026-12-29

- `host-card`: a new entry. `HostCard` shows what a server is at a glance: its provider and place, its CPU, RAM and disk side by side with an optional usage bar each, then lines such as processor and system. Without a known provider the machine's own name leads (README, "Host card").
- `meter`: a new entry. `Meter` is one thin usage bar with what it says in words under it, for a page or card of your own (README, "Meter").
- Not breaking: additions only.

## v0.89.0 — 2026-12-29

- Breaking: `help-page`: `HelpPage` shows a button to the person's reports beside the one to their chats, in place of the list under the form, where it was hard to reach. `reports` is now a link (`{ href, label }`) and `reportsTitle` is gone. To move: put the `ReportList` on a page of its own (README, "Help and feedback, My reports and My chats") and pass its address.
- `report-card`: `ReportAdditionCard` on a closed report keeps "send as a new report" as its button when that failed or reached the limit, and gives the focus back. Until now the next try went out as an addition to the closed report.

## v0.88.0 — 2026-12-29

- `chat`: for a visitors' chat over `server/visitorchat`, `ChatSession.load()` shows the conversation again after a reload or on the site's next page (README, "A visitor's conversation after a reload").
- `chat`: when the server keeps conversations, `Chat` says so above the box, with the days and the button "Don't keep this chat", and says what came of it: not kept once the server confirmed it, too late, or not gone through. `session.keep`, `keepDays`, `forget()` and `keepFields` are the same for a page of your own, and `keepLate` is the product's words on how to have a chat deleted. Without `load()` nothing shows and the requests are as before.
- The kit's own text has 6 new texts for this (those that start with `chat_keep`), in English and Simplified Chinese. A product with another language that keeps visitors' chats adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only.

## v0.87.0 — 2026-12-29

- `report-panel`: `ReportList` shows what a person added to a report later, under its text, each with its date and how many pictures went with it. Until now a sent addition was shown nowhere, so it looked lost. A product returns them as `additions` of a `SentReport`, oldest first, gives the list the words (`additions`), and calls the `reload` of its `actions` after one was sent.
- `report-card`: a picture can be pasted into `ReportCard` and `ReportAdditionCard`, and so into the form of `ReportPanel`, with the same limits as a picked one. Text still goes to the text field. `pastePicturesHint` (`pasteHint` in the panel's `pictures`) says so beside the button, where there is a mouse.
- Not breaking: additions only. Pasting works without a change in the product wherever the card has the button that picks pictures.

## v0.86.0 — 2026-12-29

- `dictation`: a new entry. `DictationButton`, `DictationStatus` and `Dictation` put a microphone on a text field: the words show as they are said, by the browser's own speech recognition, with no service and no server part.
- `chat`, `report-card`, `report-panel`: a new prop `dictation` (`true`, or `{ lang }`) puts the microphone in the chat box, the report's title and details, and the note to a sent report. It is off by default. Before turning it on, say on the privacy page that the browser's maker may process the sound (README, "Dictation").
- The kit's own text has 10 new texts for this (those that start with `dictation_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: without the prop nothing changes.

## v0.85.0 — 2026-12-29

- Breaking: `guard` has two new rules, on for every product, so its guard test fails until its pages follow them. `page-trail`: a page below a main page shows its fixed place with `Breadcrumbs` (README, "Breadcrumbs"). `long-page`: a page with five or more sections lists them with `SectionNav` (README, "Long pages"). To move: list the main navigation's pages and the pages outside the app in the new option `topPages`, add `Breadcrumbs` to the others and `SectionNav` to the long ones. A page that has to wait, or a dashboard's tiles, is an `allow` entry with its reason: `page-trail:<file>`, `long-page:<file>`.
- `breadcrumb`: below 640 px `Breadcrumbs` is one link, 44 px high, to the page above, with an arrow. When nothing above is a link it is that text. From 640 px it looks as before, and a link is underlined under the pointer. No prop changed.

## v0.84.0 — 2026-12-29

- The header's right side holds icons only: the assistant, the bell, the account, in one size, each with a spoken name and a tooltip (README, "The header's icons").
- `app-shell`: `AppShell` takes `assistant` (`{ label, icon, open, onclick }`), the button that opens the product's assistant. Without it nothing shows.
- `account-menu`: the button is the avatar alone at every width. The name, which stood beside it from 640 px, is the button's tooltip and stays at the top of the menu.
- `notifications-bell`: the bell has a tooltip, the same words as its spoken name.
- `help-page`: a new entry. `HelpPage` arranges Help and feedback: the title with a button to the person's chats, the report form, the sent reports. `ChatsPage` lists the person's own chats, with Open, and Delete that asks first.
- `chat`: `ChatPanel` takes `pages`, links under the intro such as "My chats" and "Send a report". A link to a page of the product closes the panel where it covers the page (below 1024 px) and leaves it open beside the page.
- The kit's own text has 8 new texts for this (those that start with `chats_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking for code: no prop changed. It is a change of look: `AccountMenu` no longer shows the name in the header, with no setting to keep it. A product test that reads the name there reads the button's `title`, and a product's own code that closes `ChatPanel` after a link comes out.

## v0.83.0 — 2026-12-29

- `org-switch`: the person's own account shows by its name alone, "ann@example.com" where it was "Your account (ann@example.com)". The name to give is what they first signed up with, the main email address, or the account's unique username after a sign-up with GitHub (README, "Organizations"). Forms that name an organization still take the stored unique name. `move-project` and `account-deletion` still say "Your account (…)", and an account without a name is "Your account" as before.
- `org-switch`: a name longer than the switch ends in "…".
- Not breaking for code: no prop changed. A product test that reads "Your account (ann)" in the switch changes.

## v0.82.0 — 2026-12-28

- `approval`, `consent`: a decision that waits opens compact, so that on a phone most of them fit on one screen with both buttons in view (README, "Compact by default"). A row above the buttons, "Show everything", brings back the full page, and that device keeps opening them in full until the person presses "Show less". The level, who it is for, what it touches, everything that changes, the warnings and the buttons always show. Left out are the whole story, the sentences of the rows where nothing happens, how long it lasts in detail (kept at level High), the agent's own words and the pending `statusText`, which screen readers still get.
- `approval`: `ApprovalView` does the same for a decision page with a form of its own, and `ApprovalMore` holds what a product adds that the person can do without. A page made of the parts looks as before until it uses `ApprovalView`.
- The kit's own text has 3 new texts for this (`approval_label`, `approval_show_all`, `approval_show_less`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking for code: no prop changed. It is a change of behaviour: `ApprovalCard` and `ConsentCard` look different by default and have one more button. A warning that a product has only in a pending `statusText` moves to `hint`, and what only a `story`'s `act` or `next` says also goes in `ApprovalEffects` or `hint`. A product test that reads what is left out presses the row first (`[data-slot=approval-view-toggle]`).

## v0.81.0 — 2026-12-28

- `project-people`: a new entry, the web half of `server/project` (README, "A project's people"). `ProjectPeople` shows who can open a project and as what, and lets those who manage it add people, change roles and remove; everybody else can leave. `ProjectVisibility` opens a project to its organization or makes it private, and asks first. `MemberList` shows an organization's members, with an email only where the answer has one. `AccountToOrg` turns the person's own account into an organization; `ProjectPeople` offers the same when a project is in an account.
- `handle-field`: `orgErrorText` has a sentence for `not_personal_org`.
- The kit's own text has 73 new texts for this (those that start with `convert_`, `people`, `person_`, `project_error_`, `role_` and `visibility`, and `members` and `org_error_not_account`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only.

## v0.80.0 — 2026-12-28

- `chat`: `Chat` takes `closeTo`, the origin of a landing site that shows the page in the `SiteChat` frame of the kit's `site` package (`site/v0.5.0`). Escape in the chat then tells that site to close its panel; a key pressed inside a frame does not reach the site by itself.
- Not breaking: an addition.

## v0.79.0 — 2026-12-28

- `chat`: `ChatAction`, a card for a change the agent prepared and the person decides (README, "A change the agent prepared"): what it is, how serious, what it touches, where, one row for every field it changes, then Confirm and Cancel; afterwards how it ended. `ChatActions` holds the cards of one chat beside its `ChatSession`: it posts Confirm and Cancel through the product's own functions, takes the product's passkey step when the server asks for one, and lets only the newest card be decided. The kit holds and runs no change.
- `chat`: `ChatSession.followUp(actionId)` asks the agent for one more reply that the person did not type, such as what came of a change. The request is `{ turn_id, action_id }`: no words, the server writes the note. A stored note carries `metadata.followUp` and is not shown. `ChatSession.idle()` waits for the end of a running reply.
- `chat`: a waiting card that is taller than the conversation opens at its top, not at its buttons.
- The kit's own text has 29 new texts for this (those that start with `chat_action_` and `chat_follow_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only. A product that starts no follow-up sends and shows what it did.

## v0.78.0 — 2026-12-27

- Comments and examples name no product. No code changed.
- `profile`: a new entry, `ProfileCard`, where a person changes their picture and the name others see (README, "A person's profile"). They pick a photo, move and zoom it under a circle, and the browser sends a JPEG of 256 by 256. The server's half is `server/profile` (`server/v0.73.0`).
- `account-menu`: `avatarUrl` can be a path on the app's own origin, such as `/api/users/7/picture?v=2`, for a picture the product keeps itself. A path that leads to another host is refused as before. `Avatar`, the round picture or initial, can be used alone. A name that starts with an emoji shows the whole emoji, and a picture that is not square is cut, not squeezed.
- The kit's own text has 21 new texts for this (those that start with `profile_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: additions only. A product whose API already answers a path as `avatarUrl` showed the initial until now, and shows the picture from this version.

## v0.77.0 — 2026-12-27

- `report-panel`: `ReportList` is a short list now, also in `ReportPanel`: each report is one row with its title, kind and date, and a press opens it in place to its whole title, text, pictures and `actions`. Several can be open. What a report holds is made when it is first opened and stays while it is folded, so an open form in `actions` keeps what was typed. "Show older reports" works as before and puts the focus on the first new row.
- Not breaking for code: no prop or word changed. It is a change of behaviour: a report's text and `actions` are not on the page until the person opens it. A product test that reads them, or presses a button in `actions`, presses the row first (`[data-report=toggle]`), and a state that `actions` shows, such as what was added, shows only in an open report.

## v0.76.0 — 2026-12-27

- `chat`: a new entry, the chat with a product's agent (README, "A chat with the product's agent"): `ChatSession` reads the stream of `server/uistream`, stops a reply and tries a failed one again; `Chat` shows the conversation and the box; `ChatPanel` puts it beside the page, or over the whole screen on a phone. It says how each reply ended: refused, stopped, out of time, too long, failed, or held back by a limit. A reply shows no picture and opens only the links the product allows.
- `ai` (`^7.0.14`) is a new optional peer dependency, for `chat` only.
- The kit's own text has 20 new texts for this (those that start with `chat_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: nothing else changed.

## v0.75.0 — 2026-12-27

- `sign-in`: when an outside sign-in is refused because its address already has an account (`sign_in_first`), `SignInCard` says what to do next (README, "An address that already has an account"). `signInFirst={{ provider, opensMethods }}` names the way in that was refused and, when the product opens its Sign-in methods page after this sign-in, says so: "Sign in below the way you did before. We then take you to “Sign-in methods”, where you can add GitHub." It is a blue notice now, on `SignUpCard` too, not a red error: nothing went wrong.
- `sign-in`: the sentences for `sign_in_first` and `identity_conflict` name the page “Sign-in methods”, no longer "Settings", which not every product has. A product with its own text for `signin_error_first` or `signin_error_identity_conflict` checks what its page is called there.
- `sign-in-methods`: `SignInMethodsHelp`, the explanation for a product's help page (README, "The help text"): one account can have several ways in with different email addresses, the same button opens the same account on the sign-up page too, how to add one, that the main email is the one shown, and that two accounts can't be merged. `SignInMethodsCard` takes `helpHref` and links to it.
- The kit's own text has 12 new texts for this (`signin_first_opens`, `signin_first_with` and those that start with `methods_help`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `signInFirst` says it in general words, "then add this sign-in under “Sign-in methods”".

## v0.74.0 — 2026-12-27

- `sign-in-methods`: `SignInMethodsCard` takes `onaddemail`, so a person who signs in with Google, GitHub or Apple and has no password can add an email address, a different one if they like, with a password (README, "A second email with a password"). The added address shows as "Second email", with Remove (`AccountMethods.added_email`). It needs `server/v0.67.0`.
- `sign-in`: `SetPasswordCard` takes `purpose="add"` with `methodsHref`, for the page that link opens. `accountErrorText` knows the code `has_password`.
- The kit's own text has 12 new texts for this (those that start with `methods_email` and `signin_add`, `signin_error_added_taken` and `signin_error_has_password`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `onaddemail` looks as before.

## v0.73.0 — 2026-12-26

- `approval`: `ApprovalChoices`, what one connected app may save without asking: a closed line that says how it stands, and a switch for each area under it, for the connect screen and for each app in Settings (README, "The choices of a connected app"). It goes with `Choices` in `server/v0.66.0`. `withoutAsking` gives the list a form or a JSON body sends.
- `approval`: an `ApprovalSwitches` item takes `locked`, a row that always asks and has no switch, and the component takes `name`, to post the kinds that are off with a form.
- `approval`: `ApprovalCard` takes `choices`, one line with a link to the app's choices in Settings, shown once a change is approved.
- The kit's own text has 8 new texts for this (`approval_always_asks` and those that start with `approval_choices`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: switches and cards without the new props look as before.

## v0.72.0 — 2026-12-26

- `sign-in`: on a busy day the cards ask for a person instead of turning everybody away (README, "A check on a busy day"). `SignUpCard`, `ForgotPasswordCard`, `SignInCard` and `SetPasswordCard` take `humanCheck={{ siteKey }}`. When the server answers `human_check_needed`, the card shows Cloudflare Turnstile's box and sends the form again by itself; `onsubmit` and `onresend` then get a `humanToken`, which the product passes to `account.WithHumanToken`. Needs `server/v0.65.0`.
- `human-check`: `HumanCheck`, the same box for a form of the product's own.
- A Content-Security-Policy needs `https://challenges.cloudflare.com` in `script-src` and `frame-src` on pages with `humanCheck`.
- The kit's own text has 4 new texts for this (`human_check` and those that start with `human_check_error`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `humanCheck` behaves as before.

## v0.71.0 — 2026-12-26

- `approval`: `ApprovalCard` takes `texts`, the texts of more than one line that a change sets (README, "Long texts"). A long comparison starts closed, as a row above the buttons that says how many lines change and that the person has not opened it; it opens under the buttons, which stay at the top while they read. A short one is shown open.
- The kit's own text has 5 new texts for this (those that start with `approval_text`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `texts` looks as before.

## v0.70.0 — 2026-12-26

- `sign-in`: `SignUpCard` takes `tellsOwner`, for a product whose server mails the owner of a taken address how they sign in (`TellOwner` in `server/v0.64.0`). The text after sending is then: "We’re sending an email to {email}. If the address is new here, it has a link to choose your password. If it already has an account, it says how to sign in." Set it only once the product sends that mail: before that the sentence is untrue.
- `sign-in`: `accountErrorText`, and so every card, knows the code `sign_ups_full`: "Too many sign-ups right now. Try again later." Answer with it when a sign-up is refused with `RateLimited.Everyone`.
- A wait of more than 90 minutes is shown in hours: "Try again in 14 hours", not "840 min".
- The kit's own text has 3 new texts for this (`signin_signup_sent_owner`, `signin_error_sign_ups_full`, `signin_error_limited_hours`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `tellsOwner` reads as before.

## v0.69.0 — 2026-12-26

- Breaking: `impact` is required on `ApprovalCard` and `ConsentCard`, so every decision page shows how serious it is and what it touches. To move: write one table in the product that turns a stored request into its `ApprovalImpact`, and pass it (README, "The level and the touches").
- Breaking: the guard has a new rule, `decision-impact`, on by default: a route page that shows `ApprovalWho` for a form of its own shows `ApprovalLevel` and `ApprovalTouches` too. To move: draw both beside it, or allow `decision-impact:<file>` with the reason.

## v0.68.0 — 2026-12-26

- `approval`: `ApprovalStory`, the whole story of a decision as a small flow: who asked, the decision everything waits for, what it makes possible, and what the agent says comes next, dashed because nobody checked it (README, "The whole story"). `ApprovalCard` and `ConsentCard` take `story`; on `ApprovalCard` it stays after the decision, in its new state.
- The kit's own text has 13 new texts for this (those that start with `approval_story`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `story` looks as before.

## v0.67.0 — 2026-12-26

- One order for the ways to sign in, in every product: Google, Apple, GitHub, then email. `SignInCard` and `SignUpCard` had GitHub first. `SignInMethodsCard` has the password last, and `providers` only says which sign-ins the product offers: their order there changes nothing. `signInMethodsText` answers "Google, Password" where it had "Password, Google"; a product's test that reads that text needs the new one.
- `sign-in`: the "Continue with GitHub" button has GitHub's logo.
- `sign-in-methods`: each row has an icon: Google's and GitHub's logo, a key for the password, and a plain sign-in icon for Apple, whose rules allow its logo only inside its own button. A Content-Security-Policy needs `data:` in its `img-src` on this page too, as on the sign-in page.
- Not breaking.

## v0.66.0 — 2026-12-26

- `approval`: a decision page shows at a glance how serious it is and what it touches (README, "Approve pages"). `ApprovalCard` and `ConsentCard` take `impact`, and `ApprovalLevel` and `ApprovalTouches` draw the same alone: Low, Medium or High as a colour, a shape and a word, and a fixed strip of icons with the untouched ones struck out. The product works it out from the stored request; the agent that asked never sets it.
- `approval`: `ApprovalEffects`, what approving does in fixed rows that say "Nothing" where nothing happens, and `ApprovalClaim`, an agent's words set apart from the facts, with who wrote them and that nobody checked. It shows characters that print nothing or turn the line around as their codes.
- They need `--color-success` and `--color-warning` in your `app.css`, as the `Badge` tones do; without `--color-success`, Low is grey.
- The kit's own text has 18 new texts for this (those that start with `approval_claim`, `approval_effects`, `approval_level`, `approval_nothing`, `approval_touch` and `approval_untouched`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without `impact` looks as before.

## v0.65.0 — 2026-12-25

- New `comments` entry: `CommentPanel`, a record's comment threads with a box for a new one, answers, Close and Reopen; `CommentButton`, the button with the open count beside a line; and `createComments`, the state both share, over the product's six routes (README, "Comments beside a record"). A changed line says so, and comments on a line that is gone are listed apart. They read what `comments` of the Go module answers.
- The kit's own text has 36 new texts for this (those that start with `comment`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.64.0 — 2026-12-25

- `sign-in`: `SignInCard` and `SignUpCard` have Apple's button, "Continue with Apple", when `methods.apple` is on and the product passes `apple`: its two logo files from Apple, and `href` or `onstart` (README, "Email accounts: the sign-in pages"). It goes with `server/signin/apple` (`server/v0.60.0`). `SignInMethodsCard` names Apple.
- The kit's own text has one new text, `signin_apple`, in English and Simplified Chinese. A product with another language adds it to its `kit` file; until then it shows in English there, and the guard's `i18n` rule lists it if the product passes `kit`.
- Not breaking.

## v0.63.0 — 2026-12-25

- New `version-history` entry: `VersionList`, a record's saved versions with who saved each, when and why, with Compare and Restore on the row, and `VersionCompare`, what changed between two of them, which the person picks (README, "A record's versions"). They show what `versions` of the Go module answers.
- The kit's own text has 22 new texts for this (`agent`, `by_agent`, and those that start with `version`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.62.0 — 2026-12-25

- New `sign-in-methods` entry: `SignInMethodsCard`, the ways to sign in to an account, with Add and Remove, and `signInMethodsText` for the Settings row that opens its page (README, "Sign-in methods"). It needs `server/v0.58.0`. The Settings rule puts the row after Password in the Account group.
- `sign-in`: `accountErrorText`, and so `SignInCard`'s `refusal`, has a sentence for `sign_in_first`, `identity_unverified`, `identity_conflict`, `identity_taken`, `wrong_account`, `proof_needed` and `last_method`, which read "Something went wrong" before.
- The kit's own text has 26 new texts for this (those that start with `methods_`, and seven `signin_error_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.61.0 — 2026-12-25

- New `text-diff` entry: `TextDiff`, what changed between two versions of a text, line by line in one column, with long unchanged runs folded and, with `words`, the changed words marked (README, "What changed between two texts"). The text is only ever shown as text, with characters that show nothing (zero-width, text-direction, tag characters) as their codes. It needs `--color-success` and `--color-warning` in your `app.css`, as the `Badge` tones do.
- The kit's own text has 6 new texts for this (those that start with `diff_`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.60.0 — 2026-12-25

- New `users` entry: `UserList`, the list on a product's Users page, which only the product's owner sees: everyone with an account, newest first, with search and sorting in the browser, and badges for the owner, you, a blocked account and one about to be deleted (README, "The Users page"). A product adds its own columns, a note under a name and row actions. The owner check on the server is `server/owner` (`server/v0.56.0`).
- The kit's own text has 18 new texts for this (`actions`, `more_actions`, and those that start with `user_` or `users`, with `user` and `users`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.59.0 — 2026-12-25

- New `limits-card` entry: `LimitsCard`, how much a person has used of what they may have, one bar for each limit, amber from 80 % and red when full, with what helps under it (README, "The limits card"). It shows what `limits` of the Go module answers, for the person, or for operators about the server. It needs `--color-warning` in your `app.css`, as the `Badge` tones do.
- The kit's own text has 5 new texts for this (`limits_full`, `limits_near`, `limits_no_max`, `limits_resets`, `limits_title`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.58.0 — 2026-12-25

- New `app-footer` entry: `AppFooter`, the line at the foot of an app's pages with the product's links and its contact email (README, "The contact email in the footer"). It goes in `AppShell`'s `footer`, in a side menu's `Sidebar.Footer`, or under a sign-in card. The address is the product's own.
- Not breaking.

## v0.57.0 — 2026-12-24

- `native-select`: `selectClass` puts classes on the select itself, so it can match the height and background of the input beside it (README, `/native-select`). `class` stays on the wrapper. The arrow's room, and the 44 px height and 16 px text below 640 px, hold when it is an input's class.
- Not breaking: a select without `selectClass` looks as before.

## v0.56.0 — 2026-12-24

- New `verified-badge` entry: `VerifiedBadge`, the check mark after a verified organization's name, with a tip that says what was proved (README, "Organizations").
- `org-switch`: an organization takes `verified`, and the badge of the current one shows beside the switch. `approval` and `consent`: `who.verified` shows it after the organization a decision is for.
- `handle-field`: `verified` says that the badge does not go along to another name, or, for `false`, that a verified organization can still take the name (leave it out in a product without verified names), and `orgErrorText` has a sentence for each refusal of a takeover (`server/handle`'s `Verifier`).
- `help-tip`: `HelpTip` takes an `icon` in place of the question mark.
- The kit's own text has 11 new texts for this (`verified`, `verified_by`, `verified_github`, `org_name_verified`, `org_name_rename_unverified` and six `org_error_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: nothing changes until a product passes `verified`.

## v0.55.0 — 2026-12-24

- New `refresh-button` entry: `RefreshButton`, a button for a page header that reads the open page again in place (README, "A Refresh button"). It calls the product's own read, shows that it runs, and says how it ended, also to a screen reader.
- The kit's own text has 4 new texts for this (`refresh`, `refresh_failed`, `refreshed`, `refreshing`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking.

## v0.54.0 — 2026-12-24

- `markdown`: `images` also takes a function that decides each image, as `link` does each link: show it (from another address if the product says so), link to it, or name it, with a label of the product's own (README, `/markdown`). Only the function can show a small PNG, JPEG, WebP or GIF written in the text (`data:`); SVG never shows that way.
- `markdown`: an image in bold or italics inside a link no longer makes a link within the link.
- Not breaking: `link` (the default), `omit` and `allow` are as before.

## v0.53.0 — 2026-12-24

- `sign-in`: `SignUpCard` takes an `agreement`, a box to tick before an account is made, such as an age limit and the terms (README, "Email accounts"). Until it is ticked the form and the provider buttons call nothing, and a press says why (`agreementError`). `agreementMissing` opens the page with the box marked.
- `sign-in`: `SignUpCard` has `SignInCard`'s Google and GitHub buttons (`methods`, `googleHref` or `ongoogle`, `githubHref` or `ongithub`) and shows what a page was opened with (`error`, `refusal`, `contact`).
- `sign-in`: "Continue with Google" follows Google's branding rules on both cards: Google's current logo, and Google's light or dark button colours in place of the product's, also when it is the only way in. A product that shows Google on `SignInCard` sees the change once it upgrades. A Content-Security-Policy needs `data:` in its `img-src` for the logo.
- The kit's own text has 1 new text for this (`signin_agreement_missing`), in English and Simplified Chinese. A product with another language adds it to its `kit` file; until then it shows in English there, and the guard's `i18n` rule lists it if the product passes `kit`.
- Not breaking: a `SignUpCard` without the new props is as before, except that a sign-up rule's refusal (`signup_…`) shows as information, as on `SignInCard`.

## v0.52.0 — 2026-12-24

- Breaking: `ApprovalCard` and `ConsentCard` need `who`: who the decision is for, who it affects, and in what role the person decides, shown as three lines above the buttons (README, "Approve pages"). To move: pass `who` on each card. On `ConsentCard` it replaces `actsAs` and `actsAsLabel`, whose value goes in `who.account`.
- Breaking: the guard has a new rule, `decision-page`, on by default: a page that shows either card, or `ApprovalWho`, stands alone. To move: write one function that names those pages, have the layout draw them without the app around them, and pass it to `checkKitGuard` as `bareRoutes`.
- `app-shell`: `bare` leaves only the brand and the page.
- `approval`: new `ApprovalWho`, the three lines on their own, for a decision page with a form of its own. `ApprovalCard` takes a `note` to bind (with `noteLabel` and `noteMaxLength`), so a review needs no dialog.
- The kit's own text has 6 new texts for this (`approval_affects`, `approval_as`, `approval_for`, `approval_not_for`, `note_optional`, `project`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.

## v0.51.1 — 2026-12-24

- `clamp-text`: from 640 px a `ClampText` column in a table with many columns stays readable: as wide as its longest text, up to 224 px. It could shrink to about the width of its heading.
- Not breaking: a product drops any `min-w-*` it set on the column for this.

## v0.51.0 — 2026-12-24

- New `clamp-text` entry: `ClampText`, a description in a table row cut to two lines with "…", so rows stay even (README, "Long text in rows"). When it is really cut, hover, a tap, Enter or Space shows all of it. From 640 px a shorter text keeps the height of two lines; below that it takes only what it needs.
- `data-table`: with `onrowclick`, each cell whose click opens the row carries `data-opens-row`. A click or a tap on a `ClampText` there opens the row.
- Not breaking: `HelpTip` shares its code with the new entry and works as before.

## v0.50.0 — 2026-12-24

- `data-table`: a column takes a `tip`, what the column means, shown behind a help icon beside its heading (README, "Heading tips"). Hover, a tap, Enter or Space opens it. Below 640 px, where stacked rows hide the headings, one "About the columns" button above the rows opens every column's tip.
- New `help-tip` entry: `HelpTip`, that icon on its own, for a title, a field or a plain `Table` heading, and `ColumnTips`, the phone button for a plain `Table`.
- `table`: with `stackLabels`, a screen-reader-only heading that also holds a `HelpTip` still adds no label to its cells.
- The kit's own text has 2 new texts for this (`about_column`, `about_columns`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a table without a `tip` is as before.

## v0.49.1 — 2026-12-24

- `report-panel`: the way in is a row in Settings, in a "Help and feedback" group, no longer an icon beside Settings in the side menu (README, "Report button" and "Settings pages"). Move it there and drop `ReportButton` from the menu.
- `confirm`: one long unbroken name (a file, an env key, an image) wraps in the title, the message and a type-to-confirm label; it was cut off at the dialog's edge.
- `alert`: the text column never grows past the box, so a long name wraps in `Notice`, `ErrorState` and a plain `Alert` too, where it was cut off on a phone.
- Not breaking: a product drops any wrapping it added around these. For `report-panel` only the README and a comment change; `ReportButton` and `ReportPanel` are as before.

## v0.49.0 — 2026-12-24

- `sign-in`: `SignInCard` has a "Continue with GitHub" button (`methods.github` with `githubHref` or `ongithub`), and `refusal`, the code a sign-in was refused with: by invitation, closed, today's places taken, and blocked with your `contact` address (README, "Email accounts"). `accountErrorText` has the sentences of `server/signup` and `server/standing` too.
- New `account-deletion` entry, the web half of `server/standing`: `DeleteAccount`, the page behind Settings' "Delete account" row (what goes, which organizations are in the way, a typed confirmation, the date), and `AccountDeletionWait`, the page with "Keep my account" (README, "Deleting an account").
- The kit's own text has 30 new texts for this (`deletion_…`, `signin_github`, `signin_contact`, `signin_error_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a card without the new props is as before.

## v0.48.0 — 2026-12-23

- `notice`: new `NoticeList`, for a page's standing notice with many lines (README, `/notice`). What needs action stays in view, each item with its own advice, the first 3 and then "Show 4 more". What is only information folds into one line with a "Show details" button. With nothing to act on it is quiet, not a warning, and with nothing at all it draws nothing.
- The kit's own text has 3 new texts for this (`hide_details`, `show_details`, `show_more`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: `Notice` is as before.

## v0.47.0 — 2026-12-23

- `tip-card`: `TipCard` takes a `title` and `actions`, for a card that introduces a feature the first time: a heading beside the icon (`level` 2 or 3), the text under it, and one or two kit buttons that wrap when their labels are long (README, `/tip-card`). With a title the card is a region named by it, not a live message.
- Not breaking: a tip without a `title` is as before. `title` was passed on as the HTML attribute until now, a tooltip; no product used it.

## v0.46.0 — 2026-12-23

- New `section-nav` entry: `SectionNav`, the list of a long page's sections (README, "Long pages"). Where the page's column is 880 px or wider it is a sidebar that stays in view; below that, one "Jump to" menu that sticks to the top. It marks the section in view, gives each section a link of its own (`#repositories`) and lands on it, and draws nothing for fewer than five sections.
- The kit's own text has 2 new texts for this (`jump_to`, `on_this_page`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a new entry only.

## v0.45.0 — 2026-12-22

- New `bar-list` entry: `BarList`, a few values to compare in the order given, each with a name, its value as text and a thin bar on the scale you set with `max` (README, "Bar list"). A row can have a muted `note`, a short `tag` and a `tone` that marks it; a row without an `amount` shows a dashed outline and your words instead of a bar. A `tone` needs its colour in your `app.css`, as the `Badge` tones do.
- Not breaking: a new entry only.

## v0.44.0 — 2026-12-22

- Breaking: `guard`: `checkKitGuard` has a new rule, on by default, `page-width`: a centred column with a greatest width of its own from 448 px up (`mx-auto max-w-lg`), and `AppShell` with `width="5xl"`, are reported, so the pages of a product stay lined up. A product's guard test fails on this upgrade until each place it names is moved or listed. To move: put the page in `PageBody`, or set `AppShell`'s `width` to `wide` or `full` (README, "Page width"); for a page with a layout of its own, or one that has to wait, add `'page-width:<file>': '<reason and item id>'` to `allow`.
- New `page-body` entry: `PageBody`, a page's content column with its width and the space around it: `page` (768 px, the default), `wide` (1152 px) or `narrow` (448 px). Inside `AppShell` it adds no space, only what its `class` sets.
- `app-shell`: `width="wide"` (1152 px) is the new name of `6xl` and the default. `6xl` and `5xl` still work.

## v0.43.0 — 2026-12-22

- New `report-panel` entry: a person reports a problem or an idea by hand, without the product's agent (README, "Report button"). `ReportButton` is the icon button beside Settings, `ReportPanel` the drawer it opens (the whole screen on a phone) with a new report and "My reports", and `ReportList` that list, also for a page of its own: newest first, with kind, date, title, details, the pictures that went along, "Show older", and room under each report for the product's actions. Put `{#key user?.id}` around the panel, so a draft never reaches the next person on the device.
- `report-card`: `ReportCard` can pick pictures from the device (`addPicturesLabel`, `onaddpictures`), as `ReportAdditionCard` does. A `ReportPicture` can say that it is uploading or failed (`upload`), and Send waits for it on both cards. New `onedit` reports each edit. On `ReportAdditionCard` the button that picks pictures now sits above them.
- Not breaking: a new entry and additions; a report card without the new props is as before.

## v0.42.0 — 2026-12-22

- `report-card`: new `ReportAdditionCard`, on which a person adds a note, up to 4 pictures or both to a report they sent; once the report is closed it offers a new one with the same note. New `cleanNote`, `REPORT_NOTE_MAX` (4000) and `ReportAdditionStatus`.
- `report-card`: `ReportCard` has two new optional props. `addMore` puts a button on the sent card. `match` says that the report may already be known and adds a "Me too" button beside Send; type `ReportMatch`.
- Not breaking: additions only; a report card without the new props is as before.

## v0.41.0 — 2026-12-22

- `report-card`: `ReportCard` shows the pictures that go with a report, each with a remove button. New optional props `pictures`, `picturesLabel`, `removePictureLabel` and `onremovepicture`, the type `ReportPicture` and `REPORT_PICTURES_MAX` (4). The product keeps the list and sends the ones still in it, with `server/feedback`'s `SendWithPictures`.
- Not breaking: additions only; a report card without `pictures` is as before.

## v0.40.0 — 2026-12-22

- New `live` entry: `createLive({ transport })` and `live.watch(topic, onChange)` keep an open page in step with changes made elsewhere (README, "Live updates"). `onChange` runs on a signal from `server/live`, on each connect, and on a slow timer (60 s without a connection, 5 minutes with one). Bursts are folded, reads never overlap, and a hidden tab hangs up. `sseTransport(url)` listens to the product's own server.
- New `live-supabase` entry: `supabaseTransport({ url, key })` listens through Supabase Realtime. It needs `@supabase/realtime-js` (`^2.121.0`), a new optional peer that only this entry imports.
- Not breaking: new entries only. A product that does not use `live-supabase` installs nothing new.

## v0.39.0 — 2026-12-22

- New `move-project` entry: `MoveProject`, the choice of an organization and the dialog that moves a project there, on `server/org`'s `Mover` (README, "Organizations"). The dialog says how many people lose access and how many invitations and share links stop working before the person confirms, and shows what holds the project.
- `orgErrorText` also has the sentences for `project_same_org`, `project_changed` and `project_move_blocked`.
- The kit's own text has 15 new texts for this (`move_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there.
- Not breaking: a new entry.

## v0.38.0 — 2026-12-22

- New `agent-progress` entry: `AgentProgress`, what an agent is doing and for how long, on one line whose words change in place, right under the text it has written so far, and `currentAction`, which picks the words from the parts of the reply that is streaming: the call that runs now, or the last one until the answer's text starts. The same action again changes nothing but the time. For a chat that adds a row per tool call.
- Not breaking: a new entry only.

## v0.37.0 — 2026-12-22

- New `org-switch` entry: `OrgSwitch`, the current organization and the switch to another, with the person's own account first as "Your account" (README, "Organizations"). It moves only when the product changes `value`, and shows nothing for fewer than two organizations.
- New `handle-field` entry: `HandleField`, the name box of an account or organization on `server/handle`, with the rule under it and the server's refusal in words, and `orgErrorText`, the sentence for every refusal of `server/handle` and `server/org`.
- The kit's own text has 19 new texts for these (`org_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: two new entries.

## v0.36.0 — 2026-12-22

- New `sign-in` entry, the pages of email accounts on `server/account` (README, "Email accounts"): `SignInCard` (an email form, the Google button or both, as the server says), `SignUpCard` (a name and an address, no password), `ForgotPasswordCard`, and `SetPasswordCard`, the page a mailed link opens for a sign-up or a reset: it shows whose link it is and takes the new password. Each covers its own next step: "Check your email" with Send again, an address not confirmed yet, a dead link, no connection.
- `SetPasswordCard` reads the link's token from the URL fragment and takes it out of the address bar at once. Only its button uses the link up, not opening the page.
- `postAccount` makes the call and `accountErrorText` has the one sentence for each refusal. A 401 from it is a wrong password or a used link; it never sends the person to sign in again.
- The kit's own text has 49 new texts for these pages (`signin_…`), in English and Simplified Chinese. A product with another language adds them to its `kit` file; until then they show in English there, and the guard's `i18n` rule lists them if the product passes `kit`.
- Not breaking: a new entry. A product that runs the guard with `kit` sees the new texts reported until it translates them.

## v0.35.0 — 2026-12-22

- Breaking: `guard`: the `action-below-list` rule, on by default, now sees plain buttons: a `<button>` or `Button` that starts something ("Connect Gmail", "Send invite", "Delete all"), a button in a form with nothing to fill in, and a `ConnectionRow` or `ConnectionPanel`, placed after a list. It also reads a wrapper named `…Page`, `…Shell` or `…Layout` as the page itself, whatever its title, so a section under that page's own list is caught, forms included; and it reports any action after an `ActivityList`. Left alone: buttons that finish ("Save", "Approve", "Try again") or bring more ("Load more", "Show all"), by their text or translation key, icons with no text, links inside the app, and dialog footers. A list that is a value in a `<dl>` no longer counts as a list. A product's guard test fails on this upgrade until each place it names is moved or listed. To move: put the button in `PageHeader`'s `actions`, `Card.Action` or above the list (README, "Page layout"); for a place that has to wait, or a button whose words the check misreads, add `'action-below-list:<file>': '<reason and item id>'` to `allow`.
- `connection`: new `ConnectionRow`, one connection as a row for a page that lists them: name, status, description, a Connect or Reconnect button in plain sight, and a ⋯ menu with Disconnect, which asks first. It takes `ConnectionPanel`'s words and states. Not breaking: a new component.
- New `activity-list` entry: `ActivityList`, the newest few entries (5, or `limit`), then "Show all", which opens the rest in place. Not breaking: a new entry.
- The kit's own text has a new key, `show_all`. A product that passes `kit` tables to the guard's `i18n` rule sees it reported until it translates it.

## v0.34.0 — 2026-12-22

- New `tip-card` entry: `TipCard`, one tip about the product with the product's own icon (a snippet), a roll-up button with a double up arrow (`onrollup`, `rollUpLabel`), a close button (`onclose`, `closeLabel`), or both. The text is the theme's own text colour in light and dark; only the icon and the arrow take the `warning` accent. `compact` is the form for a header bar: no border or background, small text, at most two lines.
- Not breaking: a new entry only.

## v0.33.0 — 2026-12-22

- `i18n`: `createI18n` takes `kit`, the kit's own text ("Cancel", "Clear filters") in any of the product's languages, as a table or a loader that runs with the language. A text left out shows the kit's own for that language if it has one, else English. `kitEnglish` is the list to translate, typed by `KitTextKey` and `KitMessages` (README, "Translation").
- `guard`: the `i18n` rule takes `kit` too, and then reports each of the kit's texts a language still shows in English, so a kit release that adds one is noticed.
- Not breaking: optional settings and new exports. The kit's Simplified Chinese stays built in, and a product that passes no `kit` sees no change.

## v0.32.0 — 2026-12-22

- `i18n`: `LanguageSwitch` looks like a language switch: a language icon (文A) before the current language.
- `i18n`: new `LanguageLinks`, the same look for a site with one page per language, such as a landing page. Each language is a link, and it works without JavaScript. `compact` hides the language's name below 640 px, for a header with no room.
- `account-menu`: the Language row has the same icon.
- Not breaking: a changed look and a new component. `LanguageSwitch`'s `class` now goes on the box around the select and its icon.

## v0.31.0 — 2026-12-22

- New `i18n` entry, shared translation (README, "Translation"): `createI18n` holds a product's text by language, with English as the base and default, `{name}` values, `_one` and `_other` plurals, the saved choice, languages that load when chosen, dates, numbers, sizes and "2 days ago" in the language, and `errorText`, which turns an API's code into a sentence. `LanguageSwitch` is the control.
- The kit's own text ("Cancel", "Filters", "Select page") is in English and Simplified Chinese and follows the product's language at once. A label a product passes still wins. Without `createI18n` every component reads exactly as before, and the Chinese text is not downloaded. Other languages show the kit's text in English for now.
- `account-menu`: new optional `i18n` (the `createI18n` object) shows a Language row above the theme, and `languageLabel` renames it.
- `guard`: new optional rule `i18n`, off until a product passes its tables as `checkKitGuard({ i18n })`: it reports a text a language lacks, a translation naming a value the English does not, and English typed into the pages the product lists.
- Not breaking: a new entry, optional props and an optional rule.

## v0.30.0 — 2026-12-22

- New `report-card` entry: `ReportCard`, the card on which a person checks, edits and sends a problem or an idea about the product, with sending, sent, failed and daily-limit states, and `cleanReport` with the limits of `server/feedback`. Every word is passed in and shown as text; the reporter shows as a role only.
- New `connection` entry: `ConnectionPanel`, one connection to another service: its name, status, details, Connect, and Disconnect behind `Confirm`, with an `ended` state that offers to connect again.
- `confirm`: new optional `onCloseAutoFocus`, to send focus elsewhere when what opened the dialog is gone.
- Not breaking: two new entries and an optional prop.

## v0.29.0 — 2026-12-22

- New `approval` entry: the pieces of a page where a person approves or declines a change an assistant asked for. `ApprovalCard` (the request, a status line, the change, an "Unverified app" warning, Approve and Decline while it waits), `ApprovalFields` (what an edit sets, with a snippet for the product's own diff), `ApprovalRecords` (what a delete removes; only a path on the site or an `https:` address becomes a link) and `ApprovalSwitches` (which kinds of change wait; it shows the saved values and never flips by itself). Every string is shown as text. `server/approval` is the server side.
- Not breaking: a new entry only.

## v0.28.0 — 2026-12-22

- Breaking: `guard`: `checkKitGuard` has a fourth rule, on by default, `settings-page`: every `src/routes/**/settings/+page.svelte` must be a list of `SettingsGroup`s holding `SettingsRow`s, in the fixed order by `kind`, at most 7 groups and 6 rows in a group. Another component, a hand-made section, loose text, an `{#each}` list, a table or a form with a field on that page fails. A product's guard test fails on this upgrade until its Settings page is moved or listed. To move: rebuild the page from the new `settings` entry and give each list and form its own page (README, "Settings pages"); for a page that has to wait, add `'settings-page:<file>': '<reason and item id>'` to `allow`, and remove it when the page is fixed (the guard reports an entry that matches nothing). New option `settingsPages` names more pages to check, such as an organization's; new export `findSettingsPageProblems(source)`.
- New `settings` entry: `SettingsGroup`, a named group of rows in one card, and `SettingsRow`, one row that is a link with a chevron (`href`), a control that saves in place (`control`) or a line of information, with a second line, `leading`, `trailing` and `error`. Not breaking: a new entry.
- README, "Settings pages": the rule for Settings pages in every product, twelve points and the groups' order.

## v0.27.0 — 2026-12-22

- Breaking: `guard`: `checkKitGuard` has a third rule, on by default, `action-below-list`: a form with a field, a `FormDialog`, a component named `…Form`, or a dialog with its own button and a form fails when it sits after a table, `DataTable` or `{#each}` list in the same section, or after the page's own list. A product's guard test fails on this upgrade until each place it names is moved above its list or listed. To move: put the action in `PageHeader`'s `actions` or the card's `Card.Action` (README, "Page layout"); for a place that has to wait, add `'action-below-list:<file>': '<reason and item id>'` to `allow`, and remove it when the page is fixed (the guard reports an entry that matches nothing). A plain file path in `allow` still allows colours only. Plain buttons are not seen, and a comment, note or chat box under its thread passes: a form whose one field is a textarea, under a `<ul>` or `<ol>`. New export `findActionsBelowLists(source)`. The guard now reads files with `svelte/compiler`, from the product's own Svelte.
- New `form-dialog` entry: `FormDialog`, a button that opens a dialog holding one form. `settle("success")` closes it, a failure keeps it open with what was typed, and closing returns focus to the button. The form scrolls under the title on a short screen, and below 640 px the dialog is a sheet at the bottom. Not breaking: a new entry.
- `page-header`: `level={2}` makes `PageHeader` a section's header, an `h2` in smaller type with the same slots. Not breaking: the default is today's `h1`.
- `page-header`: from 640 px a long subtitle wraps beside the actions instead of pushing them under it; they move under only when they leave the title less than 16 rem. Not breaking: same props.
- `confirm`, `dialog` and `alert-dialog`: never taller than the screen, at every width. `Confirm`'s message and details scroll between its title and its buttons, which stay in view, on a phone too; `Dialog.Content` and `AlertDialog.Content` scroll as a whole from `100dvh - 2rem`. Before, a tall one ran off a short screen from 640 px up, buttons included. Not breaking: same props, and a `max-h-*` or `overflow-*` class the product passes still wins; a product's own height limit on its `details` can go.
- README, "Page layout": the rule that a page's, a section's and a list's bulk actions sit above the list, with its exceptions.

## v0.26.0 — 2026-12-19

- New `record-header` entry: `RecordHeader`, the heading block of one record or document page (a document, a host), beside `page-header`, which stays the list-page heading and is unchanged. Five rows in a fixed order, each left out when nothing is passed for it: the `title` (full width, an `h1`, or an `h2` with `level={2}` inside a dialog or pane, with `headingId`), a context line (`recordId` and the product's `context` snippet, joined by a middle dot), `labels` (a list named by `labelsLabel`), one muted `details` line, and a toolbar between hairlines with `controls` on the left and `actions` on the right; `before` holds breadcrumbs as on `PageHeader`. Layout follows the header's own width (container queries: a 20 px title below 32 rem, 24 px from there; below 24 rem each toolbar group takes the full width), so it fits a side pane or dialog; below 768 px of screen every kit button, select, toggle and input in the toolbar is 44 px tall. `RecordLabel` is one label: the kit badge as text, as a link (`href`) or as a button that opens a kit popover (`popover` snippet, `name`, `openOnHover`), with `tone`, `variant` (`secondary` or `outline`), `title` and an `after` snippet for a button beside it; on a phone each label row is 32 px and a link or popover label's hit area is 44 px, reaching 6 px into the gaps. The kit holds no words: every text is a prop or snippet.
- Not breaking: a new entry only.

## v0.25.1 — 2026-12-18

- `row-menu`: from 640 px up, a `RowMenu` with no `id` now closes when the person presses outside it, and the page takes clicks again. Its ⋯ button set `id={id}` after bits-ui's trigger props, so with no `id` the trigger had an empty id, and bits-ui, which matches outside presses against the trigger's id, took every id-less element (the page, most `div`s) for the trigger: the menu stayed open and the body kept `pointer-events: none` until Escape or an item (seen in WebKit and Chromium). The button now keeps bits-ui's generated id unless the app passes one. The phone bottom sheet was not affected. Not breaking: same props; a product that passed an `id` only to work around this can drop it.

## v0.25.0 — 2026-12-14

- New `stat` entry: `StatRow` (a `dl` grid, 2 columns below 640 px and `columns` (2, 3 or 4, default 4) from there up) and `Stat` (`label`, `value` as text or the children snippet, and an optional `hint` line as text or a snippet; the value in tabular numbers). It draws no card; wrap it in `Card.Root size="sm"` where the page wants a box.
- Not breaking: a new entry only.
- `notifications-bell`: after Mark all read, focus goes back to the button when it is enabled again (a failed mark, or new unread rows), and to the title when it stays disabled. Before, a failed mark left focus on the page, or on the popover's container, while the bell stayed open. Focus the person moved elsewhere meanwhile is left alone. Not breaking: same props.
- `markdown`: `link(url)` may answer `{ kind: "text", title }`, so a link a product leaves out says why: its label is written as `<span title="…">` with the title escaped, and `sanitizeMarkdown` keeps it. New type `LinkDecision`. Not breaking: a plain `LinkKind` answer works as before.
- `markdown`: with `showHost`, a protocol-relative link (`//host`, `\\host`, `/\host`) now gets its `(host)` note too; it opened in a new tab with no note, so its label could hide where it went. Not breaking.
- `app-shell`: a `NavItem` can name its `group`. Consecutive items with the same group form a section: from 640 px the tabs get a thin divider between sections and a named section's small heading before its tabs (a `role="group"` with that name); in the phone's More sheet each section is a list, a named one under its heading. The bottom bar is unchanged. New `groupNav(items)` helper and `NavSection` type. Not breaking: a list without `group` renders as before.

## v0.24.3 — 2026-12-14

- `command`: `CommandInput` text is 16 px below 768 px and 14 px from there up, like `Input`, so iOS Safari no longer zooms the page when the field is focused on a phone (it was 14 px everywhere). Not breaking: same props; a product's `max-sm:text-base` workaround on `Command.Input` can go.

## v0.24.2 — 2026-12-14

- `badge` and `dropdown-menu`: the `destructive` badge, the `tone="error"` fill badge and a focused `destructive` menu item (and so `RowMenu`'s destructive rows from 640 px up) use the button's `--destructive-tint-foreground` for their text, so it reaches 4.5:1 on its red tint in light and dark. Outline badges and destructive text on the page keep `--destructive`. Not breaking: same props; the text is a darker red in light themes and a lighter one in dark themes.

## v0.24.1 — 2026-12-14

- `button`: the `destructive` variant's label (and so `Confirm`'s destructive button) uses `--destructive-tint-foreground`, which falls back to `--destructive` mixed 30% toward `--foreground`, so it reaches 4.5:1 on its own tint in light and dark. Plain `text-destructive` on the 10% (dark 20%) tint measured 3.55:1 in one product. A product that wants another colour sets `--destructive-tint-foreground` in its `app.css`. Not breaking: same props; the label is a darker red in light themes and a lighter one in dark themes.

## v0.24.0 — 2026-12-14

- New `notifications-bell` entry: `NotificationsBell`, the header bell as a view only (a trigger with an unread dot that turns red for an urgent row, the rows in a popover at 640 px and wider and in the kit's bottom sheet below, Mark all read, error, loading and empty lines, `icon` and `footer` snippets, every word a prop), the `BellRow` type and `bellLabel`. Fetching, read state, marking and alerts stay in the product.
- Not breaking: a new entry only.

## v0.23.0 — 2026-12-14

- `data-table`: new `phoneMore` (with `moreLabel` and `moreText`): below 640 px a paged table shows "25 of 57" and a full-width Load more button in place of the pager, and grows by a page a tap; it goes back to one page on a new sort, page size or `resetOn`. Wide screens keep the pager.
- `pager`: new `LoadMore`, the same line and button for lists that are not a table.
- Not breaking: both are opt-in.

## v0.22.0 — 2026-12-14

- `secret-once`: Done is an outline button instead of a ghost one, so it reads as a button. New `donePrimary` makes it the primary button, and `oncopy(copied)` reports each press of its copy button, so a product can make Done primary once everything is copied. Not breaking: no prop changes; Done looks different in products that use `SecretOnce`.

## v0.21.2 — 2026-12-14

- `state`: `ErrorState` puts the message, Try again and the Technical details disclosure on rows of their own. The button used to flow inline after the message's last line. Not breaking: same props, and the message now sits in a `data-slot="error-state-message"` block.

## v0.21.1 — 2026-12-14

- `data-table`: in a stacked title or field cell (below 640 px), a Badge link keeps its 20 px pill height. Since v0.14.0 the 44 px link rule made it a tall blob; it now skips `[data-slot=badge]`, and every other link still gets 44 px. Not breaking.

## v0.21.0 — 2026-12-14

- New `markdown` entry: `renderMarkdown` (marked, no DOM: raw HTML is never markup, one scheme check for links and images, options for breaks, raw HTML, images, links, hosts, heading ids and marked extensions), `sanitizeMarkdown` (DOMPurify, the html profile) and `Markdown` (both layers, a Copy button per code block, token styles under `:where()`).
- `marked` (`^18.1.2`) and `dompurify` (`^3.5.1`) are optional peer dependencies; only the `markdown` entry imports them.
- Not breaking: a new entry only.

## v0.20.0 — 2026-12-14

- New `consent` entry: `ConsentCard` (an agent's OAuth consent card, callback or form-post mode), `ConsentScopes` (the "It will be able to" list), `ConsentUnavailable` (an expired or failed request) and `consentRedirect` (https, or http on loopback, before following the API's redirect).
- Not breaking: a new entry only.

## v0.19.0 — 2026-12-14

- `dropdown-menu`: a highlighted item uses `--menu-highlight` and `--menu-highlight-foreground`, which fall back to `--accent` and `--accent-foreground`. A product whose `--accent` is a brand colour sets the two tokens in its `app.css` (such as `var(--muted)` and `var(--foreground)`). Not breaking: without the tokens nothing changes.

## v0.18.0 — 2026-12-14

- `row-menu`: `RowMenuItem` takes `newTab` for a link item that opens in a new tab.
- `state`: `ErrorState` takes `details` (a technical details disclosure) and `variant="default"` (a calm, not red, error).
- Not breaking: new optional props only.

## v0.17.1 — 2026-12-13

- `badge`: a toned link badge hovers in its own tone.

## v0.17.0 — 2026-12-13

- `badge`: `tone` (`info`, `success`, `warning`, `error`, the same names as `Notice`); `outline` gives a tinted border, the other variants a soft fill.
- New `breadcrumb` entry: `Breadcrumbs` for a detail page's trail.
- New `pager` entry: the data table's pager as a standalone `Pager` (pages count from 1; `href(page)` for server-paged links). `data-table` uses it; its range span's `data-slot` is now `pager-range`.
- Not breaking: new entries and optional props only.

## v0.16.1 — 2026-12-08

- `sheet-resize`: the handle sets `aria-valuemax`, and a lost pointer capture ends the drag.
- Tests pin `Sheet.Root` passing other props to bits-ui and the place of its `after` snippet.

## v0.16.0 — 2026-12-07

- `sheet-resize`: `step`, `largeStep` and `onreset` (double-click). Not breaking: the defaults are the old behaviour.

## v0.15.0 — 2026-12-07

- New `native-select` entry: a styled native `select` for forms, 44 px with 16 px text on a phone.

## v0.14.0 — 2026-12-07

- `data-table`: with `stack={false}` the phone Sort button and sheet show for sortable columns.
- `data-table`: new optional `rowOpenLabel(row)` names a clickable row ("Open DEF-1"); `rowLabel` keeps naming the checkbox and detail arrow.
- `data-table`: stacked links are 44 px tall below 640 px, stacked cells wrap `truncate` text, and a blank stacked field stays when its column is `interactive`. Products can drop their own stand-ins for these.
- `row-action`: a click on a disabled action no longer reaches the row.
- `theme`: each `ThemeSwitch` choice is 44 px below 640 px.

## v0.13.0 — 2026-12-07

- New page pieces, each its own entry: `command`, `copy-button`, `secret-once`, `notice` (tones `info`, `warning`, `success`, `error`), `state` (`LoadingState`, `ErrorState`, `EmptyState`), `empty`, `row-menu`, `row-action`, `page-header` and `sheet-resize`.

## v0.12.0 — 2026-12-07

- New `release-notes` entry: `parseChangelog` and `ReleaseList` for a What's new page, in the same changelog format as `server/release`.

## v0.11.0 — 2026-12-07

- New `guard` entry: `checkKitGuard`, a test check that refuses a local copy of a kit component under `src/lib/components/ui/` and a colour literal in a `.svelte` file.

## v0.10.0 — 2026-12-07

- `button`: every size is a 44 px touch target below 640 px (`max-sm:`); desktop sizes do not change. A product can drop its own phone button rule.
- `input-group` and the dialog and sheet close buttons are 44 px on a phone too.

## v0.9.0 — 2026-12-07

- `data-table`: expandable detail rows (`detail`). Not breaking: a table without `detail` renders as before.

## v0.8.0 — 2026-12-07

- New `sidebar` entry: required `menuLabel`, `showCloseButton` passed through, width through `--sidebar-width`, 768 px breakpoint.

## v0.7.0 — 2026-12-07

- New entries: `dialog`, `textarea`, `input-group`, `collapsible` and `radio-group`.

## v0.6.0 — 2026-12-07

- New `app-shell` and `account-menu` entries: `AppShell`, `AppNav` (header tabs, the phone's bottom tab bar and More sheet) and `AccountMenu` (avatar menu, phone account sheet).

## v0.5.0 — 2026-12-07

- New `theme` entry: `createTheme`, `ThemeSwitch` and `theme-init.js` (light, dark, system).
- `data-table`: paging, row selection, row click and `searchRows`. Not breaking: every new prop is optional.

## v0.4.1 — 2026-12-06

- `bottom-sheet`: `SHEET_ROW` keeps its rows 48 px tall over a product's 44 px button rule.

## v0.4.0 — 2026-12-06

- New entries for list pages: `bottom-sheet`, `confirm`, `data-table`, `filter-bar`, `star-toggle` and `url-filters`.

## v0.3.0 — 2026-12-06

- Twelve more shadcn primitives, each its own entry: `alert-dialog`, `checkbox`, `dropdown-menu`, `popover`, `select`, `separator`, `skeleton`, `sonner`, `switch`, `tabs`, `toggle` and `toggle-group`. `svelte-sonner` is an optional peer.
- `withCsrf`: wraps `fetch` to add the product's console write header.

## v0.2.1 — 2026-12-06

- Breaking: install from the `.tgz` on the tag's GitHub release, not the git dependency (a git install no longer builds). The components are those of v0.2.0.

## v0.2.0 — 2026-12-06

- Breaking: the package is renamed from `@more-than-code/product-kit-ui` (tag `ui/v0.1.0`) to `@more-than-code/product-kit-web`; change the imports and the dependency.
- `cn()` and nine shadcn primitives, each its own entry: `alert`, `badge`, `button`, `card`, `input`, `label`, `sheet`, `table` and `tooltip`.
