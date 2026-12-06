<script lang="ts">
	import { DataTable, type Column, type Sort } from "../lib/components/data-table/index.js";

	type Item = { name: string; loads: number | null; note: string };
	let {
		rows,
		total,
		sort = $bindable(null),
		withCell = false,
	}: { rows: Item[]; total?: number; sort?: Sort; withCell?: boolean } = $props();

	const columns: Column<Item>[] = [
		{ key: "star", label: "Star", srLabel: true },
		{ key: "name", label: "Name", value: (r) => r.name, sortable: true },
		{ key: "loads", label: "Loads", value: (r) => r.loads, sortable: true, numeric: true, firstDir: "desc" },
		{ key: "note", label: "Note", value: (r) => r.note },
	];
</script>

{#snippet cell(row: Item, column: Column<Item>)}
	{#if column.key === "name"}<a href="/x/{row.name}">{row.name}</a>{:else}{column.value?.(row) ?? ""}{/if}
{/snippet}

<DataTable
	{rows}
	{columns}
	{total}
	bind:sort
	rowKey={(r) => r.name}
	label="Skills"
	defaultSort={{ key: "loads", dir: "desc" }}
	empty="No skills yet."
	emptyFiltered="No skills match."
	cell={withCell ? cell : undefined}
/>
