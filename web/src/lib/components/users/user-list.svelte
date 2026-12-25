<script lang="ts" generics="Row extends ListedUser">
	import type { Snippet } from "svelte";
	import { Badge } from "../badge/index.js";
	import { DataTable, searchRows, type Column } from "../data-table/index.js";
	import { FilterBar } from "../filter-bar/index.js";
	import { Notice } from "../notice/index.js";
	import { RowMenu } from "../row-menu/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { day, moment, userName, type ListedUser, type UserAction } from "./users.js";

	/**
	 * The list on a product's Users page, which only the product's owner sees (`server/owner`): everyone
	 * with an account, newest first, with search. Lifted from Tutored. It shows what the product's own
	 * route answered and asks for nothing. Search and sorting stay in the browser, so no name or email
	 * lands in an address or a log. The page around it is the product's: its header, and the wait or the
	 * failure of the read.
	 */
	let {
		users,
		total = users.length,
		columns = [],
		cell,
		note,
		actions,
		userLabel,
		searchLabel,
		formatDate = day,
		class: className,
	}: {
		users: readonly Row[];
		/** How many accounts there are in all, when the route answers only the newest (`owner.ListMax`). */
		total?: number;
		/** The product's own columns, after the fixed ones. Searched only with `searchable: true`. */
		columns?: Column<Row>[];
		/** A cell of the product's own columns; without it the cell shows the column's value. */
		cell?: Snippet<[Row, Column<Row>]>;
		/** More about one person, under their name: the reason of a block, say. */
		note?: Snippet<[Row]>;
		/** What the owner may do to one person, in the row's ⋯ menu; an empty list shows no button. */
		actions?: (user: Row) => UserAction[];
		/** The first column's heading; "GitHub login" where that is what `name` holds. */
		userLabel?: string;
		searchLabel?: string;
		/** A day in the product's own format. */
		formatDate?: (iso: string) => string;
		class?: string;
	} = $props();

	let query = $state("");

	const searchText = $derived(searchLabel ?? kitText(users.some((user) => user.email) ? "users_search" : "users_search_name"));
	const all = $derived<Column<Row>[]>([
		{
			key: "kit-user",
			label: userLabel ?? kitText("user"),
			value: userName,
			searchValue: (user) => `${user.name ?? ""} ${user.email ?? ""}`,
			sortable: true,
			phoneTitle: true,
			class: "sm:whitespace-normal",
		},
		{
			key: "kit-joined",
			label: kitText("user_joined"),
			value: (user) => formatDate(user.joinedAt),
			compare: (a, b) => moment(a.joinedAt) - moment(b.joinedAt),
			sortable: true,
			firstDir: "desc",
			searchable: false,
		},
		...(users.some((user) => user.lastUsedAt !== undefined)
			? [
					{
						key: "kit-used",
						label: kitText("user_last_used"),
						value: (user: Row) => (user.lastUsedAt ? formatDate(user.lastUsedAt) : user.lastUsedAt === null ? kitText("user_signed_out") : ""),
						compare: (a: Row, b: Row) => moment(a.lastUsedAt) - moment(b.lastUsedAt),
						sortable: true,
						firstDir: "desc" as const,
						searchable: false,
					},
				]
			: []),
		...columns.map((column) => ({ ...column, searchable: column.searchable ?? false })),
		...(actions ? [{ key: "kit-actions", label: kitText("actions"), srLabel: true, class: "text-right" }] : []),
	]);
	const shown = $derived(searchRows(users, all, query));
</script>

{#snippet content(user: Row, column: Column<Row>)}
	{#if column.key === "kit-user"}
		<span class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<span class="min-w-0 font-medium wrap-anywhere">{userName(user)}</span>
			{#if user.owner}<Badge>{kitText("user_owner")}</Badge>{/if}
			{#if user.you}<Badge variant="outline">{kitText("user_you")}</Badge>{/if}
			{#if user.verified === false}<Badge variant="outline">{kitText("user_unverified")}</Badge>{/if}
			{#if user.blocked}<Badge variant="outline" tone="error">{kitText("user_blocked")}</Badge>{/if}
			{#if user.deletionAt}<Badge variant="outline">{kitText("user_deletion", { date: formatDate(user.deletionAt) })}</Badge>{/if}
		</span>
		{#if user.name && user.email}
			<span class="text-muted-foreground block text-xs font-normal wrap-anywhere">{user.email}</span>
		{/if}
		{#if note}<div class="text-muted-foreground text-xs font-normal wrap-anywhere empty:hidden">{@render note(user)}</div>{/if}
	{:else if column.key === "kit-actions"}
		{@const items = actions?.(user) ?? []}
		{#if items.length > 0}<RowMenu label={kitText("more_actions", { name: userName(user) })} subject={userName(user)} {items} />{/if}
	{:else if cell && !column.key.startsWith("kit-")}
		{@render cell(user, column)}
	{:else}
		{column.value?.(user) ?? ""}
	{/if}
{/snippet}

<div data-slot="user-list" class={cn("flex min-w-0 flex-col gap-4", className)}>
	<FilterBar bind:query searchLabel={searchText} count={shown.length} {total} countLabel={(count, of) => kitText("users_count", { count, total: of })} />
	{#if total > users.length}<Notice text={kitText("users_newest", { count: users.length })} />{/if}
	<DataTable
		rows={shown}
		columns={all}
		cell={content}
		rowKey={(user) => String(user.id)}
		rowLabel={userName}
		label={kitText("users")}
		empty={kitText("users_none")}
		emptyFiltered={kitText("users_no_match")}
		total={users.length}
		defaultSort={{ key: "kit-joined", dir: "desc" }}
		pageSize={50}
		resetOn={query}
		phoneMore
	/>
</div>
