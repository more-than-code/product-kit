<script lang="ts" module>
	/** One entry for each kit component with text of its own. */
	export const PARTS = [
		"account", "activity", "shell", "approval", "save", "bell", "bell-empty", "bell-loading", "breadcrumbs", "command", "confirm", "consent", "consent-unavailable",
		"copy", "dialog", "filters", "form-dialog", "limits", "load-more", "markdown", "notice", "pager", "orgs", "pager-empty", "profile", "refresh", "release-list",
		"release-list-empty", "resize", "secret", "section-nav", "set-password", "sheet", "bottom-sheet", "sidebar", "sign-in", "sign-in-methods", "sign-in-methods-one", "sign-in-methods-email", "sign-up", "forgot-password", "delete-account", "deletion-wait", "states", "table", "text-diff", "toaster", "users", "users-empty", "project-people", "project-visibility", "versions", "version-compare", "comments", "comments-failed", "comments-line", "chat", "chat-panel", "chat-actions", "chats", "chats-empty",
	] as const;
	export type Part = (typeof PARTS)[number];
</script>

<script lang="ts">
	// Every kit component with none of its own labels passed, and the product's words in Chinese,
	// so any English on the page is the kit's.
	import { HandleField } from "../lib/components/handle-field/index.js";
	import { MoveProject } from "../lib/components/move-project/index.js";
	import { SectionNav } from "../lib/components/section-nav/index.js";
	import { OrgSwitch } from "../lib/components/org-switch/index.js";
	import Bell from "@lucide/svelte/icons/bell";
	import { AccountMenu } from "../lib/components/account-menu/index.js";
	import { ActivityList } from "../lib/components/activity-list/index.js";
	import { AppShell } from "../lib/components/app-shell/index.js";
	import { APPROVAL_TOUCHES, ApprovalCard, ApprovalChoices, ApprovalClaim, ApprovalEffects, ApprovalLevel, ApprovalStory, ApprovalTouches, ApprovalWho, SaveCard } from "../lib/components/approval/index.js";
	import { BottomSheet } from "../lib/components/bottom-sheet/index.js";
	import * as Breadcrumb from "../lib/components/breadcrumb/index.js";
	import * as Command from "../lib/components/command/index.js";
	import { Confirm } from "../lib/components/confirm/index.js";
	import { ConsentCard, ConsentUnavailable } from "../lib/components/consent/index.js";
	import { CopyButton } from "../lib/components/copy-button/index.js";
	import { DataTable, type Column } from "../lib/components/data-table/index.js";
	import * as Dialog from "../lib/components/dialog/index.js";
	import { FilterBar } from "../lib/components/filter-bar/index.js";
	import { ChatsPage } from "../lib/components/help-page/index.js";
	import { FormDialog } from "../lib/components/form-dialog/index.js";
	import type { LanguageChoice } from "../lib/components/i18n/index.js";
	import { Markdown } from "../lib/components/markdown/index.js";
	import { Notice, NoticeList } from "../lib/components/notice/index.js";
	import { NotificationsBell } from "../lib/components/notifications-bell/index.js";
	import { LoadMore, Pager } from "../lib/components/pager/index.js";
	import { ProfileCard } from "../lib/components/profile/index.js";
	import { ReleaseList, UNRELEASED } from "../lib/components/release-notes/index.js";
	import { SecretOnce } from "../lib/components/secret-once/index.js";
	import * as Sheet from "../lib/components/sheet/index.js";
	import { SheetResize } from "../lib/components/sheet-resize/index.js";
	import { AccountDeletionWait, DeleteAccount } from "../lib/components/account-deletion/index.js";
	import { ForgotPasswordCard, SetPasswordCard, SignInCard, SignUpCard } from "../lib/components/sign-in/index.js";
	import * as Sidebar from "../lib/components/sidebar/index.js";
	import { Toaster } from "../lib/components/sonner/index.js";
	import { StarToggle } from "../lib/components/star-toggle/index.js";
	import { LimitsCard, type LimitUse } from "../lib/components/limits-card/index.js";
	import { ChatAction, ChatActions, ChatPanel, Chat, ChatSession, type ChatActionRecord, type ChatCard, type ChatEnd, type ChatMessage } from "../lib/components/chat/index.js";
	import { RefreshButton } from "../lib/components/refresh-button/index.js";
	import { ErrorState, LoadingState } from "../lib/components/state/index.js";
	import { SignInMethodsCard } from "../lib/components/sign-in-methods/index.js";
	import { MemberList, ProjectPeople, ProjectVisibility } from "../lib/components/project-people/index.js";
	import { UserList } from "../lib/components/users/index.js";
	import { TextDiff } from "../lib/components/text-diff/index.js";
	import { VersionCompare, VersionList } from "../lib/components/version-history/index.js";
	import { CommentButton, CommentPanel, createComments, type ThreadItem } from "../lib/components/comments/index.js";
	import type { Theme } from "../lib/components/theme/index.js";

	let { part, i18n, theme }: { part: Part; i18n: LanguageChoice; theme: Theme } = $props();

	type Row = { id: string; name: string };
	const rows: Row[] = [{ id: "1", name: "甲" }, { id: "2", name: "乙" }, { id: "3", name: "丙" }];
	const columns: Column<Row>[] = [{ key: "name", label: "名称", value: (r) => r.name, sortable: true, srLabel: true, tip: "字" }];
	const nav = [1, 2, 3, 4, 5, 6, 7].map((n) => ({ href: `/${n}`, label: `页${n}`, icon: Bell }));
	const saved = [
		{ number: 3, hash: "3", at: "2026-12-03T10:00:00Z", by: { name: "甲", agent: "乙" }, restoredFrom: 1 },
		{ number: 2, hash: "2", at: "2026-12-02T10:00:00Z", by: { name: "甲" } },
	];
	const by = { name: "甲" };
	const at = "2026-12-01T10:00:00Z";
	const talk: ThreadItem[] = [
		{ id: "1", anchor: "1", version: 1, quote: "1", comments: [{ id: "1", by, at, text: "字", mine: true }, { id: "2", by, at, text: "", deleted: true }] },
		{ id: "2", anchor: "2", version: 1, comments: [{ id: "3", by, at, text: "字" }] },
		{ id: "3", version: 1, comments: [{ id: "4", by, at, text: "字" }] },
	];
	const talks = (threads: () => Promise<{ threads: ThreadItem[]; next?: string }>) => {
		const api = createComments({ list: threads, start: later as never, answer: later as never, close: later as never, reopen: later as never, remove: later as never });
		void api.load();
		return api;
	};
	const labels = [{ value: "1", label: "一" }, { value: "2", label: "二" }];
	const open = true;
	const nothing = () => {};
	const later = () => new Promise<void>(() => {});

	const limitUse: LimitUse = { limit: "a", used: 1, max: 2, percent: 50, level: "fine", what: "项目", help: "删除" };
	const limitUses: LimitUse[] = [
		limitUse, { ...limitUse, max: null }, { ...limitUse, level: "near" }, { ...limitUse, level: "full" },
		{ ...limitUse, resetsAt: "2026-12-31T10:00:00Z" },
	];

	const asked: ChatMessage = { id: "1", role: "user", parts: [{ type: "text", text: "字" }] };
	const ended = (end?: ChatEnd): ChatMessage => ({ id: "2", role: "assistant", parts: [], metadata: { end } });
	const stored = new ChatSession({ url: "", messages: [{ ...asked, metadata: { unsent: true } }, ended("stopped"), ended("deadline"), ended("length"), ended()] });
	stored.draft = "字字";
	const failed = new ChatSession({ url: "", messages: [asked, ended("error")] });
	/** A chat for each prepared change: an older one in the same chat would be replaced. */
	const prepared = (over: Partial<ChatActionRecord>) => {
		const record = { id: "1", state: "waiting", title: "字", impact: { severity: "high", reason: "字", touches: {} }, changes: [{ label: "字", before: "1", after: "2" }], ...over };
		const part = { type: "tool-prepare", toolCallId: "1", state: "output-available", input: {}, output: record } as ChatMessage["parts"][number];
		return new ChatActions({
			session: new ChatSession({ url: "", messages: [{ id: "1", role: "assistant", parts: [part] }] }),
			record: (output) => output as ChatActionRecord,
			confirm: later as never,
			cancel: later,
			again: () => "字",
		});
	};
	const inFiveMinutes = Date.now() + 299_500;
	const changesPrepared = [
		prepared({ expiresAt: inFiveMinutes }),
		prepared({ passkey: true, changes: [{ label: "字", before: "1", after: null }, { label: "字", after: "2" }] }),
		...(["running", "done", "failed", "cancelled", "expired", "replaced", "unknown"] as ChatActionRecord["state"][]).map((state) => prepared({ state })),
		...(["waiting", "approved", "declined", "withdrawn"] as const).map((state) => prepared({ state, review: "/requests/7" })),
		prepared({ review: "https://example.com/requests/7" }),
	];
</script>

{#snippet word()}字{/snippet}
{#snippet cell(row: Row)}{row.name}{/snippet}

{#if part === "account"}
	<AccountMenu user={{ name: "" }} {i18n} {theme} onsignout={nothing} />
{:else if part === "activity"}
	<ActivityList entries={[{ text: "甲", time: "今天" }, { text: "乙", time: "昨天" }]} limit={1} emptyText="无" />
{:else if part === "shell"}
	<AppShell brand={word} account={word} {nav} pathname="/1">字</AppShell>
{:else if part === "approval"}
	<ApprovalCard texts={[{ key: "a", label: "字", before: "旧\n".repeat(20), after: "新\n".repeat(20) }]} title="标题" status="pending" statusText="状态" note="" who={{ scope: "product", owner: "甲", notFor: "乙", affects: "丙", role: "丁", account: "戊" }} impact={{ severity: "low", reason: "字", touches: { data: true, access: false } }} unverified onapprove={nothing} ondecline={nothing}>字</ApprovalCard>
	{#each ["low", "medium", "high"] as const as severity (severity)}<ApprovalLevel impact={{ severity, reason: "字" }} />{/each}
	<ApprovalTouches impact={{ severity: "low", touches: Object.fromEntries(APPROVAL_TOUCHES.map((touch) => [touch, false])) }} />
	<ApprovalEffects effects={[{ key: "1", label: "字", headline: null }]} />
	{#each [true, false] as asks (asks)}<ApprovalChoices items={[{ kind: "a", label: "字" }, { kind: "b", label: "字", locked: true }]} values={{ a: asks }} onchange={nothing} />{/each}
	<ApprovalCard choices={{ text: "字", href: "/1" }} title="标题" status="approved" statusText="状态" who={{ scope: "account", owner: "甲", affects: "丙", role: "丁", account: "戊" }} impact={{ severity: "low", reason: "字", touches: {} }} unverified={false} />
	<ApprovalClaim text="字" />
	<ApprovalClaim text="" />
	{#each ["pending", "approved", "declined", "expired", "failed"] as const as status (status)}<ApprovalStory {status} story={{ asked: "字", act: "字", next: "字", claim: "字" }} />{/each}
	<ApprovalWho who={{ scope: "organization", owner: "甲", verified: { kind: "operator", by: "己" }, affects: "丙", role: "丁", account: "戊" }} />
{:else if part === "save"}
	{#each [["ready", "same", "refused"], ["saved", "failed"], ["saved", "saving"], ["changed", "changed"], ["failed", "failed"], ["ready"], ["changed"], ["same"], ["refused"], ["saved"], Array(17).fill("ready")] as const as states, i (i)}
		<SaveCard
			title="标题"
			who={{ scope: "account", owner: "甲", affects: "丙", role: "丁", account: "戊" }}
			impact={{ severity: "low", reason: "字", touches: { data: true } }}
			changes={[{ key: "1", label: "字", now: null, next: "新" }]}
			targets={states.map((state, j) => ({ key: String(j), name: "己", now: null, state }))}
			onsave={nothing}><ApprovalEffects effects={[{ key: "1", label: "字", headline: null }]} /></SaveCard
		>
	{/each}
{:else if part === "bell"}
	<NotificationsBell {open} rows={[{ key: "1", href: "/1", title: "甲", unread: true, urgent: true }]} onmarkall={nothing} />
{:else if part === "bell-empty"}
	<NotificationsBell {open} rows={[]} />
{:else if part === "bell-loading"}
	<NotificationsBell {open} rows={null} />
{:else if part === "breadcrumbs"}
	<Breadcrumb.Breadcrumbs items={[{ label: "甲", href: "/" }, { label: "乙" }]} />
	<Breadcrumb.Root><Breadcrumb.Ellipsis /></Breadcrumb.Root>
{:else if part === "command"}
	<Command.Dialog {open}><Command.Input placeholder="字" /></Command.Dialog>
{:else if part === "confirm"}
	<Confirm {open} title="标题" message="字" confirmLabel="确定" onconfirm={nothing} />
{:else if part === "consent"}
	<ConsentCard title="标题" headingId="h" unverified returnsTo="http://127.0.0.1" who={{ scope: "project", owner: "甲", affects: "丙", role: "丁", account: "戊" }} impact={{ severity: "low", reason: "字", touches: { data: true, access: false } }} onallow={nothing} ondeny={nothing}>字</ConsentCard>
{:else if part === "consent-unavailable"}
	<ConsentUnavailable title="标题" message="字" retryHref="/1" homeHref="/" homeLabel="首页" />
{:else if part === "copy"}
	<CopyButton value="1" label="复制它" write={async () => { throw new Error("no"); }} />
{:else if part === "dialog"}
	<Dialog.Root {open}><Dialog.Content><Dialog.Title>标题</Dialog.Title><Dialog.Footer showCloseButton /></Dialog.Content></Dialog.Root>
{:else if part === "filters"}
	<FilterBar query="甲" searchLabel="搜索" fields={word} changed={2} count={3} total={10} active onclear={nothing} />
{:else if part === "form-dialog"}
	<FormDialog {open} label="添加" title="标题">{#snippet children(_settle, cancel)}{@render cancel()}{/snippet}</FormDialog>
{:else if part === "load-more"}
	<LoadMore count={57} shown={25} onmore={nothing} />
{:else if part === "markdown"}
	<Markdown source={"```\n字\n```"} copyCode />
{:else if part === "notice"}
	<Notice onclose={nothing}>字</Notice>
	<NoticeList items={[{ text: "甲" }, { text: "乙" }]} info={{ summary: "丙", lines: ["丁"] }} limit={1} />
{:else if part === "orgs"}
	<OrgSwitch orgs={[{ id: "1", name: "甲", personal: true }, { id: "2", name: "乙", verified: { kind: "github", name: "乙" } }]} value="2" onswitch={nothing} />
	<HandleField value="" current="甲" gitHub verified />
	<HandleField value="" current="甲" verified={false} />
	<MoveProject name="丙" orgs={[{ id: "2", name: "乙" }]} preview={() => new Promise(nothing)} move={later} blockerText={() => "字"} />
{:else if part === "pager"}
	<Pager count={57} pageSize={10} pageSizes={[10, 20]} />
{:else if part === "pager-empty"}
	<Pager count={0} pageSize={10} />
{:else if part === "profile"}
	<ProfileCard name="甲" picture="/1" email="@" methodsHref="/m" onsavename={later} onsavepicture={later} onremovepicture={later} />
{:else if part === "release-list"}
	<ReleaseList releases={[{ version: UNRELEASED, date: "", changes: ["字"] }]} />
{:else if part === "release-list-empty"}
	<ReleaseList releases={[]} />
{:else if part === "resize"}
	<SheetResize width={400} />
{:else if part === "secret"}
	<SecretOnce id="s" label="标题" note="字" value="1" ondismiss={nothing} />
{:else if part === "section-nav"}
	<SectionNav sections={["甲", "乙", "丙", "丁", "戊"].map((label, i) => ({ id: `s${i}`, label }))}>字</SectionNav>
{:else if part === "sheet"}
	<Sheet.Root {open}><Sheet.Content><Sheet.Title>标题</Sheet.Title></Sheet.Content></Sheet.Root>
{:else if part === "bottom-sheet"}
	<BottomSheet {open} title="标题">字</BottomSheet>
{:else if part === "sidebar"}
	<Sidebar.Provider><Sidebar.Root menuLabel="菜单"><Sidebar.Rail /></Sidebar.Root><Sidebar.Trigger /></Sidebar.Provider>
{:else if part === "sign-in"}
	<SignInCard methods={{ email: true, google: true, github: true, apple: true }} apple={{ logo: { black: "/b.svg", white: "/w.svg" }, href: "/a" }} googleHref="/g" githubHref="/h" onsubmit={later} onresend={later} signUpHref="/u" forgotHref="/f" />
{:else if part === "sign-in-methods"}
	<SignInMethodsCard methods={{ password: true, identities: [{ provider: "google", label: "@" }], fresh: true }} providers={["google", "github"]} passwordHref="/p" onadd={later} onremove={later} onsigninagain={later} />
{:else if part === "sign-in-methods-email"}
	<SignInMethodsCard methods={{ password: true, identities: [], fresh: true, added_email: "@" }} providers={["google"]} passwordHref="/p" onadd={later} onaddemail={later} onremove={later} onsigninagain={later} />
{:else if part === "sign-in-methods-one"}
	<SignInMethodsCard methods={{ password: false, identities: [{ provider: "google", label: "@" }], fresh: true }} providers={["google"]} passwordHref="/p" onadd={later} onremove={later} onsigninagain={later} />
{:else if part === "sign-up"}
	<SignUpCard onsubmit={later} onresend={later} signInHref="/s" forgotHref="/f" />
{:else if part === "forgot-password"}
	<ForgotPasswordCard onsubmit={later} signInHref="/s" />
{:else if part === "set-password"}
	<SetPasswordCard purpose="verify" oninspect={later as never} onsubmit={later} onresend={later} signInHref="/s" />
	<SetPasswordCard purpose="reset" oninspect={later as never} onsubmit={later} forgotHref="/f" signInHref="/s" />
{:else if part === "delete-account"}
	<DeleteAccount days={7} what={["…"]} confirm="password" plan={async () => ({ goes: [{ id: "1", personal: true }], need_owner: [] })} ondelete={later as never} />
{:else if part === "deletion-wait"}
	<AccountDeletionWait deletionAt="2026-12-31T10:00:00Z" onkeep={later} onsignout={later} formatDate={() => "31"} />
{:else if part === "limits"}
	<LimitsCard limits={limitUses} />
{:else if part === "refresh"}
	<RefreshButton onrefresh={later} />
{:else if part === "states"}
	<LoadingState /><ErrorState title="标题" message="字" details="1" onretry={later} /><StarToggle /><StarToggle pressed />
{:else if part === "table"}
	<DataTable {rows} {columns} {cell} detail={cell} rowKey={(r) => r.id} rowLabel={(r) => r.name} label="表" empty="无" selectable selected={new Set(["1"])} sort={{ key: "name", dir: "asc" }} />
{:else if part === "text-diff"}
	<TextDiff label="文" before="1" after="1" />
	<TextDiff label="文" before={"1\r\n"} after={"1\n"} />
	<TextDiff label="文" before={"1\n2\n3\n4\n5\n6"} after={`1\n2\n3\n4\n5\n${"7\n".repeat(2001)}`} />
{:else if part === "toaster"}
	<Toaster closeButton />
{:else if part === "users"}
	<UserList
		total={9}
		users={[
			{ id: 1, name: "甲", email: "@", joinedAt: "2026-12-02T10:00:00Z", lastUsedAt: null, owner: true, you: true },
			{ id: 2, name: "乙", joinedAt: "2026-12-01T10:00:00Z", verified: false, blocked: true, deletionAt: "2026-12-30T10:00:00Z" },
		]}
		actions={() => [{ label: "字" }]}
	/>
{:else if part === "users-empty"}
	<UserList users={[]} />
{:else if part === "project-people"}
	<ProjectPeople
		project="文"
		org="行"
		visibility="org_view"
		manages
		people={[
			{ id: 1, name: "甲", role: "admin", source: "org", own: "admin", you: true },
			{ id: 2, name: "乙", role: "member", source: "visibility", own: "viewer" },
			{ id: 3, name: "丙", role: "viewer", source: "outside" },
			{ id: 4, role: "viewer", source: "project", own: "viewer" },
		]}
		onadd={later}
		onrole={later}
		onremove={later}
	/>
	<ProjectPeople project="文" org="行" visibility="org_work" manages={false} people={[]} onadd={later} onrole={later} onremove={later} />
	<MemberList members={[{ id: 1, name: "甲", role: "owner" }, { id: 2, name: "乙", role: "member" }]} actions={() => [{ label: "字" }]} />
{:else if part === "project-visibility"}
	<ProjectVisibility project="文" org="行" value="private" manages onchange={later} />
	<ProjectVisibility project="文" org="行" value="private" manages account onchange={later} />
{:else if part === "versions"}
	<VersionList versions={saved} more onmore={later} oncompare={nothing} onrestore={later} formatDate={() => "31"} />
	<VersionList versions={[]} />
{:else if part === "chat"}
	<Chat session={stored} maxLength={2} />
{:else if part === "chat-actions"}
	{#each changesPrepared as actions, i (i)}
		{#snippet action(card: ChatCard)}<ChatAction {actions} {card} />{/snippet}
		<Chat session={actions.session} cards={{ prepare: action }} />
	{/each}
{:else if part === "chats"}
	<ChatsPage title="字" chats={[{ id: "1", title: "文", updatedAt: "2" }]} failed formatDate={() => "31"} onretry={nothing} onopen={nothing} ondelete={async () => {}} />
{:else if part === "chats-empty"}
	<ChatsPage title="字" chats={[]} formatDate={() => "31"} onretry={nothing} onopen={nothing} ondelete={async () => {}} />
{:else if part === "chat-panel"}
	<ChatPanel open title="字" session={failed} />
{:else if part === "comments"}
	<CommentButton line="文" onclick={nothing} /><CommentButton line="文" count={2} onclick={nothing} />
	<CommentPanel comments={talks(async () => ({ threads: talk }))} line={(a) => (a === "1" ? { label: "行", text: "2" } : null)} audiences={labels} oncompare={nothing} formatDate={() => "31"} />
	<CommentPanel comments={talks(async () => ({ threads: [] }))} line={() => null} />
{:else if part === "comments-failed"}
	<CommentPanel comments={talks(() => Promise.reject(new Error("1")))} line={() => null} />
{:else if part === "comments-line"}
	<CommentPanel comments={talks(async () => ({ threads: [] }))} anchor="1" line={() => ({ label: "行" })} />
{:else if part === "version-compare"}
	<VersionCompare versions={saved} label="文" text={async () => "1"} formatDate={() => "31"} />
	<VersionCompare versions={saved} label="文" text={() => Promise.reject(new Error("1"))} formatDate={() => "31"} />
{/if}
