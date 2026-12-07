<script lang="ts">
	import { DataTable, type Column } from "../lib/components/data-table/index.js";

	type Item = { id: string; name: string; kind: string };
	let {
		rows,
		expanded = $bindable(new Set<string>()),
		ontoggle,
		onrowclick,
		selectable = false,
		stack = true,
		pageSize,
		hideKind = false,
	}: {
		rows: Item[];
		expanded?: Set<string>;
		ontoggle?: (row: Item, open: boolean) => void;
		onrowclick?: (row: Item) => void;
		selectable?: boolean;
		stack?: boolean;
		pageSize?: number;
		hideKind?: boolean;
	} = $props();

	const columns: Column<Item>[] = $derived([
		{ key: "name", label: "Name", value: (r) => r.name, sortable: true },
		{ key: "kind", label: "Kind", value: (r) => r.kind, hideBelowSm: hideKind },
		{ key: "act", label: "Actions", srLabel: true, interactive: true },
	]);
</script>

{#snippet cell(row: Item, column: Column<Item>)}
	{#if column.key === "act"}<button type="button" data-act={row.id}>Act</button>{:else}{column.value?.(row) ?? ""}{/if}
{/snippet}

{#snippet detail(row: Item)}<p data-detail-of={row.id}>Services of {row.name}</p>{/snippet}

<DataTable
	{rows}
	{columns}
	{cell}
	{detail}
	{ontoggle}
	{onrowclick}
	{selectable}
	{stack}
	{pageSize}
	bind:expanded
	expandable={(r) => r.kind !== "none"}
	expandLabel={(r) => `Services of ${r.name}`}
	rowKey={(r) => r.id}
	label="Catalog"
	empty="Nothing yet."
/>
