<script lang="ts" module>
	import type { ListedUser } from "../lib/components/users/index.js";

	/** A product's own row: the fixed fields and its columns' values. */
	export type Account = ListedUser & { plan?: string; reason?: string };
</script>

<script lang="ts">
	import type { Column } from "../lib/components/data-table/index.js";
	import { UserList, type UserAction } from "../lib/components/users/index.js";

	let { users, own = false, ...rest }: { users: Account[]; own?: boolean; actions?: (user: Account) => UserAction[]; [prop: string]: unknown } = $props();

	const columns: Column<Account>[] = [
		{ key: "plan", label: "Plan", value: (u) => u.plan, sortable: true },
		{ key: "seat", label: "Seat", value: (u) => `seat-${u.id}`, searchable: true },
	];
</script>

{#snippet cell(user: Account, column: Column<Account>)}
	{#if column.key === "plan"}<em data-plan={user.id}>{user.plan}</em>{:else}{column.value?.(user)}{/if}
{/snippet}
{#snippet note(user: Account)}{#if user.reason}Blocked: {user.reason}{/if}{/snippet}

<UserList {users} {...own ? { columns, cell, note } : {}} {...rest} />
