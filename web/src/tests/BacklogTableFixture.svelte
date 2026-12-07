<script lang="ts">
	import { DataTable, type Column } from "../lib/components/data-table/index.js";
	import { RowAction } from "../lib/components/row-action/index.js";
	import Pencil from "@lucide/svelte/icons/pencil";

	type Item = { id: string; name: string; when: number; owner: string; path: string };
	let {
		rows,
		stack = true,
		selectable = false,
		onrowclick,
		rowOpenLabel,
		onaction,
	}: {
		rows: Item[];
		stack?: boolean;
		selectable?: boolean;
		onrowclick?: (row: Item) => void;
		rowOpenLabel?: (row: Item) => string;
		onaction?: () => void;
	} = $props();

	const columns: Column<Item>[] = $derived([
		{ key: "name", label: "Name", value: (r) => r.name, sortable: true },
		{ key: "when", label: "Last deployed", value: (r) => r.when, sortable: true, numeric: true, hideBelowSm: !stack },
		{ key: "owner", label: "Owner", value: (r) => r.owner, interactive: true },
		{ key: "path", label: "Path", value: (r) => r.path },
		{ key: "act", label: "Actions", srLabel: true },
	]);
</script>

{#snippet cell(row: Item, column: Column<Item>)}
	{#if column.key === "name"}<a href="/x/{row.id}">{row.name}</a>
	{:else if column.key === "owner"}<button type="button" data-owner={row.id}>{row.owner || "Assign"}</button>
	{:else if column.key === "path"}<span class="truncate" data-path={row.id}>{row.path}</span>
	{:else if column.key === "act"}<RowAction label="Edit {row.name}" icon={Pencil} disabled onclick={onaction} />
	{:else}{column.value?.(row) ?? ""}{/if}
{/snippet}

<DataTable
	{rows}
	{columns}
	{cell}
	{stack}
	{selectable}
	{onrowclick}
	{rowOpenLabel}
	rowKey={(r) => r.id}
	rowLabel={(r) => r.name}
	label="Entries"
	defaultSort={{ key: "when", dir: "desc" }}
	empty="Nothing yet."
/>
