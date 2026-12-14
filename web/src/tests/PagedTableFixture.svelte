<script lang="ts">
	import type { Snippet } from "svelte";
	import { DataTable, type Column, type Sort } from "../lib/components/data-table/index.js";

	type Item = { id: string; name: string; n: number };
	let {
		rows,
		page = $bindable(1),
		pageSize = $bindable(),
		pageSizes,
		selectable = false,
		selected = $bindable(new Set<string>()),
		onrowclick,
		activeKey = null,
		stack = true,
		sort = $bindable(null),
		emptySnippet = false,
		resetOn,
		phoneMore = false,
		moreLabel,
		moreText,
	}: {
		rows: Item[];
		page?: number;
		pageSize?: number;
		pageSizes?: number[];
		selectable?: boolean;
		selected?: Set<string>;
		onrowclick?: (row: Item) => void;
		activeKey?: string | null;
		stack?: boolean;
		sort?: Sort;
		emptySnippet?: boolean;
		resetOn?: unknown;
		phoneMore?: boolean;
		moreLabel?: string;
		moreText?: (shown: number, count: number) => string;
	} = $props();

	const columns: Column<Item>[] = [
		{ key: "name", label: "Name", value: (r) => r.name, sortable: true },
		{ key: "n", label: "N", value: (r) => r.n, sortable: true, numeric: true },
		{ key: "act", label: "Actions", srLabel: true, interactive: true },
	];
</script>

{#snippet cell(row: Item, column: Column<Item>)}
	{#if column.key === "act"}<button type="button" data-act={row.id}>Act</button>{:else}{column.value?.(row) ?? ""}{/if}
{/snippet}

{#snippet empty()}Nothing yet. <a href="/new">Add one</a>{/snippet}

<DataTable
	{rows}
	{columns}
	{cell}
	{pageSizes}
	{selectable}
	{onrowclick}
	{activeKey}
	{stack}
	{resetOn}
	{phoneMore}
	{moreLabel}
	{moreText}
	bind:page
	bind:pageSize
	bind:selected
	bind:sort
	rowKey={(r) => r.id}
	rowLabel={(r) => `Open ${r.name}`}
	label="Items"
	empty={emptySnippet ? (empty as Snippet) : "Nothing yet."}
/>
